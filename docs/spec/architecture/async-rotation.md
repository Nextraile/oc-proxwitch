# Async Rotation Model

Rotation is a job because it involves WARP CLI (can hang) and the candidate search loop with intervals.

```mermaid
stateDiagram-v2
    [*] --> pending
    pending --> searching: worker starts
    searching --> searching: invalid candidate, continue R13
    searching --> succeeded: valid candidate
    searching --> failed: max attempts R13
    succeeded --> [*]
    failed --> [*]
```

**Concurrency (R4):** the engine holds a mutex. If a rotation is active when `POST /api/v1/rotations` arrives, respond `409 Conflict` with `meta.current-rotation-id`.

**Bounded wait (R17):** the request that triggered a rotation waits up to `ROTATION_WAIT_MAX_MS` for completion before retrying with the new IP. If exceeded, return `503` with `retry-after`; the rotation continues in the background.

**Engine public surface for the data plane:**

- `WaitForLease(ctx, timeout) (egress.Lease, error)` returns the active lease, waits up to `timeout` while a rotation is in progress, and returns an error when no lease is available (startup or failed rotation).
- `BurnAndRotateAsync(ctx, ip, reason) error` burns the IP synchronously before returning so it cannot be selected as a candidate, then starts rotation asynchronously without waiting. An already-active rotation is accepted.
