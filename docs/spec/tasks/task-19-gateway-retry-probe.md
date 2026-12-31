# Task 19 — Gateway retry and probe

**Depends on:** Task 18

## Deliverables
- `internal/gateway/retry.go` — bounded candidate retry loop using `rotation.WaitForLease`, burn-and-rotate through `rotation.BurnAndRotateAsync`, and `503` with `retry-after` when no lease is available or the bound is exhausted (R19)
- Probe-first path for large known-family bodies before the full body (R20)
- `internal/gateway/body.go` — request body buffering up to the configured limit; larger bodies stream without buffering (R21)

## Acceptance Criteria
- `GATEWAY_MAX_RETRIES` bounds failed candidate attempts; one candidate attempt is one lease with at most one probe and one body send, and a failed probe or body fails the attempt and counts toward the bound (R19, R20)
- A failed candidate burns its IP before the next candidate is acquired
- The probe uses the same endpoint family and model ID as the original request, is skipped for unknown families, and at most one probe is sent per candidate (R20)
- Bodies below `GATEWAY_PROBE_THRESHOLD_BYTES` skip the probe; bodies from the threshold through `GATEWAY_MAX_RETRY_BODY_BYTES` are buffered for retry; bodies above the body limit are sent once without buffered retry (R20, R21)
- `go test ./internal/gateway/...` passes
- No forbidden imports (depguard)
