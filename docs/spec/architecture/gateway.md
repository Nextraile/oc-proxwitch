# Gateway Data Plane

The gateway module forwards `/v1/*` client traffic through the active egress lease. It is separate from the management API (`/api/v1/*`) and shares state only through the rotation engine.

## Modules

| File | Responsibility |
| :--- | :--- |
| `gateway/gateway.go` | Handler registration, request lifecycle, in-flight request tracking, metrics recording |
| `gateway/forward.go` | Lease-dialed forwarding, cached client per lease/profile, response classification |
| `gateway/retry.go` | Bounded retry loop (R19), probe-first flow (R20), fail-closed egress guard (T31) |
| `gateway/stream.go` | SSE passthrough, stream tracking (R3), and mid-stream failure handling |
| `gateway/upstream.go` | Path mapping, header synthesis, TLS profile selection from [`upstream-contract.md`](./upstream-contract.md) |
| `gateway/body.go` | Request body buffering limit (R21) and request inspection |
| `gateway/models.go` | Model discovery worker and `/v1/models` cache serving (T36) |
| `gateway/usage.go` | Token usage parsing and SQL store (T37) |

Boundary: `gateway` may import `rotation`, `domain`, and `observability`. It must not import `api`, `pool`, `storage`, `egress`, or `config`. Burning is delegated to `rotation.BurnAndRotateAsync`.

## Request Flow

1. Read the request body under the R21 buffering limit and inspect the requested model.
2. Build an upstream plan: map the exposed path per [`upstream-contract.md`](./upstream-contract.md), synthesize headers, and select the TLS profile for the detected client version.
3. Run the retry loop in `retry.go`:
   - Obtain a lease through `rotation.WaitForLease` (bounded by `ROTATION_WAIT_MAX_MS`) and validate it for `EGRESS_MODE`: `proxy` with no dialer returns 502 `no outbound proxy configured; refusing direct egress` with no burn (T31).
   - For large known-family bodies, send one probe on the candidate lease before the body. A timed-out probe is retried on the same IP through R16 backoff before any burn (R20).
   - Send the full body through the lease's `DialContext`. For 429, connection-failure, and other non-timeout failures there is at most one body send per candidate; timeout failures retry on the same IP via R16 backoff within the same attempt, bounded by `TIMEOUT_RETRY_MAX` (R16, R19). Buffered bodies are replayed from memory on each retry.
   - An oversized streamed body (`body.overflow`, above `GATEWAY_MAX_RETRY_BODY_BYTES`) cannot be replayed: a body timeout burns immediately without same-IP R16 retries; its probe timeout is still retryable (R20, R21).
   - Burn IP-blamed failures through `rotation.BurnAndRotateAsync` and continue until the request succeeds, a non-IP failure is passed through, or the R19 bound is reached. A candidate attempt is consumed only after its timeout retries are exhausted.
   - Return `503` with `retry-after` when no lease is available or the bound is exhausted.
4. Write the response:
   - Successful non-streaming responses are passed through after the body is read.
   - Error responses other than `429` pass through with the safe upstream headers defined in the contract.
   - SSE responses stream as they arrive; the first chunk calls `StreamStarted()` and the deferred release calls `StreamFinished()` so rotations wait while a stream is active (T30). A read failure mid-stream cannot be replayed; it releases the stream, burns the lease IP, triggers rotation, and aborts the client connection so the client reconnects. Before the first SSE chunk, a timeout on a buffered request body follows the R16/R19 retry rules.

## TLS Ownership

Upstream TLS profiles live in `gateway`, not `egress`, because they describe the OpenCode upstream endpoint rather than the egress route. See [D18](../decisions/D18-gateway-tls-lives-in-gateway.md).

The forwarder caches one upstream client per active lease and profile and drops the cached client when either changes. The client dials through the lease's `DialContext`; connections use the profile's HTTP/2 or HTTP/1.1 mode.

Model discovery (`models.go`) serves cached `/v1/models` and `/v1/models/{id}` when enabled and populated; the protocol and fallback rules are in [`upstream-contract.md`](./upstream-contract.md#model-list). Token usage (`usage.go`) is parsed best-effort from non-stream and stream responses and persisted to `token_usage` for `/usage` and metrics.
