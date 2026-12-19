package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"dc-equipment-monitor/backend/internal/config"
	"dc-equipment-monitor/backend/internal/handler"
	"dc-equipment-monitor/backend/internal/middleware"
	"dc-equipment-monitor/backend/internal/monitor"
	"dc-equipment-monitor/backend/internal/ops"
	"dc-equipment-monitor/backend/internal/repository"
)

// migrations cargadas de ./migrations al ejecutar el binario (cwd = backend)

func main() {
	cfg := config.Load()
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL no configurada")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	if err := runMigrations(ctx, pool); err != nil {
		log.Fatal(err)
	}

	if len(os.Args) > 1 && os.Args[1] == "create-user" {
		// Uso: create-user <login> <role>
		// La contraseña se toma de CREATE_USER_PASSWORD o de stdin (no de args).
		if len(os.Args) < 4 {
			log.Fatal("usage: create-user <login> <role>  (password desde CREATE_USER_PASSWORD o stdin)")
		}
		login := os.Args[2]
		role := os.Args[3]
		password := os.Getenv("CREATE_USER_PASSWORD")
		if password == "" {
			fmt.Print("Password: ")
			r := bufio.NewReader(os.Stdin)
			line, err := r.ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				log.Fatal(err)
			}
			password = strings.TrimRight(line, "\r\n")
		}
		if password == "" {
			log.Fatal("password vacío")
		}
		ur := &repository.UserRepo{Pool: pool}
		id, err := ur.Create(ctx, login, password, role)
		if err != nil {
			log.Fatal(err)
		}
		slog.Info("usuario creado", "id", id, "login", login)
		return
	}

	m := monitor.New(pool)
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	go m.Start(runCtx)

	ops.StartCleanup(runCtx, pool)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           newRouter(pool, cfg.CookieSecure),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		slog.Info("escuchando", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	slog.Info("apagando iniciado")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cancelRun()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("error al apagar", "err", err)
	}
	slog.Info("apagado")
}

func runMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	entries, err := os.ReadDir("migrations")
	if err != nil {
		return err
	}
	var ups []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".up.sql") {
			ups = append(ups, e.Name())
		}
	}
	sort.Strings(ups)
	for _, name := range ups {
		var applied bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name=$1)`, name).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}
		b, err := os.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(b)); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(name) VALUES ($1)`, name); err != nil {
			tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		slog.Info("migration aplicada", "migration", name)
	}
	return nil
}

func newRouter(pool *pgxpool.Pool, cookieSecure bool) http.Handler {
	mux := http.NewServeMux()
	ur := &repository.UserRepo{Pool: pool}
	sr := &repository.SessionRepo{Pool: pool}
	ah := &handler.AuthHandler{Pool: pool, Users: ur, Sessions: sr, Limiter: &repository.LimiterRepo{Pool: pool}, CookieSecure: cookieSecure}
	mw := &middleware.AuthMW{Pool: pool, Users: ur, Sessions: sr}

	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("# HELP up 1\nup 1\n"))
	})
	mux.HandleFunc("/health/live", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"status":"not_ready"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ready"}`))
	})
	mux.HandleFunc("POST /api/v1/auth/login", ah.Login)
	mux.Handle("GET /api/v1/auth/me", mw.Require(http.HandlerFunc(ah.Me)))
	mux.Handle("POST /api/v1/auth/logout", mw.Require(http.HandlerFunc(ah.Logout)))
	rh := &handler.RackHandler{Pool: pool, Repo: &repository.RackRepo{Pool: pool}}
	mux.Handle("GET /api/v1/racks", mw.Require(http.HandlerFunc(rh.List)))
	mux.Handle("POST /api/v1/racks", mw.Require(http.HandlerFunc(rh.Create)))
	mux.Handle("GET /api/v1/racks/{id}", mw.Require(http.HandlerFunc(rh.Get)))
	mux.Handle("PATCH /api/v1/racks/{id}", mw.Require(http.HandlerFunc(rh.Update)))
	mux.Handle("DELETE /api/v1/racks/{id}", mw.Require(http.HandlerFunc(rh.Delete)))

	eh := &handler.EquipmentHandler{Pool: pool, Repo: &repository.EquipmentRepo{Pool: pool}, Targets: &repository.TargetRepo{Pool: pool}}
	th := &handler.TargetHandler{Pool: pool, Repo: &repository.TargetRepo{Pool: pool}}
	mux.Handle("GET /api/v1/equipment", mw.Require(http.HandlerFunc(eh.List)))
	mux.Handle("POST /api/v1/equipment", mw.Require(http.HandlerFunc(eh.Create)))
	mux.Handle("GET /api/v1/equipment/{id}", mw.Require(http.HandlerFunc(eh.Get)))
	mux.Handle("PATCH /api/v1/equipment/{id}", mw.Require(http.HandlerFunc(eh.Update)))
	mux.Handle("DELETE /api/v1/equipment/{id}", mw.Require(http.HandlerFunc(eh.Delete)))
	mux.Handle("GET /api/v1/equipment/{id}/view", mw.Require(http.HandlerFunc(eh.View)))
	mux.Handle("POST /api/v1/equipment/{id}/targets", mw.Require(http.HandlerFunc(th.Create)))
	mux.Handle("GET /api/v1/targets", mw.Require(http.HandlerFunc(th.List)))
	mux.Handle("GET /api/v1/targets/{id}", mw.Require(http.HandlerFunc(th.Get)))
	mux.Handle("GET /api/v1/targets/{id}/history", mw.Require(http.HandlerFunc(th.History)))
	mux.Handle("PATCH /api/v1/targets/{id}", mw.Require(http.HandlerFunc(th.Update)))
	mux.Handle("DELETE /api/v1/targets/{id}", mw.Require(http.HandlerFunc(th.Delete)))
	sumh := &handler.SummaryHandler{Pool: pool}
	simh := &handler.SimulationHandler{Pool: pool, InvalidateSummary: sumh.Invalidate}
	mux.Handle("POST /api/v1/simulation/start", mw.Require(middleware.RequireRole("ADMIN", http.HandlerFunc(simh.Start))))
	sh := &handler.SettingsHandler{Pool: pool, Repo: &repository.SettingsRepo{Pool: pool}}
	ceh := &handler.ClientEventsHandler{}
	mux.Handle("GET /api/v1/summary", mw.Require(http.HandlerFunc(sumh.Get)))
	mux.Handle("GET /api/v1/settings", mw.Require(http.HandlerFunc(sh.Get)))
	mux.Handle("PATCH /api/v1/settings", mw.Require(http.HandlerFunc(sh.Update)))
	mux.Handle("POST /api/v1/client-events", mw.Require(http.HandlerFunc(ceh.Post)))
	// Límite de tamaño de body + validación de Origin.
	return middleware.BodyLimit(middleware.OriginCheck(mux), 1<<20)
}
