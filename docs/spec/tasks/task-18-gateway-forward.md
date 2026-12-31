# Task 18 — Gateway forward

**Depends on:** Task 6, Task 17

## Deliverables
- `internal/gateway/` — new module with `gateway.go`, `forward.go`, and `upstream.go`
- Wildcard `/v1/*` forwarding through the active lease dialer; path rewriting, header synthesis, and TLS profile selection per [`architecture/upstream-contract.md`](../architecture/upstream-contract.md)
- Response classification and passthrough: 2xx success; 429 classified as quota; 5xx and non-429 4xx passed through without burning (R5, R6)
- `internal/config/config.go` and [`.env.example`](../../../.env.example) — gateway upstream and retry/probe/body variables: `OPENCODE_UPSTREAM_URL`, `OPENCODE_ANTHROPIC_URL`, `OPENCODE_MODELS_URL`, `OPENCODE_API_KEY`, `GATEWAY_MAX_RETRIES`, `GATEWAY_PROBE_THRESHOLD_BYTES`, `GATEWAY_PROBE_MAX_TOKENS`, `GATEWAY_PROBE_ENABLED`, `GATEWAY_MAX_RETRY_BODY_BYTES`, `GATEWAY_UPSTREAM_TIMEOUT_MS`
- `internal/observability/metrics/` — `gateway_requests_total{endpoint,method,status}`, `gateway_request_duration_seconds{endpoint}`, `gateway_quota_exceeded_total`, `gateway_retries_total{outcome="success|failed"}`, `gateway_probes_total{outcome="ok|quota_exceeded|connection_failed|timeout|upstream_error"}`, `gateway_rotation_waits_total{outcome="completed|timeout"}`, `gateway_upstream_errors_total{status_class}`
- Architecture docs: update [module-map.md](../architecture/module-map.md), [dependency-direction.md](../architecture/dependency-direction.md), and [architecture/README.md](../architecture/README.md); add [`architecture/gateway.md`](../architecture/gateway.md) and [D18](../decisions/D18-gateway-tls-lives-in-gateway.md)
- Depguard rule enforcing that `gateway` may import `rotation`, `domain`, and `observability` but not `api`, `pool`, `storage`, `egress`, or `config`

## Acceptance Criteria
- `gateway` handles all `/v1/*` paths and forwards through the lease `DialContext` with a cached client per lease
- Upstream auth, session, project, and trace headers match [`architecture/upstream-contract.md`](../architecture/upstream-contract.md); incoming client credentials are not forwarded
- TLS profiles reproduce the contract's profile selection using `bogdanfinn/tls-client` (not stdlib `crypto/tls`); dependency recorded with justification
- 429 is classified as quota and burnable; 5xx and non-429 4xx are passed through with the contract's safe error headers and no burn
- `.env.example` documents every gateway variable with the relevant rule reference
- Gateway metrics match the names and labels above
- `go test ./internal/gateway/... ./internal/config/... ./internal/observability/...` passes
- No forbidden imports (depguard)
