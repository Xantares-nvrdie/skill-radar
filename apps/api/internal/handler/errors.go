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

	if errors.Is(err, model.ErrSameRole) {
		WriteError(c, http.StatusBadRequest, api.SAMEROLE, "role_a and role_b must be distinct", nil)
		return
	}

	if errors.Is(err, model.ErrRoleNotFound) {
		WriteError(c, http.StatusNotFound, api.ROLENOTFOUND, "Role not found", nil)
		return
	}

	if errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("request timed out",
			slog.String("request_id", middleware.GetRequestID(c)),
			slog.String("error", err.Error()),
		)
		WriteError(c, http.StatusServiceUnavailable, api.SERVICEUNAVAILABLE, "Service temporarily unavailable", nil)
		return
	}

	slog.Error("unhandled handler error",
		slog.String("request_id", middleware.GetRequestID(c)),
		slog.String("error", err.Error()),
	)
	WriteError(c, http.StatusInternalServerError, api.INTERNALERROR, "Internal server error", nil)
}
