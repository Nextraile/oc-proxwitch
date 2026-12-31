# Task 21 — Gateway wiring

**Depends on:** Task 18, Task 19, Task 20

## Deliverables
- `cmd/rotator/main.go` — construct the gateway from config and register it on the same mux as the management API
- Routes: `/v1/*` (gateway), `/api/v1/*` (management), `/metrics`, `/health`
- Gateway config variables from [`.env.example`](../../../.env.example) passed into gateway options; no gateway state shared with management handlers except through the rotation engine

## Acceptance Criteria
- Gateway and management API are wired separately on the same server; `/api/v1/*` behavior is unchanged
- Startup is non-blocking (R18): the gateway listens before the first lease is ready and requests wait/return 503 via `WaitForLease` (R17)
- No standalone health check endpoint is added (R14 revised; probes are request-flow only)
- No periodic rotation (R11), no account-level fallback (R15), and no embedded frontend (D10)
- `make build` and `make test` pass
- No forbidden imports (depguard)
