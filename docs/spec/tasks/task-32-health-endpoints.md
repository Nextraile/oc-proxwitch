# Task 32 — Health endpoints

**Depends on:** nothing
**References:** R11, R14, R17

## Deliverables

- Add `backend/internal/api/handler/health.go` with local callback types only (no `egress` or `storage` imports): a snapshot callback returning IP, source, acquired-at, `HasLease`, `HasDialer`, `TraceChecked`, `TraceVerified`; `ProviderHealthy(ctx) bool`; and options `EgressSource`, `EgressMode`, `WarpVerifyTrace`, `Now`.
- Add `LeaseSnapshot`/`LeaseStatus` to `backend/internal/rotation/engine.go`, setting acquired-at on startup activation/success and clearing on burn.
- Add optional `egress.HealthChecker`; implement `WARPControlProvider.Health(ctx)` using wrapper `/_status` (`warp_connected=true`, `rotating=false`, non-empty `egress_ip`) and `manual.Provider.Health(ctx)` using proxy-file read plus bounded TCP dial to the proxy host (no HTTP or OpenCode probe).
- Mount `GET /health/egress` and `GET /health/ready` on the outer mux outside the OpenAPI validator via `Routes.GetHealthEgress` and `Routes.GetHealthReady` in `backend/internal/api/server.go`; update Routes literals in `backend/internal/api/server_test.go`, `backend/internal/api/handler/contract_helpers_test.go`, and `backend/test/integration_test.go`.
- `/health/egress`: 200 iff lease active and provider healthy; JSON fields `status` (`ok|degraded`), `active_ip`, `egress_source`, `lease_age_seconds`, `direct_egress`; otherwise 503. `direct_egress = EgressMode != "tun" && (!HasLease || !HasDialer)`.
- `/health/ready`: 200 iff lease active AND not direct AND provider healthy AND (`!WARP_VERIFY_TRACE || (TraceChecked && TraceVerified)`); otherwise 503. Response JSON `{"status","tunnel","direct_egress","egress_source"}`. No Cloudflare request and no OpenCode probe in health handlers; provider health uses a bounded 2s context and both endpoints return operational JSON, not JSON:API or OpenAPI.
- Wire callbacks and routes in `backend/cmd/rotator/main.go`.

## Acceptance Criteria

- Tests `TestHealthEgressOK_A5`, `TestHealthEgressNoLease_A5`, `TestHealthReadyOK_A5`, `TestHealthReadyDirect_A5`, `TestHealthReadyTraceDisabled_A5` (default false returns 200), and `TestHealthReadyTraceRequiredMissing_A5` (true + missing trace returns 503) pass, plus a cached-trace test proving no external trace call occurs.
- Targeted handler/API/config tests and `make test` pass; `/health/egress` and `/health/ready` are documented in deployment/README and excluded from `api/openapi.yaml`.
- Default `WARP_VERIFY_TRACE=false` yields ready 200 for an active non-direct healthy lease; `WARP_VERIFY_TRACE=true` requires cached `TraceChecked && TraceVerified`.
- Manual `curl` checks when a backend is available; otherwise record skipped/unverified, never fabricated.
