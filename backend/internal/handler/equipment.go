package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"dc-equipment-monitor/backend/internal/repository"
)

type EquipmentHandler struct {
	Pool    *pgxpool.Pool
	Repo    *repository.EquipmentRepo
	Targets *repository.TargetRepo
}

func (h *EquipmentHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	page := atoi(r.URL.Query().Get("page"), 1)
	size := atoi(r.URL.Query().Get("page_size"), 20)
	var rackID *int64
	if v := r.URL.Query().Get("rack_id"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			rackID = &n
		}
	}
	var typ *string
	if v := r.URL.Query().Get("type"); v != "" {
		typ = &v
	}
	var mon *bool
	if v := r.URL.Query().Get("monitoring_enabled"); v != "" {
		b := v == "true"
		mon = &b
	}
	items, total, err := h.Repo.List(r.Context(), q, rackID, typ, mon, r.URL.Query().Get("target_state"), page, size)
	if err != nil {
		WriteErr(w, r, 500, "INTERNAL_ERROR", "internal")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"items": items}, "meta": map[string]any{"server_time": timeNow(), "page": page, "page_size": size, "total": total}})
}

func (h *EquipmentHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RackID            int64  `json:"rack_id,string"`
		Name              string `json:"name"`
		InventoryNumber   string `json:"inventory_number"`
		Type              string `json:"type"`
		Address           string `json:"address"`
		MonitoringEnabled *bool  `json:"monitoring_enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		WriteErr(w, r, 400, "INVALID_JSON", "invalid")
		return
	}
	mon := true
	if body.MonitoringEnabled != nil {
		mon = *body.MonitoringEnabled
	}
	id, err := h.Repo.Create(r.Context(), body.RackID, body.Name, body.InventoryNumber, body.Type, body.Address, mon)
	if err != nil {
		WriteErr(w, r, 500, "INTERNAL_ERROR", err.Error())
		return
	}
	w.Header().Set("ETag", "\"equipment-"+strconv.FormatInt(id, 10)+"-v1\"")
	w.WriteHeader(201)
	json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": strconv.FormatInt(id, 10)}, "meta": map[string]any{"server_time": timeNow()}})
}

func (h *EquipmentHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	m, ver, err := h.Repo.Get(r.Context(), id)
	if err != nil {
		WriteErr(w, r, 404, "NOT_FOUND", "not found")
		return
	}
	w.Header().Set("ETag", "\"equipment-"+strconv.FormatInt(id, 10)+"-v"+strconv.FormatInt(ver, 10)+"\"")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"data": m, "meta": map[string]any{"server_time": timeNow()}})
}

func (h *EquipmentHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if r.Header.Get("If-Match") == "" {
		WriteErr(w, r, 428, "PRECONDITION_REQUIRED", "if-match required")
		return
	}
	ver, ok := matchVersion(r.Header.Get("If-Match"), "equipment-"+strconv.FormatInt(id, 10)+"-v")
	if !ok {
		WriteErr(w, r, 412, "VERSION_CONFLICT", "conflict")
		return
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		WriteErr(w, r, 400, "INVALID_JSON", "invalid")
		return
	}
	if raw, exists := body["rack_id"]; exists {
		value, _ := raw.(string)
		rackID, err := strconv.ParseInt(value, 10, 64)
		if err != nil || rackID <= 0 {
			WriteErr(w, r, 422, "VALIDATION_ERROR", "invalid rack ID")
			return
		}
		body["rack_id"] = rackID
	}
	fields := map[string]any{}
	for k, v := range body {
		fields[k] = v
	}
	err := h.Repo.Update(r.Context(), id, fields, ver)
	if err != nil {
		WriteErr(w, r, 412, "VERSION_CONFLICT", "conflict")
		return
	}
	w.WriteHeader(200)
	json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": strconv.FormatInt(id, 10)}, "meta": map[string]any{"server_time": timeNow()}})
}

func (h *EquipmentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if r.Header.Get("If-Match") == "" {
		WriteErr(w, r, 428, "PRECONDITION_REQUIRED", "if-match required")
		return
	}
	ver, ok := matchVersion(r.Header.Get("If-Match"), "equipment-"+strconv.FormatInt(id, 10)+"-v")
	if !ok {
		WriteErr(w, r, 412, "VERSION_CONFLICT", "conflict")
		return
	}
	err := h.Repo.Delete(r.Context(), id, ver)
	if err != nil {
		WriteErr(w, r, 412, "VERSION_CONFLICT", "conflict")
		return
	}
	w.WriteHeader(204)
}

func (h *EquipmentHandler) View(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	m, _, err := h.Repo.Get(r.Context(), id)
	if err != nil {
		WriteErr(w, r, 404, "NOT_FOUND", "not found")
		return
	}
	targets, err := h.Targets.ListByEquipment(r.Context(), id)
	if err != nil {
		WriteErr(w, r, 500, "INTERNAL_ERROR", "internal")
		return
	}
	page := atoi(r.URL.Query().Get("page"), 1)
	size := min(atoi(r.URL.Query().Get("page_size"), 20), 100)
	total := len(targets)
	counts := map[string]int{"total": total, "available": 0, "unavailable": 0, "not_checked": 0, "disabled": 0, "stale": 0}
	for _, target := range targets {
		counts[strings.ToLower(target["state"].(string))]++
	}
	start := total
	if page-1 <= total/size {
		start = min((page-1)*size, total)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"data": map[string]any{
			"equipment":     m,
			"rack":          map[string]any{"id": m["rack_id"], "name": m["rack_name"]},
			"target_counts": counts,
			"targets":       targets[start:min(start+size, total)],
		},
		"meta": map[string]any{"server_time": timeNow(), "page": page, "page_size": size, "total": total},
	})
}

type TargetHandler struct {
	Pool *pgxpool.Pool
	Repo *repository.TargetRepo
}

func (h *TargetHandler) Create(w http.ResponseWriter, r *http.Request) {
	equipID, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var body struct {
		TcpPort           int     `json:"tcp_port"`
		Label             *string `json:"label"`
		MonitoringEnabled *bool   `json:"monitoring_enabled"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	mon := true
	if body.MonitoringEnabled != nil {
		mon = *body.MonitoringEnabled
	}
	id, err := h.Repo.Create(r.Context(), equipID, body.TcpPort, body.Label, mon)
	if err != nil {
		WriteErr(w, r, 500, "INTERNAL_ERROR", "internal")
		return
	}
	w.Header().Set("ETag", "\"target-"+strconv.FormatInt(id, 10)+"-v1\"")
	w.WriteHeader(201)
	json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": strconv.FormatInt(id, 10)}, "meta": map[string]any{"server_time": timeNow()}})
}

