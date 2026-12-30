# Task 06 — Backend observability

**Depends on:** Task 3, Task 5

## Deliverables
- `internal/observability/events.go` — `EventBus` interface + in-process implementation (`Publish`, `Subscribe`, `Unsubscribe`)
- `internal/observability/metrics/` — Prometheus collectors per [`architecture/sse.md`](../architecture/sse.md) (rotation, candidate, burn, retry, purge counters)
- `internal/observability/status.go` — `StatusBuilder` returning current status struct

## Acceptance Criteria
- `go test ./internal/observability/...` passes
- `EventBus` delivers to all subscribers; slow subscriber does not block publish
- Prometheus metric names match [`architecture/sse.md`](../architecture/sse.md) exactly
- `/status` builder returns `active-ip: null` when no IP yet (R18)
