package middleware

import (
	"net/http"
	"net/url"
	"strings"
)

// OriginCheck valida el header Origin para métodos no-GET (protección CSRF básica).
// La comparación del token CSRF por sesión se hace en AuthMW.Require.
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
		next.ServeHTTP(w, r)
	})
}

// BodyLimit limita el tamaño del cuerpo de la petición para evitar agotamiento de memoria.
func BodyLimit(next http.Handler, maxBytes int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
		next.ServeHTTP(w, r)
	})
}
