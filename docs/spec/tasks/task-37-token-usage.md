# Task 37 — Token usage metrics and panel

**Depends on:** nothing (backend precedes frontend panel)
**References:** R19, R20, R21

## Deliverables

- Add idempotent migration `backend/migrations/0004_token_usage.sql` creating `token_usage (id INTEGER PRIMARY KEY AUTOINCREMENT, ip TEXT, model TEXT, endpoint TEXT, prompt_tokens INTEGER, completion_tokens INTEGER, total_tokens INTEGER, duration_ms INTEGER, created_at INTEGER)` with an index on `created_at`.
- Add `backend/internal/gateway/usage.go` with a parser and `UsageStore`/SQL repository (`Insert`, today/per-model/recent query).
- Stream observer in `gateway/stream.go` must preserve forwarded bytes exactly and handle fragmented `data:` chunks plus final `usage` best-effort; `gateway/retry.go` parses non-stream JSON `usage`; `gateway/gateway.go` captures start/duration/IP/model/endpoint and persists best-effort. Missing usage logs at `DEBUG` only and does not fail the request.
- Metrics in `backend/internal/observability/metrics/metrics.go`: `gateway_tokens_total{direction="prompt|completion|total"}` and `gateway_requests_tokens_histogram{model="..."}` with explicit buckets `100,500,1000,5000,10000,50000,100000,500000` (`_bucket/_sum/_count`).
- Add `backend/internal/api/handler/usage.go`; mount `GET /usage` on the outer mux outside the OpenAPI validator via `Routes.GetUsage` in `backend/internal/api/server.go`; wire callbacks from `backend/cmd/rotator/main.go`.
- `/usage` JSON contract: `window_seconds`, `generated_at`, `today{prompt_tokens,completion_tokens,total_tokens,requests}`, `by_model[{model,prompt_tokens,completion_tokens,total_tokens,requests}]`, and `recent{window_seconds,total_tokens,requests,tokens_per_second}`. Today uses UTC midnight; recent is a fixed 300s window; `tokens_per_second = recent total_tokens / max(sum duration_ms/1000, 1)`. Operational JSON, not JSON:API or OpenAPI.
- Update all `api.Routes` literals for `GetUsage` (and Task 32 health routes): `backend/internal/api/server_test.go`, `backend/internal/api/handler/contract_helpers_test.go`, `backend/test/integration_test.go`; add `TestRouterMountsUsageOutsideOpenAPI`.
- Frontend: add `frontend/src/lib/components/Usage.svelte` and `frontend/src/lib/stores/usage.ts`; update `+page.svelte` and `vite.config.ts` (`/usage` proxy). Poll `/usage` every 5s; display today totals, per-model breakdown, recent window/tok/s, and a quiet error state; no generated OpenAPI client/schema changes.

## Acceptance Criteria

- Tests `TestParseUsageOpenAI`, `TestParseUsageStream`, `TestUsagePersisted`, `TestUsageMetrics_A7`, the `/usage` handler test, `TestRouterMountsUsageOutsideOpenAPI`, and updated migration tests pass.
- `make test`, `make lint`, `make build`, and `cd frontend && npm test && npm run build` pass.
- `/metrics` exposes the counters/histogram; `/usage` returns the documented JSON; `/api/v1/*` and `api/openapi.yaml` are untouched; all Routes literals compile.
- Manual request/dashboard check when a real server is available; otherwise record skipped/unverified, never fabricated.
