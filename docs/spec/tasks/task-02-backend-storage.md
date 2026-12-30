# Task 02 — Backend storage

**Depends on:** Task 1

## Deliverables
- `internal/storage/sqlite/db.go` — open DB, tx helper
- `internal/storage/sqlite/migrate.go` — migration runner (reads `migrations/*.sql`)
- `migrations/0001_burned_ips.sql`
- `migrations/0002_rotations.sql`
- `internal/storage/sqlite/db_test.go` — migration idempotency

## Acceptance Criteria
- `go test ./internal/storage/...` passes
- Migration creates tables with exact columns per [`architecture/database.md`](../architecture/database.md)
- Running migrations twice is a no-op (idempotent)
