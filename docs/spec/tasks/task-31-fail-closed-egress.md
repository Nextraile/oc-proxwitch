# Task 31 — Fail-closed outbound guard

**Depends on:** nothing
**References:** R14, R15, D17

## Deliverables

- Add validated `EgressMode` (`proxy|tun`, default `proxy`) in `backend/internal/config/config.go`; `EGRESS_MODE` is documented in `.env.example`.
- Add `Lease.Source`, `Lease.TraceChecked`, and `Lease.TraceVerified` in `backend/internal/egress/egress.go`; set `Source` in `backend/internal/egress/warp/warp.go` (`warp`) and `manual/manual.go` (`manual`).
- Add `Options.EgressMode` and `Options.EgressSource` in `backend/internal/gateway/gateway.go`; wire both from `backend/cmd/rotator/main.go`.
- Add `ValidateLease(lease rotation.Lease) error` and a JSON 502 writer in `backend/internal/gateway/forward.go`. In `retry.go`, check immediately after `WaitForLease` before probe or body forward.
- Behavior: when `lease.DialContext == nil && EgressMode != "tun"`, return 502 with body exactly `{"error":"no outbound proxy configured; refusing direct egress"}`, do not burn, and log `ERROR` with `endpoint` and `lease_source` (`lease.Source`, falling back to `Options.EgressSource` or `unknown`).
- CLI/TUN path: control-api with empty `WARP_PROXY_ADDR` selects `warp.New` with a nil dialer and requires explicit `EGRESS_MODE=tun`; no implicit inference. Config validates the enum only.
- Update legacy nil-dialer fixtures to supply a dialer or explicit `EgressMode: "tun"` as appropriate.

## Acceptance Criteria

- Tests `TestFailClosedOutbound_A6` (proxy + nil dialer returns 502, no burn, logs endpoint/source) and `TestFailClosedOutboundTun_A6` (tun + nil dialer forwards) pass.
- `cd backend && go test ./internal/gateway ./internal/config` and `make test` pass; `make lint` depguard checks pass.
- CLI/TUN requires `EGRESS_MODE=tun` in docs, README, and `.env.example`; no direct egress occurs under the default `proxy` mode.
- Manual empty-proxy request under `EGRESS_MODE=proxy` returns 502 with no burn; otherwise record the manual check as skipped/unverified, never fabricated.
