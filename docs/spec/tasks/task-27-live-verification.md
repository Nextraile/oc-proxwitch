# Task 27 — Live upstream verification

**Depends on:** Task 26 or a manual proxy
**References:** D3, D4

## Deliverables

- Add `backend/internal/gateway/live_test.go` with `//go:build live`:
  - accept only `OPENCODE_LIVE_PROXY` in `socks5://host:port` form, otherwise skip/fail with a clear message;
  - use existing `golang.org/x/net/proxy` SOCKS5 dialer without importing `egress` (depguard-safe);
  - skip honestly when proxy/sidecar is unavailable; never fabricate results;
  - send one request each through the gateway for `/v1/chat/completions` (explicit `"model":"big-pickle"`), `/v1/messages`, and `/v1/models`;
  - record actual statuses; check `/v1/models` response shape `{ "data": [ {"id": ...} ] }` and record any gap without transforming it.
- Update `docs/spec/architecture/upstream-contract.md` with a `Live verification` section recording actual observed results or explicit `not run` status, and reference the `-tags live` test.

## Acceptance Criteria

- Live test compiles with `cd backend && go test -tags live -run '^$' ./internal/gateway`.
- Test is skipped in normal CI and clearly reports unavailability when `OPENCODE_LIVE_PROXY` is unset or unreachable (D4).
- If run with a real SOCKS5 proxy, observed statuses for all three endpoints and `/v1/models` shape result are recorded in `upstream-contract.md`; if not run, no fake results are recorded (D4).
- No forbidden imports; `make lint` and `make test` pass.
- No fingerprint re-verification or new TLS tooling is added (D3).
