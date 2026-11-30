# IMPLEMENTATION_STATUS

## Implementado
- Migraciones completas (users, rack, equipment, tcp_target, probe_result, current_observation, settings, runtime, session, limiter, audit)
- Auth: Argon2id, sesiones cookie, roles, CSRF/Origin middleware, rate limit login, CLI create-user
- REST: racks, equipment, targets (CRUD básico), view, history, summary, settings, client-events, health, metrics
- TCP-monitor: scheduler, leader lock, epoch, dial, generaciones, guardado resultados
- Ops: cleanup history/audit, cache summary (TTL 2s), /metrics

## Pendiente / simplificado
- Validación completa de campos/rangos
- Audit logging integrado en handlers
- Invalidación cache tras writes
- Settings validation completa
- Monitoring: CIDR allowlist, cancelación real, settings changes
- Docker Compose + demo TCP service
- Tests automatizados
- Backup/restore verificado

## Implementado (adicional)
- BACK-1: endpoint POST /api/v1/simulation/start (ADMIN, CSRF, transacción, datos DEMO idempotentes)

## Verificación
- gofmt: OK
- go vet: OK
- go build: OK
- PostgreSQL real: endpoint probado (200, datos creados, doble llamada sin duplicados)
- gofmt: OK
- go vet: OK
- go build: OK
- go test: sin tests
- PostgreSQL 16 y proxy Vite: login, permisos, altas y cambios con ETag, estado de puertos, historial y configuración verificados
- MCP postgres: no disponible como herramienta; BD verificada vía Go/pgx
