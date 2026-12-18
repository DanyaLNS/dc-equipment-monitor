package repository

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type TargetRepo struct{ Pool *pgxpool.Pool }

func (r *TargetRepo) Create(ctx context.Context, equipID int64, port int, label *string, mon bool) (int64, error) {
	var id int64
	err := r.Pool.QueryRow(ctx, `INSERT INTO tcp_target (equipment_id, tcp_port, label, monitoring_enabled) VALUES ($1,$2,$3,$4) RETURNING id`,
		equipID, port, label, mon).Scan(&id)
	return id, err
}

func (r *TargetRepo) Get(ctx context.Context, id int64) (map[string]any, int64, error) {
	var equipID int64
	var port int
	var label *string
	var mon bool
	var rev, ver int64
	var created, updated time.Time
	var nextDue *time.Time
	err := r.Pool.QueryRow(ctx, `SELECT equipment_id, tcp_port, label, monitoring_enabled, monitor_revision, version, next_due_at, created_at, updated_at FROM tcp_target WHERE id=$1`, id).
		Scan(&equipID, &port, &label, &mon, &rev, &ver, &nextDue, &created, &updated)
	if err != nil {
		return nil, 0, err
	}
	var nextDueStr *string
	if nextDue != nil {
		s := nextDue.UTC().Format(time.RFC3339)
		nextDueStr = &s
	}
	m := map[string]any{"id": strconv.FormatInt(id, 10), "equipment_id": strconv.FormatInt(equipID, 10), "tcp_port": port, "label": label, "monitoring_enabled": mon, "monitor_revision": rev, "version": ver, "next_due_at": nextDueStr, "created_at": created.UTC().Format(time.RFC3339), "updated_at": updated.UTC().Format(time.RFC3339)}
	return m, ver, nil
}

func (r *TargetRepo) ListByEquipment(ctx context.Context, equipID int64) ([]map[string]any, error) {
	rows, err := r.Pool.Query(ctx, `
        SELECT t.id, t.equipment_id, t.tcp_port, t.label, t.monitoring_enabled, t.monitor_revision, t.version, t.next_due_at, t.created_at, t.updated_at,
            (e.monitoring_enabled AND t.monitoring_enabled) AS effective_monitoring_enabled,
            CASE
                WHEN NOT (e.monitoring_enabled AND t.monitoring_enabled) THEN 'DISABLED'
                WHEN c.status IS NULL THEN 'NOT_CHECKED'
                WHEN c.checked_at + make_interval(secs => s.stale_after_seconds) <= now() THEN 'STALE'
                ELSE c.status
            END AS state,
            CASE WHEN c.status IS NOT NULL THEN jsonb_build_object(
                'status', c.status, 'checked_at', c.checked_at, 'duration_ms', c.duration_ms,
                'error_code', c.error_code, 'error_text', c.error_text,
                'resolved_ip', c.resolved_ip, 'run_id', c.run_id
            ) END AS last_result,
            c.checked_at + make_interval(secs => s.stale_after_seconds) AS stale_at
        FROM tcp_target t
        JOIN equipment e ON e.id = t.equipment_id
        JOIN settings s ON s.id = 1
        LEFT JOIN current_observation c ON c.target_id = t.id AND c.monitor_revision = t.monitor_revision
        WHERE t.equipment_id = $1
        ORDER BY t.tcp_port ASC, t.id ASC
    `, equipID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, equip int64
		var port int
		var label *string
		var mon bool
		var rev, ver int64
		var nextDue, staleAt *time.Time
		var effective bool
		var state string
		var lastResult map[string]any
		var created, updated time.Time
		if err := rows.Scan(&id, &equip, &port, &label, &mon, &rev, &ver, &nextDue, &created, &updated, &effective, &state, &staleAt, &lastResult); err != nil {
			return nil, err
		}
		var nextDueStr *string
		if nextDue != nil {
			s := nextDue.UTC().Format(time.RFC3339)
			nextDueStr = &s
		}
		items = append(items, map[string]any{"id": strconv.FormatInt(id, 10), "equipment_id": strconv.FormatInt(equip, 10), "tcp_port": port, "label": label, "monitoring_enabled": mon, "monitor_revision": rev, "version": ver, "next_due_at": nextDueStr, "created_at": created.UTC().Format(time.RFC3339), "updated_at": updated.UTC().Format(time.RFC3339), "effective_monitoring_enabled": effective, "state": state, "last_result": lastResult, "stale_at": staleAt})
	}
	return items, rows.Err()
}

func (r *TargetRepo) Update(ctx context.Context, id int64, port *int, label *string, mon *bool, setLabel bool, ver int64) error {
	ct, err := r.Pool.Exec(ctx, `UPDATE tcp_target SET tcp_port=COALESCE($1,tcp_port), label=CASE WHEN $6 THEN $2 ELSE label END, monitoring_enabled=COALESCE($3,monitoring_enabled), version=version+1, updated_at=now() WHERE id=$4 AND version=$5`,
		port, label, mon, id, ver, setLabel)
	if err == nil && ct.RowsAffected() == 0 {
		return fmt.Errorf("VERSION_CONFLICT")
	}
	return err
}

