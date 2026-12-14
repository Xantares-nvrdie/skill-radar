package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolveClientIP(t *testing.T) {
	secrets := []string{"new-secret", "old-secret"}

	tests := []struct {
		name       string
		remoteAddr string
		headers    map[string]string
		hops       int
		want       string
	}{
		{
			name:       "valid primary proxy secret trusts X-Client-IP",
			remoteAddr: "10.0.0.1:1234",
			headers: map[string]string{
				"X-Proxy-Secret":  "new-secret",
				"X-Client-IP":     "203.0.113.42",
				"X-Forwarded-For": "198.51.100.7",
			},
			hops: 1,
			want: "203.0.113.42",
		},
		{
			name:       "valid secondary rotated proxy secret trusts X-Client-IP",
			remoteAddr: "10.0.0.1:1234",
			headers: map[string]string{
				"X-Proxy-Secret": "old-secret",
				"X-Client-IP":    "2001:db8::1",
			},
			hops: 1,
			want: "2001:db8::1",
		},
		{
			name:       "invalid proxy secret ignores spoofed X-Client-IP and uses XFF hop",
			remoteAddr: "10.0.0.1:1234",
			headers: map[string]string{
				"X-Proxy-Secret":  "wrong",
				"X-Client-IP":     "1.2.3.4",
				"X-Forwarded-For": "198.51.100.1, 203.0.113.99",
			},
			hops: 1,
			want: "203.0.113.99",
		},
		{
			name:       "zero hops ignores XFF and uses RemoteAddr",
			remoteAddr: "127.0.0.1:54321",
			headers: map[string]string{
				"X-Forwarded-For": "198.51.100.1",
			},
			hops: 0,
			want: "127.0.0.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/health/live", nil)
			req.RemoteAddr = tt.remoteAddr
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			got := resolveClientIP(req, secrets, tt.hops)
			if got != tt.want {
				t.Fatalf("resolveClientIP() = %q, want %q", got, tt.want)
			}
		})
	}
}
