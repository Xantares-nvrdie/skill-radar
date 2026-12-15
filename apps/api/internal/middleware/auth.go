package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"skillradar/api/internal/api"
	"skillradar/api/internal/model"
)

const UserIDKey = "user_id"

type AccessTokenVerifier func(token string) (string, error)

// RequireAuth validates the Bearer JWT access token and injects user_id into context (SRS §8.2).
func RequireAuth(verify AccessTokenVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := strings.TrimSpace(c.GetHeader("Authorization"))
		if len(raw) < 8 || !strings.EqualFold(raw[:7], "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, api.ErrorResponse{
				Success: false,
				Error: api.ErrorBody{
					Code:      api.UNAUTHORIZED,
					Message:   "Missing or invalid authorization header",
					RequestId: GetRequestID(c),
				},
			})
			return
		}

		tokenStr := strings.TrimSpace(raw[7:])
		if tokenStr == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, api.ErrorResponse{
				Success: false,
				Error: api.ErrorBody{
					Code:      api.UNAUTHORIZED,
					Message:   "Missing access token",
					RequestId: GetRequestID(c),
				},
			})
			return
		}

		userID, err := verify(tokenStr)
		if err != nil {
			code := api.UNAUTHORIZED
			msg := "Invalid access token"
			if errors.Is(err, model.ErrTokenExpired) {
				code = api.TOKENEXPIRED
				msg = "Access token expired"
			}
			c.AbortWithStatusJSON(http.StatusUnauthorized, api.ErrorResponse{
				Success: false,
				Error: api.ErrorBody{
					Code:      code,
					Message:   msg,
					RequestId: GetRequestID(c),
				},
			})
			return
		}

		c.Set(UserIDKey, userID)
		c.Next()
	}
}

func GetUserID(c *gin.Context) string {
	if v, ok := c.Get(UserIDKey); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
