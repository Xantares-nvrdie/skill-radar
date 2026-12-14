package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"skillradar/api/internal/api"
)

const MaxBodyBytes int64 = 64 * 1024

func BodyLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > MaxBodyBytes {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, api.ErrorResponse{
				Success: false,
				Error: api.ErrorBody{
					Code:      api.PAYLOADTOOLARGE,
					Message:   "Request body exceeds 64 KB limit",
					RequestId: GetRequestID(c),
				},
			})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxBodyBytes)
		c.Next()
	}
}
