# Task 07 — Backend API

**Depends on:** Task 5, Task 6

## Deliverables
- `internal/api/server.go` — HTTP server, router, graceful shutdown
- `internal/api/jsonapi/` — envelope helpers (`Document`, `ListDocument`, `ErrorDocument`, `PaginationLinks`)
- `internal/api/middleware/` — OpenAPI validator (generated from [`api/openapi.yaml`](../../../api/openapi.yaml)), CORS, recovery, logging
- `internal/api/handler/status.go` — GET `/api/v1/status`
- `internal/api/handler/burned.go` — GET/DELETE `/api/v1/burned-ips`, GET/DELETE `/api/v1/burned-ips/{id}`
- `internal/api/handler/rotation.go` — GET/POST `/api/v1/rotations`, GET `/api/v1/rotations/{id}`
- `internal/api/handler/metrics.go` — GET `/metrics`, GET `/health`
- `internal/api/handler/*_test.go` — contract tests against [`openapi.yaml`](../../../api/openapi.yaml)

## Acceptance Criteria
- `go test ./internal/api/...` passes
- All endpoints return `application/vnd.api+json` for resource endpoints
- Error responses match `ErrorDocument` schema
- `409 Conflict` returned when rotation active, with `meta.current-rotation-id`
- Contract tests validate request and response against [`api/openapi.yaml`](../../../api/openapi.yaml)
- CORS headers applied to all endpoints including `/api/v1/events`
- `GET /api/v1/status` returns `active-ip: null` before first IP (R18)
