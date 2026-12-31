# Task 22 — Gateway tests

**Depends on:** Task 21

## Deliverables
- `internal/gateway/forward_test.go` — fake upstream responses 200, 429, 5xx, non-429 4xx; classification checks
- `internal/gateway/retry_test.go` — fake upstream with scripted responses per IP; bounded R19 loop and burns between iterations
- `internal/gateway/probe_test.go` — probe 429 burns and next candidate is probed; probe 200 sends body once; probe 5xx returns 503 without burn
- `internal/gateway/stream_test.go` — SSE passthrough, 429 before first chunk retried, mid-stream failure burns IP and closes connection
- `internal/gateway/body_test.go` — buffering boundaries: below threshold, probe-first with buffered retry, above body limit with no buffered retry (R20, R21)
- `internal/gateway/integration_test.go` — end-to-end fake upstream + fake egress provider: first IP returns 429, rotation activates second IP, second returns 200, first IP recorded in burn list

## Acceptance Criteria
- Test names reference rules where applicable, e.g. `TestRetryLoopBounded_R19`, `TestProbeFirstForLargeBody_R20`, `TestBodyBufferingLimit_R21`
- Tests are deterministic and use fake upstreams, fake egress/lease dialers, and a fake or in-memory rotation store; no external network
- Integration test verifies 429 → rotation → 200 and the first IP is burned with reason `quota_exceeded`
- Probe tests verify the probe is `max_tokens=1`, `stream=false`, matches family/model, and runs at most once per candidate (R20)
- `go test ./internal/gateway/...` passes
- No forbidden imports (depguard) in tests or production files
