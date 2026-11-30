CREATE OR REPLACE VIEW target_status AS
SELECT t.*,
       e.monitoring_enabled AND t.monitoring_enabled AS effective_monitoring_enabled,
       c.checked_at + make_interval(secs => s.stale_after_seconds) AS stale_at,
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
       ) END AS last_result
FROM tcp_target t
JOIN equipment e ON e.id = t.equipment_id
JOIN settings s ON s.id = 1
LEFT JOIN current_observation c ON c.target_id = t.id AND c.monitor_revision = t.monitor_revision;
