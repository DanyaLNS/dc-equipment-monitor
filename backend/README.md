# Backend dc-equipment-monitor

## Requisitos
- Go 1.25+
- PostgreSQL 16

## Variables de entorno
- DATABASE_URL (requerida; sin default por seguridad)
- HTTP_ADDR (default :8081)
- COOKIE_SECURE (default true; pon false solo en desarrollo HTTP local)

## Migraciones
Se ejecutan automáticamente al iniciar. Archivos en migrations/.

## Crear usuario
La contraseña NO se pasa por argumentos (quedaría en el historial de shell). Se pide por stdin o variable:
```sh
go run ./cmd/server create-user admin ADMIN
# te pedirá la contraseña por stdin
# o:
CREATE_USER_PASSWORD='tu_password' go run ./cmd/server create-user admin ADMIN
```

## Ejecutar
```sh
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/dceq?sslmode=disable'
go run ./cmd/server
```

## Notas de seguridad
- Cookie de sesión con `Secure` por defecto (true); `HttpOnly` y `SameSite=Lax`.
- CSRF: token aleatorio por sesión, guardado en `session.csrf_token` y validado en escrituras.
- `/api/v1/targets` requiere autenticación.
- Límite de tamaño de body (1 MB) y rate limiting atómico con clave hasheada.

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
