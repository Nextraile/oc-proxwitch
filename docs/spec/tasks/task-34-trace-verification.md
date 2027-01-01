# Task 34 — Trace-verified rotation

**Depends on:** nothing
**References:** R13, R14 trace exception

## Deliverables

- Add `ControlOptions.VerifyTrace`, `TraceURL` (default Cloudflare `cdn-cgi/trace`), and `OnTraceVerified` to `backend/internal/egress/warp/warp.go`; add `ErrTraceVerificationFailed` in `backend/internal/egress/egress.go`.
- When `WARP_VERIFY_TRACE=true` on the control-api wrapper path, `Acquire` uses the new lease dialer to GET the trace URL and parse `warp=on` plus `ip=...`; require `warp=on` and `ip != previous_ip`. Verification failure closes the dialer and returns `*egress.RetryableError` wrapping `ErrTraceVerificationFailed` (no burn; Searcher continues bounded by `ROTATION_MAX_ATTEMPTS`/R13). Success sets `Lease.TraceChecked=true`, `Lease.TraceVerified=true`, and invokes the callback.
- This is the narrow opt-in rotation-time R14 exception: no OpenCode probe, no user-request probe, and no standalone health check. Unsupported modes warn and do not fabricate a verified trace; `WARP_VERIFY_TRACE=true` without checked/verified trace leaves readiness degraded.
- Add `WARP_VERIFY_TRACE` default `false` in `backend/internal/config/config.go`; pass it from `backend/cmd/rotator/main.go` with a callback logging `rotation.log` with `warp=on` and the new IP.
- Document the exception in deployment/upstream-contract and AGENTS; `/health/ready` reads cached trace fields only and never calls Cloudflare.

## Acceptance Criteria

- Tests `TestTraceVerifyOK_A3`, `TestTraceVerifyNoWarp_A3`, and `TestTraceVerifySameIP_A3` pass in `backend/internal/egress/warp/warp_test.go`.
- Targeted warp tests and `make test` pass; `WARP_VERIFY_TRACE=false` default preserves current behavior and adds no OpenCode probes.
- Manual `WARP_VERIFY_TRACE=true` wrapper log check remains unverified without a wrapper; record explicitly as skipped/unverified, never fabricated.
