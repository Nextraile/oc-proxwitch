# Retry and Probe

**R19. Retry loop is bounded.**
`GATEWAY_MAX_RETRIES` (default `7`, configurable) bounds the retry loop for a user request. It counts **failed candidate attempts**, not body sends.
- A candidate attempt = one lease. Within one attempt, at most one body send for 429/connection_failed failures; on timeout failures, R16 backoff retries run within the same attempt before burning.
- A failed candidate attempt (a failed probe or body send after any applicable R16 retries) fails the attempt. The IP is burned before the next candidate is requested; no IP is used twice across attempts.
- Boundedness: `GATEWAY_MAX_RETRIES` bounds candidate attempts; inside one attempt timeout handling is bounded by `TIMEOUT_RETRY_MAX`, so the timeout body-send bound is candidates × (1 + `TIMEOUT_RETRY_MAX`) on buffered bodies.
- The bound is **attempt-count based**, not wall-clock. Each iteration's rotation wait is bounded by `ROTATION_WAIT_MAX_MS` (R17).
- R5 still applies: 5xx and 4xx other than 429 are not burned and are not retried.
- When retries are exhausted, the client receives `503` with `retry-after`. The rotation triggered by the last burn continues in the background; the next client request waits for a fresh IP.
- A successful retry ends the loop.

**R20. Probe-first for large request bodies.**
When the request body is at or above `GATEWAY_PROBE_THRESHOLD_BYTES` (default `100KB` = 102400 bytes), a minimal probe validates the candidate IP before the full body is sent.
- The probe **must** use the same endpoint family and the same model ID as the original request, because Zen maps protocols differently: `/v1/messages` (Anthropic), `/v1/responses` (OpenAI), `/v1/chat/completions` (OpenAI-compatible).
- The probe body is the minimal valid body for that family, with `max_tokens=1` and `stream=false`.
- If the endpoint family is unknown, the probe is skipped and the request uses the normal R19 retry path.
- The probe is part of the candidate attempt, not a separate attempt. At most one probe is sent per candidate attempt, except R16 timeout retries: a timed-out probe is retried on the same IP via R16 backoff before burning. A failed probe after its timeout retries fails the attempt and counts toward the R19 bound.
- A failing probe after its R16 retries burns or rotates to the next candidate as shown below. If the probe passes and the body later fails with an IP-blamed reason, the IP is burned and the loop continues (R19).

| Probe result | Blamed on IP? | Reason | Handling |
| :--- | :--- | :--- | :--- |
| 200 | — | — | IP valid; send body under R19 send/retry rules |
| 429 | Yes | `quota_exceeded` | Burn, rotate, probe next candidate |
| Connection failure | Yes | `connection_failed` | Burn, rotate, probe next candidate |
| Timeout | Not directly | `timeout` | Retry probe on same IP via R16 backoff; burn and rotate only if all retries fail |
| 5xx | No | — | Upstream outage; return `503` |
| Other failures | Per R5 | Per R6 | Per R5 handling |

- When the body exceeds `GATEWAY_MAX_RETRY_BODY_BYTES` (R21) and the probe passes but the body fails with an IP-blamed reason, the IP is burned and rotation is triggered, but the client receives `503` with no body retry.

**R21. Body buffering limit.**
Request bodies are buffered for retry only up to `GATEWAY_MAX_RETRY_BODY_BYTES` (default `10MB`). Larger bodies are forwarded without buffering and retain no body retry capability.
- Body below `GATEWAY_PROBE_THRESHOLD_BYTES`: no probe; buffered retry via R19.
- Body at or above `GATEWAY_PROBE_THRESHOLD_BYTES` and at or below `GATEWAY_MAX_RETRY_BODY_BYTES`: probe-first (R20) plus buffered retry.
- Body above `GATEWAY_MAX_RETRY_BODY_BYTES`: probe-first still applies. If the probe passes and the body fails, there is no retry: the IP is burned, rotation is triggered, and the client receives `503` with `retry-after`. Because the oversized body cannot be replayed, a body timeout burns immediately without same-IP R16 retries; a probe timeout for the same request is still retried under R20.

**R22. Failure cooldown.**
After a rotation fails (max attempts exhausted), no new rotation may be triggered for `ROTATE_ON_FAILURE_COOLDOWN` seconds. Requests during this window are served with the current lease if available, or return `503` if not.
