# Task 01 — Backend config + domain

**Depends on:** Task 0

## Deliverables
- `internal/config/config.go` — env parsing into typed struct, fail-fast on missing required vars
- `internal/config/config_test.go` — covers defaults, overrides, missing required
- `internal/domain/domain.go` — types: `IP`, `BurnReason`, `RotationStatus`, `Trigger`, `Rotation`, `BurnedIP`, error types
- `internal/domain/errors.go` — domain error sentinels (`ErrNoValidCandidate`, `ErrRotationInProgress`, `ErrBurned`, etc.)
- [`.env.example`](../../../.env.example) — all env vars with defaults and comments

## Acceptance Criteria
- `go test ./internal/config/... ./internal/domain/...` passes
- `config.Load()` returns error on missing required env (e.g., invalid `TTL_*` negative)
- `BurnReason` enum has exactly: `quota_exceeded`, `connection_failed`, `tls_failed`, `timeout`, `manual`
- `BurnReason.TTL()` returns default TTL per reason
