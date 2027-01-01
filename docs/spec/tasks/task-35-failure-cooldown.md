# Task 35 — Failure cooldown (R22)

**Depends on:** nothing
**References:** R22

## Deliverables

- Add `DefaultFailureCooldown = 300s`, `EngineOptions.FailureCooldown`, `ErrFailureCooldown`, and mutex-guarded `lastFailureTime` to `backend/internal/rotation/engine.go`.
- Record `lastFailureTime` on every failed rotation (`ErrNoValidCandidate`/`ErrEgressSourceFailed`, max-attempt and egress failures). Check cooldown in `TriggerWithOptions` before stream wait, insert, event, or burn, and in `BurnAndRotateAsync` before `Burner.Burn` so cooldown causes no burn and leaves the current lease; a successful rotation clears the failure time.
- Add positive-seconds `ROTATE_ON_FAILURE_COOLDOWN` config default `300` in `backend/internal/config/config.go` and wire it in `backend/cmd/rotator/main.go`.
- Map `rotation.ErrFailureCooldown` in `backend/internal/api/handler/rotation.go` to existing 409 `rotation_conflict` JSON:API error (contract-valid; meta optional), with no OpenAPI change.
- R22 behavior is defined in [`retry-and-probe.md`](../business-rules/retry-and-probe.md): requests during cooldown use the current lease if available, otherwise `503`.

## Acceptance Criteria

- Tests `TestFailureCooldownBlocks_R22` and `TestFailureCooldownExpires_R22` use a fake clock; handler test `TestCreateRotationFailureCooldown_R22` returns 409 `rotation_conflict`.
- Targeted rotation/handler tests and `make test` pass; existing lease serving or 503 when no lease is preserved.
- Manual fail-then-trigger within cooldown is rejected and accepted after cooldown; otherwise record skipped/unverified, never fabricated.
