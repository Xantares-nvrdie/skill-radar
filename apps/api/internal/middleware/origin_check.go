package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"skillradar/api/internal/api"
)

// OriginCheck enforces that POST /api/auth/* requests include an allowed Origin header (SRS §5 NFR-05).
func OriginCheck(allowedOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		norm := strings.ToLower(strings.TrimRight(strings.TrimSpace(o), "/"))
		if norm != "" {
			allowed[norm] = true
		}
	}

	return func(c *gin.Context) {
		origin := strings.ToLower(strings.TrimRight(strings.TrimSpace(c.GetHeader("Origin")), "/"))
		if origin == "" || !allowed[origin] {
			c.AbortWithStatusJSON(http.StatusForbidden, api.ErrorResponse{
				Success: false,
				Error: api.ErrorBody{
					Code:      api.FORBIDDENORIGIN,
					Message:   "Origin not allowed",
					RequestId: GetRequestID(c),
				},
			})
			return
		}
		c.Next()
	}
}