func (r *TargetRepo) ListHistory(ctx context.Context, targetID int64, from, to *time.Time, status string, page, size int) ([]map[string]any, int, error) {
	const filter = ` FROM probe_result WHERE target_id=$1
        AND ($2::timestamptz IS NULL OR finished_at >= $2)
        AND ($3::timestamptz IS NULL OR finished_at < $3)
        AND ($4='' OR status=$4)`
	var total int
	if err := r.Pool.QueryRow(ctx, "SELECT count(*)"+filter, targetID, from, to, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.Pool.Query(ctx, `SELECT id, run_id, target_id, monitor_revision, settings_version, address_snapshot, port_snapshot, resolved_ip, status, started_at, finished_at, duration_ms, error_code, error_text`+filter+` ORDER BY finished_at DESC, id DESC LIMIT $5 OFFSET $6`, targetID, from, to, status, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, target int64
		var runID string
		var monRev, settVer int64
		var addr string
		var port int
		var resolvedIP *string
		var status string
		var started, finished time.Time
		var dur int
		var errCode, errText *string
		if err := rows.Scan(&id, &runID, &target, &monRev, &settVer, &addr, &port, &resolvedIP, &status, &started, &finished, &dur, &errCode, &errText); err != nil {
			return nil, 0, err
		}
		items = append(items, map[string]any{"id": strconv.FormatInt(id, 10), "run_id": runID, "target_id": strconv.FormatInt(target, 10), "monitor_revision": monRev, "settings_version": settVer, "address_snapshot": addr, "port_snapshot": port, "resolved_ip": resolvedIP, "status": status, "started_at": started.UTC().Format(time.RFC3339Nano), "finished_at": finished.UTC().Format(time.RFC3339Nano), "duration_ms": dur, "error_code": errCode, "error_text": errText})
	}
	return items, total, rows.Err()
}
func (r *TargetRepo) Delete(ctx context.Context, id int64, ver int64) error {
	ct, err := r.Pool.Exec(ctx, `DELETE FROM tcp_target WHERE id=$1 AND version=$2`, id, ver)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("VERSION_CONFLICT")
	}
	return nil
}
func (r *TargetRepo) ListAll(ctx context.Context) ([]map[string]any, error) {
	rows, err := r.Pool.Query(ctx, `SELECT id, equipment_id, tcp_port, label, monitoring_enabled, monitor_revision, version, next_due_at, created_at, updated_at FROM tcp_target ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []map[string]any
	for rows.Next() {
		var id, equip int64
		var port int
		var label *string
		var mon bool
		var rev, ver int64
		var nextDue *time.Time
		var created, updated time.Time
		if err := rows.Scan(&id, &equip, &port, &label, &mon, &rev, &ver, &nextDue, &created, &updated); err != nil {
			return nil, err
		}
		var nextDueStr *string
		if nextDue != nil {
			s := nextDue.UTC().Format(time.RFC3339)
			nextDueStr = &s
		}
		items = append(items, map[string]any{"id": id, "equipment_id": equip, "tcp_port": port, "label": label, "monitoring_enabled": mon, "monitor_revision": rev, "version": ver, "next_due_at": nextDueStr, "created_at": created.UTC().Format(time.RFC3339), "updated_at": updated.UTC().Format(time.RFC3339), "effective_monitoring_enabled": mon, "state": "NOT_CHECKED", "last_result": nil, "stale_at": nil})
	}
	return items, nil
}

func (r *TargetRepo) Counts(ctx context.Context) (map[string]any, error) {
	var total, avail, unavail, notChecked, disabled, stale int
	err := r.Pool.QueryRow(ctx, `
        SELECT
            (SELECT count(*) FROM tcp_target),
            (SELECT count(*) FROM tcp_target t JOIN current_observation c ON c.target_id=t.id WHERE c.status='AVAILABLE'),
            (SELECT count(*) FROM tcp_target t JOIN current_observation c ON c.target_id=t.id WHERE c.status='UNAVAILABLE'),
            (SELECT count(*) FROM tcp_target t LEFT JOIN current_observation c ON c.target_id=t.id WHERE c.status IS NULL),
            (SELECT count(*) FROM tcp_target t WHERE t.monitoring_enabled = false),
            (SELECT count(*) FROM tcp_target t JOIN current_observation c ON c.target_id=t.id WHERE c.checked_at < now() - interval '120 seconds')
    `).Scan(&total, &avail, &unavail, &notChecked, &disabled, &stale)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"total": total, "available": avail, "unavailable": unavail,
		"not_checked": notChecked, "disabled": disabled, "stale": stale,
	}, nil
}
