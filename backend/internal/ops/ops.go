package ops

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// StartCleanup limpa datos antiguos usando retention_days de settings
// (antes estaba hardcodeado a 7 días) y audit a 30 días.
func StartCleanup(ctx context.Context, pool *pgxpool.Pool) {
	ticker := time.NewTicker(15 * time.Minute)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				var retention int
				if err := pool.QueryRow(ctx, `SELECT retention_days FROM settings WHERE id=1`).Scan(&retention); err != nil {
					slog.Error("cleanup: leer settings", "err", err)
					continue
				}
				if retention < 1 {
					retention = 7
				}
				if _, err := pool.Exec(ctx, `DELETE FROM probe_result WHERE finished_at < now() - make_interval(days => $1)`, retention); err != nil {
					slog.Error("cleanup: probe_result", "err", err)
				}
				if _, err := pool.Exec(ctx, `DELETE FROM audit WHERE occurred_at < now() - interval '30 days'`); err != nil {
					slog.Error("cleanup: audit", "err", err)
				}
				slog.Info("cleanup done", "retention_days", retention)
			}
		}
	}()
}
