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

**Startup trigger (R11, R18):** after engine construction and before HTTP serving, `main` fires one asynchronous reactive rotation using the existing `reactive` trigger type. The HTTP listener starts immediately and does not wait for the rotation; requests wait via `WaitForLease` (R17) while the startup rotation is in progress. The trigger is one-shot; no periodic rotation or background timer is started.

**Stream safety and failure cooldown (R3, R22, T30/T35):** triggered rotations
and burns wait for active SSE streams up to `ROTATION_WAIT_MAX_MS`
(`ErrStreamWaitTimeout` with no job, event, or burn). A failed rotation records
the failure time and blocks new rotations for `ROTATE_ON_FAILURE_COOLDOWN`
(`ErrFailureCooldown`); gateway requests during cooldown use the current lease
when available or return 503 with no burn. Experimental machine-id recycle
(T38) runs after a successful rotation's `finish` and requests recycle only
while streams, in-flight requests, and rotations are idle; see
[deployment](./deployment.md#operational-endpoints-and-behavior).

**Engine public surface for the data plane:**

- `WaitForLease(ctx, timeout) (egress.Lease, error)` returns the active lease, waits up to `timeout` while a rotation is in progress, and returns an error when no lease is available (startup or failed rotation).
- `BurnAndRotateAsync(ctx, ip, reason) error` burns the IP synchronously before returning so it cannot be selected as a candidate, then starts rotation asynchronously without waiting. An already-active rotation is accepted.
- `StreamStarted()` / `StreamFinished()` / `ActiveStreams()` track SSE streams for stream-safe rotation; `CurrentRotationID()` and `LeaseStatus()` expose active rotation and cached lease/trace state for status and health.
