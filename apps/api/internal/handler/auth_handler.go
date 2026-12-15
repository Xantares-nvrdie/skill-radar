package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"skillradar/api/internal/api"
	"skillradar/api/internal/model"
	"skillradar/api/internal/service"
)

const (
	refreshCookieName = "sr_refresh"
	sessionCookieName = "sr_session"
)

func (s *Server) PostAuthRegister(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	var req struct {
		Email    *string `json:"email"`
		Password *string `json:"password"`
		FullName *string `json:"full_name"`
	}
	if !decodeJSONBody(c, &req) {
		return
	}

	var missing []api.ErrorDetail
	if req.Email == nil {
		missing = append(missing, api.ErrorDetail{Field: "email", Message: "is required"})
	}
	if req.Password == nil {
		missing = append(missing, api.ErrorDetail{Field: "password", Message: "is required"})
	}
	if req.FullName == nil {
		missing = append(missing, api.ErrorDetail{Field: "full_name", Message: "is required"})
	}
	if len(missing) > 0 {
		WriteError(c, http.StatusBadRequest, api.VALIDATIONERROR, "Request validation failed", missing)
		return
	}

	session, err := s.auth.Register(c.Request.Context(), *req.Email, *req.Password, *req.FullName)
	if err != nil {
		HandleDomainError(c, err)
		return
	}

	s.setSessionCookies(c, session)
	c.JSON(http.StatusCreated, session.Response)
}

func (s *Server) PostAuthLogin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	var req struct {
		Email    *string `json:"email"`
		Password *string `json:"password"`
	}
	if !decodeJSONBody(c, &req) {
		return
	}

	var missing []api.ErrorDetail
	if req.Email == nil {
		missing = append(missing, api.ErrorDetail{Field: "email", Message: "is required"})
	}
	if req.Password == nil {
		missing = append(missing, api.ErrorDetail{Field: "password", Message: "is required"})
	}
	if len(missing) > 0 {
		WriteError(c, http.StatusBadRequest, api.VALIDATIONERROR, "Request validation failed", missing)
		return
	}

	session, err := s.auth.Login(c.Request.Context(), *req.Email, *req.Password)
	if err != nil {
		HandleDomainError(c, err)
		return
	}

	s.setSessionCookies(c, session)
	c.JSON(http.StatusOK, session.Response)
}

func (s *Server) PostAuthRefresh(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	rawCookie, _ := c.Cookie(refreshCookieName)
	session, err := s.auth.Refresh(c.Request.Context(), rawCookie)
	if err != nil {
		// Keep cookies only for benign multi-tab grace-period races (SRS §8.4).
		if !errors.Is(err, model.ErrTokenRotated) {
			s.clearSessionCookies(c)
		}
		HandleDomainError(c, err)
		return
	}

	s.setSessionCookies(c, session)
	c.JSON(http.StatusOK, session.Response)
}

func (s *Server) PostAuthLogout(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	rawCookie, _ := c.Cookie(refreshCookieName)
	_ = s.auth.Logout(c.Request.Context(), rawCookie)
	s.clearSessionCookies(c)
	c.Status(http.StatusNoContent)
}

func (s *Server) setSessionCookies(c *gin.Context, session service.AuthSession) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     refreshCookieName,
		Value:    session.RawRefreshToken,
		Path:     "/api/auth",
		MaxAge:   session.CookieMaxAge,
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "1",
		Path:     "/",
		MaxAge:   session.CookieMaxAge,
		HttpOnly: false,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookies(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     "/api/auth",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: false,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}
