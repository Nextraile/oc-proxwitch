# Task 23 — Startup rotation

**Depends on:** nothing
**References:** R11, R17, R18, D1, D9

## Deliverables

- `backend/cmd/rotator/main.go`: after engine creation and before HTTP server listen, trigger one startup rotation asynchronously with `engine.Trigger(ctx, domain.TriggerReactive)` (or an internal helper). Trigger failure logs a warning and does not stop startup; the server listens immediately (R18).
- `backend/internal/rotation/engine_test.go`: add `TestStartupRotation_R18` and `TestStartupWaitForLeaseBeforeReady_R17` using fake egress; assert no manual `POST /api/v1/rotations` is required, a lease eventually becomes available, and the timeout path returns `DeadlineExceeded`/`503` behavior per R17.
- Uses one asynchronous startup reactive trigger; the R11 wording update permits this single startup trigger when implemented (see the R11 spec commit); no periodic rotation or background timer.

## Acceptance Criteria

- Server starts without a manual rotation request and triggers startup rotation automatically (D1, R18).
- Requests arriving before the first lease wait up to `ROTATION_WAIT_MAX_MS` and then succeed or return `503` with `retry-after` (R17).
- No periodic rotation or manual `POST /api/v1/rotations` dependency is introduced (R11).
- `make test` passes, including `TestStartupRotation_R18` and `TestStartupWaitForLeaseBeforeReady_R17`.
- Smoke: start server, send `POST /v1/chat/completions` without manual trigger, and observe success through fake upstream.
