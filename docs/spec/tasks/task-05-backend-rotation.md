# Task 05 — Backend rotation

**Depends on:** Task 3, Task 4

## Deliverables
- `internal/rotation/engine.go` — `Engine` with mutex (R4), `Trigger(ctx, trigger) (Rotation, error)`, `WaitForCompletion(ctx, id, timeout) (Rotation, error)` (R17)
- `internal/rotation/search.go` — candidate search loop (R13) with `ROTATION_MIN_INTERVAL_MS` (R12) and `ROTATION_MAX_ATTEMPTS`
- `internal/rotation/retry.go` — timeout backoff (R16)
- `internal/rotation/classifier.go` — classify HTTP status/failure → burn decision (R5)
- `internal/rotation/repo.go` — SQLite queries for `rotations`
- `internal/rotation/engine_test.go`, `search_test.go`, `retry_test.go`, `classifier_test.go`

## Acceptance Criteria
- `go test ./internal/rotation/...` passes
- R4: concurrent `Trigger` returns `ErrRotationInProgress`
- R13: loop continues on burned/unchanged candidates until valid or max attempts
- R12: interval between `Obtain` calls ≥ `ROTATION_MIN_INTERVAL_MS`
- R16: timeout triggers backoff; burn only after all retries fail
- R17: `WaitForCompletion` returns after `ROTATION_WAIT_MAX_MS` even if rotation still running
- R5: 5xx and non-429 4xx do not burn IP
