package monitor

import (
	"context"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Monitor struct {
	Pool   *pgxpool.Pool
	epoch  int64
	cancel context.CancelFunc
}

type settings struct {
	interval    time.Duration
	timeout     time.Duration
	concurrency int
	staleAfter  time.Duration
}

type job struct {
	targetID int64
	addr     string
	port     int
	rev      int64
	settVer  int64
}

func New(pool *pgxpool.Pool) *Monitor {
	return &Monitor{Pool: pool}
}

func (m *Monitor) loadSettings(ctx context.Context) (settings, error) {
	var intervalSeconds, timeoutMs, concurrency, stale int
	err := m.Pool.QueryRow(ctx, `SELECT interval_seconds, timeout_ms, concurrency, stale_after_seconds FROM settings WHERE id=1`).
		Scan(&intervalSeconds, &timeoutMs, &concurrency, &stale)
	if err != nil {
		return settings{}, err
	}
	if concurrency < 1 {
		concurrency = 1
	}
	return settings{
		interval:    time.Duration(intervalSeconds) * time.Second,
		timeout:     time.Duration(timeoutMs) * time.Millisecond,
		concurrency: concurrency,
		staleAfter:  time.Duration(stale) * time.Second,
	}, nil
}

func (m *Monitor) Start(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	conn, err := m.Pool.Acquire(ctx)
	if err != nil {
		slog.Error("monitor: no se pudo adquirir conexión", "err", err)
		return
	}
	defer conn.Release()

	var got bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(42)`).Scan(&got); err != nil {
		slog.Error("monitor: advisory lock", "err", err)
		return
	}
	if !got {
		slog.Info("monitor: otra instancia tiene el lock, se omite")
		return
	}
	if _, err := m.Pool.Exec(ctx, `UPDATE runtime SET epoch=epoch+1, updated_at=now() WHERE id=1`); err != nil {
		slog.Error("monitor: incrementar epoch", "err", err)
		return
	}
	if err := m.Pool.QueryRow(ctx, `SELECT epoch FROM runtime WHERE id=1`).Scan(&m.epoch); err != nil {
		slog.Error("monitor: leer epoch", "err", err)
		return
	}
	slog.Info("monitor: líder activo", "epoch", m.epoch)

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock(42)`)
			return
		case <-ticker.C:
			st, err := m.loadSettings(ctx)
			if err != nil {
				slog.Error("monitor: leer settings", "err", err)
				continue
			}
			jobs, err := m.dueTargets(ctx)
			if err != nil {
				slog.Error("monitor: consultar targets vencidos", "err", err)
				continue
			}
			if len(jobs) == 0 {
				continue
			}
			sem := make(chan struct{}, st.concurrency)
			var wg sync.WaitGroup
			for _, j := range jobs {
				sem <- struct{}{}
				wg.Add(1)
				go func(j job) {
					defer wg.Done()
					defer func() { <-sem }()
					m.runCheck(ctx, j, st.timeout, st.interval)
				}(j)
			}
			wg.Wait()
		}
	}
}

func (m *Monitor) dueTargets(ctx context.Context) ([]job, error) {
	rows, err := m.Pool.Query(ctx, `SELECT t.id, t.equipment_id, e.address, t.tcp_port, t.monitor_revision, s.version FROM tcp_target t JOIN equipment e ON e.id=t.equipment_id JOIN settings s ON s.id=1 WHERE e.monitoring_enabled=true AND t.monitoring_enabled=true AND (t.next_due_at IS NULL OR t.next_due_at <= now())`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []job
	for rows.Next() {
		var j job
		var equipID int64
		if err := rows.Scan(&j.targetID, &equipID, &j.addr, &j.port, &j.rev, &j.settVer); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

func (m *Monitor) runCheck(ctx context.Context, j job, timeout, interval time.Duration) {
	if ctx.Err() != nil {
		return
	}
	start := time.Now()
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(j.addr, strconv.Itoa(j.port)), timeout)
	status := "AVAILABLE"
	var errCode *string
	var errText *string
	if err != nil {
		status = "UNAVAILABLE"
		ec := "CONNECTION_ERROR"
		et := err.Error()
		errCode = &ec
		errText = &et
	}
	if conn != nil {
		conn.Close()
	}
	finished := time.Now()
	dur := int(finished.Sub(start).Milliseconds())

	var curRev int64
	var curMon, curEquipMon bool
	if err := m.Pool.QueryRow(ctx, `SELECT t.monitor_revision, t.monitoring_enabled, e.monitoring_enabled FROM tcp_target t JOIN equipment e ON e.id=t.equipment_id WHERE t.id=$1`, j.targetID).Scan(&curRev, &curMon, &curEquipMon); err != nil {
		slog.Error("monitor: verificar target", "target", j.targetID, "err", err)
		return
	}
	if curRev != j.rev || !curMon || !curEquipMon {
		return
	}
	runID := uuid.New().String()
	if _, err := m.Pool.Exec(ctx, `INSERT INTO probe_result (run_id, target_id, monitor_revision, settings_version, executor_epoch, address_snapshot, port_snapshot, status, started_at, finished_at, duration_ms, error_code, error_text) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		runID, j.targetID, j.rev, j.settVer, m.epoch, j.addr, j.port, status, start.UTC(), finished.UTC(), dur, errCode, errText); err != nil {
		slog.Error("monitor: insertar probe_result", "target", j.targetID, "err", err)
		return
	}
	if _, err := m.Pool.Exec(ctx, `INSERT INTO current_observation (target_id, monitor_revision, run_id, status, checked_at, duration_ms, error_code, error_text) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (target_id) DO UPDATE SET monitor_revision=$2, run_id=$3, status=$4, checked_at=$5, duration_ms=$6, error_code=$7, error_text=$8`,
		j.targetID, j.rev, runID, status, finished.UTC(), dur, errCode, errText); err != nil {
		slog.Error("monitor: insertar current_observation", "target", j.targetID, "err", err)
		return
	}
	if _, err := m.Pool.Exec(ctx, `UPDATE tcp_target SET next_due_at=$1 WHERE id=$2`, finished.Add(interval), j.targetID); err != nil {
		slog.Error("monitor: actualizar next_due_at", "target", j.targetID, "err", err)
	}
}
