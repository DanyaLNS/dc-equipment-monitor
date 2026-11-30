# Backend dc-equipment-monitor

## Requisitos
- Go 1.25+
- PostgreSQL 16

## Variables de entorno
- DATABASE_URL (default postgres://postgres:password@localhost:5432/bd_dc_monitor?sslmode=disable)
- HTTP_ADDR (default :8081)

## Migraciones
Se ejecutan automáticamente al iniciar. Archivos en migrations/.

## Crear usuario
```sh
go run ./cmd/server create-user admin password ADMIN
```

## Ejecutar
```sh
go run ./cmd/server
```

## Tests
```sh
go test ./...
```

## Health
- GET /health/live
- GET /health/ready
- GET /metrics

## Simulación de datos demo

POST /api/v1/simulation/start (requiere sesión ADMIN + X-CSRF-Token + Origin)

Respuesta: {"data":{"rack":"DEMO-Rack","equipment_created":4,"ports_created":6,"history_rows":18},"meta":{"server_time":"..."}}

Los datos DEMO usan prefijo "DEMO-" en inventory_number y rack "DEMO-Rack". Para limpiar: DELETE FROM probe_result WHERE target_id IN (SELECT t.id FROM tcp_target t JOIN equipment e ON e.id=t.equipment_id WHERE e.inventory_number LIKE 'DEMO-%'); DELETE FROM current_observation WHERE target_id IN (...); DELETE FROM tcp_target WHERE equipment_id IN (SELECT id FROM equipment WHERE inventory_number LIKE 'DEMO-%'); DELETE FROM equipment WHERE inventory_number LIKE 'DEMO-%'; DELETE FROM rack WHERE name='DEMO-Rack';
Usar pg_dump/pg_restore sobre la base de datos. Tras restaurar, las sesiones y current_observation se invalidan manualmente (DELETE FROM session; DELETE FROM current_observation).
