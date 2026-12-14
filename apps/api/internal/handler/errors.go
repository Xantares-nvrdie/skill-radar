package handler

import (
	"github.com/gin-gonic/gin"

	"skillradar/api/internal/api"
	"skillradar/api/internal/middleware"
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
