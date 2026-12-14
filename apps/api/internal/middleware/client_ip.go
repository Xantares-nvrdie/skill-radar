package middleware

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const ClientIPKey = "client_ip"

// ClientIP resolves the end-user IP using either the authenticated Next.js proxy
// (X-Proxy-Secret + X-Client-IP) or X-Forwarded-For hop counting for direct traffic (SRS §8.5).
func ClientIP(proxySecrets []string, trustedProxyHops int) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := resolveClientIP(c.Request, proxySecrets, trustedProxyHops)
		c.Set(ClientIPKey, ip)
		c.Next()
	}
}

func GetClientIP(c *gin.Context) string {
	if v, ok := c.Get(ClientIPKey); ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return remoteIP(c.Request.RemoteAddr)
}

func resolveClientIP(r *http.Request, proxySecrets []string, trustedProxyHops int) string {
	presented := r.Header.Get("X-Proxy-Secret")
	if presented != "" && secretMatches(presented, proxySecrets) {
		if ip := parseCleanIP(r.Header.Get("X-Client-IP")); ip != "" {
			return ip
		}
	}

	if trustedProxyHops > 0 {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			idx := len(parts) - trustedProxyHops
			if idx < 0 {
				idx = 0
			}
			if idx < len(parts) {
				if ip := parseCleanIP(parts[idx]); ip != "" {
					return ip
				}
			}
		}
	}

	return remoteIP(r.RemoteAddr)
}

func secretMatches(presented string, secrets []string) bool {
	pb := []byte(presented)
	for _, s := range secrets {
		if s == "" {
			continue
		}
		if subtle.ConstantTimeCompare(pb, []byte(s)) == 1 {
			return true
		}
	}
	return false
}

func parseCleanIP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		trimmed = host
	}
	parsed := net.ParseIP(trimmed)
	if parsed == nil {
		return ""
	}
	return parsed.String()
}

func remoteIP(remoteAddr string) string {
	if ip := parseCleanIP(remoteAddr); ip != "" {
		return ip
	}
	return remoteAddr
}
