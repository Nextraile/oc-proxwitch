# Task 36 — Model discovery

**Depends on:** nothing
**References:** R13, R14

## Deliverables

- Add idempotent migration `backend/migrations/0003_model_catalog.sql` creating `model_catalog (id TEXT PRIMARY KEY, protocol TEXT, metadata_json TEXT, discovered_at INTEGER);`. Migrations remain in `backend/migrations/`.
- Add `backend/internal/gateway/models.go` with the discovery worker/cache, `ModelCatalogStore` interface, and SQL repository using `database/sql` (no `storage` import).
- Add config in `backend/internal/config/config.go`: `MODEL_DISCOVERY_ENABLED=true`, `MODEL_DISCOVERY_INTERVAL_SECONDS=300`, and `MODEL_DISCOVERY_URL` defaulting to `OPENCODE_MODELS_URL`; document in `.env.example`. Start `go worker.Run(ctx)` non-blocking from `backend/cmd/rotator/main.go` with shutdown on main ctx cancel.
- Intercept `/v1/models` and `/v1/models/{id}` in gateway/retry and route `/v1/models/{id}` to the models URL suffix in `upstream.go`.
- Fetch routing: acquire a lease via `WaitForLease` bounded; no lease → skip + warn. `DialContext != nil` → use it; nil + `EGRESS_MODE=tun` → direct transport allowed; nil + `proxy` → skip + warn and never direct fetch. Close the lease; send no auth/token headers; never cache errors.
- Cache/serve: successful transaction marks unseen rows `discovered_at=0` and upserts seen rows; serve only `discovered_at>0`; stale rows are not deleted. Enabled with populated cache → OpenAI list `{"object":"list","data":[{"id","object":"model","created","owned_by"}]}` with metadata fallbacks. Enabled with empty cache or fetch error → upstream pass-through. `/v1/models/{id}` cache miss → upstream pass-through; disabled → existing pass-through.
- Discovery is a suggestion catalog; upstream remains authoritative for acceptance. Update `backend/internal/storage/sqlite/db_test.go` schema expectations for the migration.

## Acceptance Criteria

- Tests `TestModelDiscoveryWorker_Interval`, `TestModelsMerge_A1`, `TestModelsFallbackToUpstream`, and `TestModelsSchemaOpenAICompatible` pass; migration tests pass.
- No direct discovery fetch occurs in proxy mode with a nil dialer; failures log warning and fall back to pass-through without caching errors.
- `make test` passes; `api/openapi.yaml` and `/api/v1/*` remain unchanged.
- Manual `curl /v1/models` check when a real environment exists; otherwise record skipped/unverified, never fabricated.
