package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"skillradar/api/internal/api"
	"skillradar/api/internal/middleware"
	"skillradar/api/internal/model"
)

func WriteError(c *gin.Context, status int, code api.ErrorBodyCode, message string, details []api.ErrorDetail) {
	body := api.ErrorBody{
		Code:      code,
		Message:   message,
		RequestId: middleware.GetRequestID(c),
	}
	if len(details) > 0 {
		body.Details = &details
	}
	c.JSON(status, api.ErrorResponse{
		Success: false,
		Error:   body,
	})
}

func HandleDomainError(c *gin.Context, err error) {
	var valErr *model.ValidationError
	if errors.As(err, &valErr) {
		details := make([]api.ErrorDetail, 0, len(valErr.Details))
		for _, d := range valErr.Details {
			details = append(details, api.ErrorDetail{
				Field:   d.Field,
				Message: d.Message,
			})
		}
		WriteError(c, http.StatusBadRequest, api.VALIDATIONERROR, valErr.Message, details)
		return
	}

	switch {
	case errors.Is(err, model.ErrSameRole):
		WriteError(c, http.StatusBadRequest, api.SAMEROLE, "role_a and role_b must be distinct", nil)
	case errors.Is(err, model.ErrRoleNotFound):
		WriteError(c, http.StatusNotFound, api.ROLENOTFOUND, "Role not found", nil)
	case errors.Is(err, model.ErrNotFound):
		WriteError(c, http.StatusNotFound, api.NOTFOUND, "Resource not found", nil)
	case errors.Is(err, model.ErrEmailTaken):
		WriteError(c, http.StatusConflict, api.EMAILTAKEN, "Email is already registered", nil)
	case errors.Is(err, model.ErrInvalidCredentials):
		WriteError(c, http.StatusUnauthorized, api.INVALIDCREDENTIALS, "Invalid email or password", nil)
	case errors.Is(err, model.ErrUnauthorized):
		WriteError(c, http.StatusUnauthorized, api.UNAUTHORIZED, "Unauthorized", nil)
	case errors.Is(err, model.ErrTokenExpired):
		WriteError(c, http.StatusUnauthorized, api.TOKENEXPIRED, "Access token expired", nil)
	case errors.Is(err, model.ErrInvalidRefreshToken):
		WriteError(c, http.StatusUnauthorized, api.INVALIDREFRESHTOKEN, "Invalid or expired refresh token", nil)
	case errors.Is(err, model.ErrTokenRotated):
		WriteError(c, http.StatusUnauthorized, api.TOKENROTATED, "Refresh token was recently rotated", nil)
	case errors.Is(err, model.ErrRefreshTokenReused):
		WriteError(c, http.StatusUnauthorized, api.REFRESHTOKENREUSED, "Refresh token reuse detected; session revoked", nil)
	case errors.Is(err, model.ErrSessionExpired):
		WriteError(c, http.StatusUnauthorized, api.SESSIONEXPIRED, "Session has expired; please log in again", nil)
	case errors.Is(err, model.ErrTooManyAttempts):
		WriteError(c, http.StatusTooManyRequests, api.TOOMANYATTEMPTS, "Too many failed login attempts; please try again later", nil)
	case errors.Is(err, context.DeadlineExceeded):
		slog.Warn("request timed out",
			slog.String("request_id", middleware.GetRequestID(c)),
			slog.String("error", err.Error()),
		)
		WriteError(c, http.StatusServiceUnavailable, api.SERVICEUNAVAILABLE, "Service temporarily unavailable", nil)
	default:
		slog.Error("unhandled handler error",
			slog.String("request_id", middleware.GetRequestID(c)),
			slog.String("error", err.Error()),
		)
		WriteError(c, http.StatusInternalServerError, api.INTERNALERROR, "Internal server error", nil)
	}
}
