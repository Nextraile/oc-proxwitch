# Task 27 — Live upstream verification

**Depends on:** Task 26 or a manual proxy
**References:** D3, D4

## Deliverables

- Add `backend/internal/gateway/live_test.go` with `//go:build live`:
  - accept `OPENCODE_LIVE_PROXY=http://host:port` (wrapper HTTP CONNECT) or `OPENCODE_LIVE_PROXY=socks5://host:port`, rejecting other schemes or URL shapes with a clear message; skip when unset or TCP unreachable;
  - keep SOCKS5 via existing `golang.org/x/net/proxy.SOCKS5`; add a stdlib HTTP `CONNECT` dialer in the test file (`net.Dialer.DialContext`, `CONNECT` request, `http.ReadResponse`, 2xx check, buffered-conn wrapper, context cancellation closes conn) without importing `egress` (depguard-safe);
  - skip honestly when proxy/wrapper is unavailable; never fabricate results;
  - send one request each through the gateway for `/v1/chat/completions` (explicit `"model":"big-pickle"`), `/v1/messages`, and `/v1/models`;
  - record actual statuses; check `/v1/models` response shape `{ "data": [ {"id": ...} ] }` and record any gap without transforming it.
- Update `docs/spec/architecture/upstream-contract.md` `Live verification` to document both accepted proxy schemes, wrapper-HTTP vs manual SOCKS5 commands, that the wrapper is an egress source not an upstream (control API wrapper-local), and preserve actual observed results or explicit `not run` status honestly; keep ≤300 lines.

## Acceptance Criteria

- Live test compiles with `cd backend && go test -tags live -run '^$' ./internal/gateway`.
- Test is skipped in normal CI and clearly reports unavailability when `OPENCODE_LIVE_PROXY` is unset or unreachable (D4).
- If run with a real wrapper HTTP proxy or SOCKS5 proxy, observed statuses for all three endpoints and `/v1/models` shape result are recorded in `upstream-contract.md`; if not run, no fake results are recorded (D4).
- No forbidden imports; `make lint`, `make check-docs`, and `make test` pass; docs limits (README ≤200, docs ≤300) hold.
- No fingerprint re-verification or new TLS tooling is added (D3).
