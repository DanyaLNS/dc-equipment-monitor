package middleware

import (
	"context"
	"crypto/subtle"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"dc-equipment-monitor/backend/internal/handler"
	"dc-equipment-monitor/backend/internal/repository"
)

type AuthMW struct {
	Pool     *pgxpool.Pool
	Users    *repository.UserRepo
	Sessions *repository.SessionRepo
}

func (m *AuthMW) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("session")
		if err != nil {
			handler.WriteErr(w, r, 401, "UNAUTHENTICATED", "unauthenticated")
			return
		}
		uid, av, lastAct, revoked, err := m.Sessions.Get(r.Context(), c.Value)
		if err != nil {
			handler.WriteErr(w, r, 401, "UNAUTHENTICATED", "unauthenticated")
			return
		}
		if revoked != nil {
			handler.WriteErr(w, r, 401, "UNAUTHENTICATED", "unauthenticated")
			return
		}
		if time.Since(lastAct) > 8*time.Hour+30*time.Minute {
			handler.WriteErr(w, r, 401, "UNAUTHENTICATED", "unauthenticated")
			return
		}
		// Renueva last_activity_at de forma throttled para que la sesión
		// sea idle-timeout y no caduque 8h30m tras el login.
		if time.Since(lastAct) > time.Minute {
			_ = m.Sessions.Touch(r.Context(), c.Value)
		}
		// CSRF: token por sesión, guardado en BD y comparado en tiempo constante.
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			stored, ok, err := m.Sessions.GetCSRFToken(r.Context(), c.Value)
			if err != nil || !ok || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(stored)) != 1 {
				WriteErr(w, r, 403, "CSRF_FAILED", "invalid csrf token")
				return
			}
		}
		login, role, active, curAV, err := m.Users.GetByID(r.Context(), uid)
		_ = login
		if err != nil || !active || curAV != av {
			handler.WriteErr(w, r, 401, "UNAUTHENTICATED", "unauthenticated")
			return
		}
		if r.Method != http.MethodGet && r.URL.Path != "/api/v1/auth/logout" &&
			r.URL.Path != "/api/v1/client-events" && role != "ADMIN" {
			handler.WriteErr(w, r, 403, "FORBIDDEN", "admin role required")
			return
		}
		ctx := context.WithValue(r.Context(), handler.CtxUserID, uid)
		ctx = context.WithValue(ctx, handler.CtxRole, role)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func WriteErr(w http.ResponseWriter, r *http.Request, status int, code, msg string) {
	handler.WriteErr(w, r, status, code, msg)
}
