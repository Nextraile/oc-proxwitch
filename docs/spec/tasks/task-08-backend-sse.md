# Task 08 — Backend SSE

**Depends on:** Task 6, Task 7

## Deliverables
- `internal/api/sse/hub.go` — subscriber management, broadcast
- `internal/api/sse/handler.go` — GET `/api/v1/events`
- Heartbeat ticker (30s)
- `internal/api/sse/hub_test.go`

## Acceptance Criteria
- `go test ./internal/api/sse/...` passes
- Events arrive with `event:` name and `data:` JSON payload
- Payloads are plain JSON, not JSON:API envelope
- Heartbeat sent every 30s
- Subscribers removed on disconnect (no goroutine leak)
- CORS headers applied