func (h *TargetHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.Repo.ListAll(r.Context())
	if err != nil {
		WriteErr(w, r, 500, "INTERNAL_ERROR", "internal")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"data": items, "meta": map[string]any{"server_time": timeNow(), "page": 1, "page_size": len(items), "total": len(items)}})
}

func (h *TargetHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	m, ver, err := h.Repo.Get(r.Context(), id)
	if err != nil {
		WriteErr(w, r, 404, "NOT_FOUND", "not found")
		return
	}
	w.Header().Set("ETag", "\"target-"+strconv.FormatInt(id, 10)+"-v"+strconv.FormatInt(ver, 10)+"\"")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"data": m, "meta": map[string]any{"server_time": timeNow()}})
}

func (h *TargetHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if r.Header.Get("If-Match") == "" {
		WriteErr(w, r, 428, "PRECONDITION_REQUIRED", "if-match required")
		return
	}
	ver, ok := matchVersion(r.Header.Get("If-Match"), "target-"+strconv.FormatInt(id, 10)+"-v")
	if !ok {
		WriteErr(w, r, 412, "VERSION_CONFLICT", "conflict")
		return
	}
	var body struct {
		TcpPort           *int    `json:"tcp_port"`
		Label             *string `json:"label"`
		MonitoringEnabled *bool   `json:"monitoring_enabled"`
	}
	var patch map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		WriteErr(w, r, 400, "INVALID_JSON", "invalid")
		return
	}
	raw, _ := json.Marshal(patch)
	if err := json.Unmarshal(raw, &body); err != nil {
		WriteErr(w, r, 400, "INVALID_JSON", "invalid")
		return
	}
	_, setLabel := patch["label"]
	err := h.Repo.Update(r.Context(), id, body.TcpPort, body.Label, body.MonitoringEnabled, setLabel, ver)
	if err != nil {
		WriteErr(w, r, 412, "VERSION_CONFLICT", "conflict")
		return
	}
	w.WriteHeader(200)
	json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": strconv.FormatInt(id, 10)}, "meta": map[string]any{"server_time": timeNow()}})
}

func (h *TargetHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if r.Header.Get("If-Match") == "" {
		WriteErr(w, r, 428, "PRECONDITION_REQUIRED", "if-match required")
		return
	}
	ver, ok := matchVersion(r.Header.Get("If-Match"), "target-"+strconv.FormatInt(id, 10)+"-v")
	if !ok {
		WriteErr(w, r, 412, "VERSION_CONFLICT", "conflict")
		return
	}
	err := h.Repo.Delete(r.Context(), id, ver)
	if err != nil {
		WriteErr(w, r, 412, "VERSION_CONFLICT", "conflict")
		return
	}
	w.WriteHeader(204)
}

func (h *TargetHandler) History(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if _, _, err := h.Repo.Get(r.Context(), id); err != nil {
		WriteErr(w, r, 404, "NOT_FOUND", "not found")
		return
	}
	q := r.URL.Query()
	var from, to *time.Time
	for key, bound := range map[string]**time.Time{"from": &from, "to": &to} {
		if value := q.Get(key); value != "" {
			parsed, err := time.Parse(time.RFC3339, value)
			if err != nil {
				WriteErr(w, r, 422, "VALIDATION_ERROR", "invalid time filter")
				return
			}
			*bound = &parsed
		}
	}
	if from != nil && to != nil && !from.Before(*to) {
		WriteErr(w, r, 422, "VALIDATION_ERROR", "invalid time range")
		return
	}
	page := atoi(q.Get("page"), 1)
	size := min(atoi(q.Get("page_size"), 20), 100)
	items, total, err := h.Repo.ListHistory(r.Context(), id, from, to, q.Get("status"), page, size)
	if err != nil {
		WriteErr(w, r, 500, "INTERNAL_ERROR", "internal")
		return
	}
	var retention int
	if err := h.Pool.QueryRow(r.Context(), "SELECT retention_days FROM settings WHERE id=1").Scan(&retention); err != nil {
		WriteErr(w, r, 500, "INTERNAL_ERROR", "internal")
		return
	}
	now := time.Now().UTC()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"target_id": strconv.FormatInt(id, 10), "items": items}, "meta": map[string]any{"server_time": now.Format(time.RFC3339), "page": page, "page_size": size, "total": total, "retention_cutoff": now.AddDate(0, 0, -retention).Format(time.RFC3339)}})
}
