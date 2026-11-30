package middleware

import (
	"net/http"

	"dc-equipment-monitor/backend/internal/handler"
)

func RequireRole(role string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Context().Value(handler.CtxRole) != role {
			handler.WriteErr(w, r, 403, "FORBIDDEN", "forbidden")
			return
		}
		next.ServeHTTP(w, r)
	})
}
