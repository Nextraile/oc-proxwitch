# Test Strategy

- `pool` — unit tests: `IsEligible` with burn list + variable TTL
- `rotation` — unit tests with **mock** `Pool`/`Egress`/`Store`/`EventBus`: R13 loop, R16 backoff, R4 mutex
- `egress/warp` — integration with fake `warp-cli` on PATH
- `api/handler` — contract tests against [`openapi.yaml`](../../../api/openapi.yaml)
- `storage/sqlite` — migration + TTL query tests
- `observability` — metrics output matches promised names
- Frontend — component tests (Vitest + Testing Library), E2E smoke (Playwright)
