# Task 20 — Gateway streaming

**Depends on:** Task 19

## Deliverables
- `internal/gateway/stream.go` — SSE passthrough and stream response headers per [`architecture/upstream-contract.md`](../architecture/upstream-contract.md)
- 429 before the first chunk retried through the R19 candidate loop; mid-stream failure burns the lease IP, triggers rotation, and aborts the client connection
- Optional: emit `gateway.request.failed` SSE event on 503 to the client if trivial

## Acceptance Criteria
- SSE responses stream incrementally to the client
- A 429 received before any response bytes are written is safe to retry under R19
- A read failure after streaming starts burns the IP, triggers rotation, and closes the client connection so the client can reconnect
- A 429 inside an already-started 200 SSE stream is propagated (out of scope for MVP)
- `go test ./internal/gateway/...` passes
- No forbidden imports (depguard)
