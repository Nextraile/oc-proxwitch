# Task 03 — Backend pool

**Depends on:** Task 2

## Deliverables
- `internal/pool/registry.go` — `Registry` struct with `Burn(ip, reason)`, `IsBurned(ip)`, `Purge(ip)`, `PurgeByReason(reason)`, `PurgeAll()`, `List(filter)` — all with TTL logic
- `internal/pool/selector.go` — `Selector` with `IsEligible(candidate, activeIP) bool` (R2)
- `internal/pool/repo.go` — SQLite queries for `burned_ips`
- `internal/pool/registry_test.go`, `selector_test.go`
- Auto-purge ticker in `registry.go` (runs every 60s)

## Acceptance Criteria
- `go test ./internal/pool/...` passes
- R8: burned IP not selected
- R9: expired entries not returned by `List`
- R10: manual purge deletes before TTL
- Auto-purge deletes expired entries
- `IsEligible` returns false for burned candidate and for same-as-active candidate (R2)
