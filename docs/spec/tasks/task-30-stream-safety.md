# Task 30 — Stream safety

**Depends on:** nothing
**References:** R3, R4, R17, R19

## Deliverables

- Add stream coordination to `backend/internal/rotation/engine.go`: `EngineOptions.RotationWaitMax`, `activeStreams atomic.Int32`, stream-idle notification, `ErrStreamWaitTimeout`, `StreamStarted()`, `StreamFinished()`, and `ActiveStreams()`.
- Add `TriggerWithOptions` that waits for `activeStreams == 0` up to the timeout before job insert, rotation event, or burn; timeout returns `ErrStreamWaitTimeout` with no job insert, no event, and no burn. Preserve R4 serial/in-progress behavior.
- Pass `RotationWaitMax: cfg.RotationWaitMax` from `backend/cmd/rotator/main.go` into `rotation.NewEngine`.
- Extend `gateway.Engine` in `backend/internal/gateway/gateway.go` with `StreamStarted()` and `StreamFinished()`.
- In `backend/internal/gateway/stream.go`, call `StreamStarted()` after the successful first `Peek(1)` and defer an idempotent `StreamFinished()`. On a mid-stream read error, release the stream before `burnAndRotate` and keep burn + abort behavior.
- Map `rotation.ErrStreamWaitTimeout` in `backend/internal/api/handler/rotation.go` to existing 409 `rotation_conflict` JSON:API error detail; no OpenAPI change.
- Update fakes in `backend/internal/gateway/helpers_test.go`, `gateway_test.go`, and the `-tags live` `live_test.go`.

## Acceptance Criteria

- `cd backend && go test ./internal/rotation ./internal/gateway ./internal/api/handler -run 'TestStreamSafety|TestStreamFailureMidway|TestCreateRotationStreamWaitConflict'` exits 0.
- Tests cover `TestStreamSafety_R3` (active SSE delays trigger until stream ends), `TestStreamSafetyTimeout_R3` (timeout aborts with no burn/event), `TestStreamFailureMidway_R3` (burn then rotation and client error), and `TestCreateRotationStreamWaitConflict_R3` (409 `rotation_conflict`).
- Existing R19 stream tests and `make test` pass; no periodic rotation or OpenAPI change is added.
- Manual SSE + `POST /api/v1/rotations` check waits or aborts per timeout; otherwise record the manual check as skipped/unverified, never fabricated.
