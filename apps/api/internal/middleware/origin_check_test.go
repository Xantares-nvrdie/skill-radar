package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"skillradar/api/internal/model"
)

func TestOriginCheck(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/auth/login", RequestID(), OriginCheck([]string{"https://skillradar.vercel.app"}), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// Allowed origin passes (case + trailing slash normalized).
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.Header.Set("Origin", "HTTPS://skillradar.vercel.app/")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for allowed origin, got %d", w.Code)
	}

	// Foreign origin rejected with 403.
	reqBad := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	reqBad.Header.Set("Origin", "https://evil.example.com")
	wBad := httptest.NewRecorder()
	r.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for foreign origin, got %d", wBad.Code)
	}
}

func TestRequireAuthMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	verify := func(tok string) (string, error) {
		switch tok {
		case "valid-tok":
			return "user-123", nil
		case "expired-tok":
			return "", model.ErrTokenExpired
		default:
			return "", model.ErrUnauthorized
		}
	}

	r := gin.New()
	r.GET("/api/me", RequestID(), RequireAuth(verify), func(c *gin.Context) {
		c.String(http.StatusOK, GetUserID(c))
	})

	// Missing Authorization header -> 401.
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/api/me", nil))
	if w1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w1.Code)
	}

	// Expired token -> 401 with TOKEN_EXPIRED body.
	reqExp := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	reqExp.Header.Set("Authorization", "Bearer expired-tok")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, reqExp)
	if w2.Code != http.StatusUnauthorized || w2.Body.String() == "" {
		t.Fatalf("expected 401 TOKEN_EXPIRED, got %d %s", w2.Code, w2.Body.String())
	}

	// Valid token -> 200 with user_id injected.
	reqOK := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	reqOK.Header.Set("Authorization", "Bearer valid-tok")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, reqOK)
	if w3.Code != http.StatusOK || w3.Body.String() != "user-123" {
		t.Fatalf("expected 200 user-123, got %d %q", w3.Code, w3.Body.String())
	}
}
