# Task 17 — Egress lease refactor

**Depends on:** Task 4, Task 5

## Deliverables
- `internal/egress/egress.go` — `Provider` returns a `Lease` (`IP`, `DialContext`, `Close`) from `Acquire(ctx)`; replace `Obtain`
- `internal/egress/warp/` and `internal/egress/manual/` — adapters return leases; routing checks confirm the lease exits through the reported IP and are not OpenCode health probes
- `internal/rotation/engine.go` — engine holds the active lease; add `WaitForLease(ctx, timeout)` and `BurnAndRotateAsync(ctx, ip, reason)`
- `internal/egress/*_test.go` and `internal/rotation/engine_test.go` — cover `Acquire`/`Lease`, `WaitForLease` under rotation/startup, and `BurnAndRotateAsync`
- `docs/spec/architecture/` — update egress module description and async rotation public surface; add [D17](../decisions/D17-lease-abstraction.md)

## Acceptance Criteria
- `egress.Provider` exposes `Acquire(ctx) (Lease, error)` and adapters return lease dialers
- `WaitForLease` returns the active lease, waits up to `ROTATION_WAIT_MAX_MS` while a rotation runs, and returns an error when no lease is available (R17, R18)
- `BurnAndRotateAsync` burns the IP synchronously before starting rotation asynchronously
- Existing rotation and management API behavior is unchanged (R1–R13, R15–R18)
- `go test ./internal/egress/... ./internal/rotation/...` passes
- No forbidden imports (depguard)
