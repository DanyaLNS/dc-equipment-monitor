package handler

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SimulationHandler struct {
	Pool              *pgxpool.Pool
	InvalidateSummary func()
}

func (h *SimulationHandler) Start(w http.ResponseWriter, r *http.Request) {
	tx, err := h.Pool.Begin(r.Context())
	if err != nil {
		WriteErr(w, r, 500, "INTERNAL_ERROR", "internal")
		return
	}
	defer tx.Rollback(r.Context())

	// remove previous demo data
	tx.Exec(r.Context(), `DELETE FROM probe_result WHERE target_id IN (SELECT t.id FROM tcp_target t JOIN equipment e ON e.id=t.equipment_id WHERE e.inventory_number LIKE 'DEMO-%')`)
	tx.Exec(r.Context(), `DELETE FROM current_observation WHERE target_id IN (SELECT t.id FROM tcp_target t JOIN equipment e ON e.id=t.equipment_id WHERE e.inventory_number LIKE 'DEMO-%')`)
	tx.Exec(r.Context(), `DELETE FROM tcp_target WHERE equipment_id IN (SELECT id FROM equipment WHERE inventory_number LIKE 'DEMO-%')`)
	tx.Exec(r.Context(), `DELETE FROM equipment WHERE inventory_number LIKE 'DEMO-%'`)
	tx.Exec(r.Context(), `DELETE FROM rack WHERE name='DEMO-Rack'`)

	// create rack
	var rackID int64
	tx.QueryRow(r.Context(), `INSERT INTO rack (name, location, description) VALUES ('DEMO-Rack','Demo','Demo rack') RETURNING id`).Scan(&rackID)

	// demo equipments
	demos := []struct {
		name string
		inv  string
		addr string
	}{
		{"demo-srv-1", "DEMO-001", "10.10.0.5"},
		{"demo-srv-2", "DEMO-002", "10.10.0.6"},
		{"demo-net-1", "DEMO-003", "10.10.0.7"},
		{"demo-stor-1", "DEMO-004", "10.10.0.8"},
	}
	equipCount := 0
	portCount := 0
	histCount := 0
	for _, d := range demos {
		var equipID int64
		tx.QueryRow(r.Context(), `INSERT INTO equipment (rack_id, name, inventory_number, type, address, monitoring_enabled) VALUES ($1,$2,$3,'SERVER',$4,true) RETURNING id`, rackID, d.name, d.inv, d.addr).Scan(&equipID)
		equipCount++
		// 1-2 ports
		ports := []int{80, 443}
		for i, p := range ports {
			if i == 1 && equipCount%2 == 0 {
				continue
			}
			var targetID int64
			tx.QueryRow(r.Context(), `INSERT INTO tcp_target (equipment_id, tcp_port, label, monitoring_enabled, monitor_revision) VALUES ($1,$2,$3,true,1) RETURNING id`, equipID, p, "port").Scan(&targetID)
			portCount++
			// current observation
			status := "AVAILABLE"
			if equipCount%2 == 0 && p == 443 {
				status = "UNAVAILABLE"
			}
			runID := uuid.New().String()
			tx.Exec(r.Context(), `INSERT INTO current_observation (target_id, monitor_revision, run_id, status, checked_at, duration_ms) VALUES ($1,1,$2,$3,now(),10)`, targetID, runID, status)
			// history rows
			for j := 0; j < 3; j++ {
				s := status
				if j == 1 {
					s = "UNAVAILABLE"
				}
				ec := "TIMEOUT"
				var errCode *string
				if s == "UNAVAILABLE" {
					errCode = &ec
				}
				rowRunID := uuid.New().String()
				tx.Exec(r.Context(), `INSERT INTO probe_result (run_id, target_id, monitor_revision, settings_version, executor_epoch, address_snapshot, port_snapshot, status, started_at, finished_at, duration_ms, error_code) VALUES ($1,$2,1,1,1,$3,$4,$5,now(),now(),10,$6)`, rowRunID, targetID, d.addr, p, s, errCode)
				histCount++
			}
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteErr(w, r, 500, "INTERNAL_ERROR", "internal")
		return
	}

	if h.InvalidateSummary != nil {
		h.InvalidateSummary()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"data": map[string]any{
			"rack":              "DEMO-Rack",
			"equipment_created": equipCount,
			"ports_created":     portCount,
			"history_rows":      histCount,
		},
		"meta": map[string]any{"server_time": timeNow()},
	})
}
