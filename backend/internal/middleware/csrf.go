package middleware

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"

	"dc-equipment-monitor/backend/internal/auth"
)

func OriginCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if value := r.Header.Get("Origin"); value != "" {
			origin, err := url.Parse(value)
			if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") || !strings.EqualFold(origin.Host, r.Host) {
				WriteErr(w, r, 403, "CSRF_FAILED", "origin mismatch")
				return
			}
		}
		if r.URL.Path != "/api/v1/auth/login" {
			if c, err := r.Cookie("session"); err == nil &&
				subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(auth.CSRFToken(c.Value))) != 1 {
				WriteErr(w, r, 403, "CSRF_FAILED", "invalid csrf token")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
