# Task 28 — E2E verification procedure

**Depends on:** Task 27
**References:** D4, D5

## Deliverables

- Add `docs/operations/e2e-verification.md` with:
  - prerequisites: real proxy (not TEST-NET) or reachable WARP sidecar, and `curl -x <proxy> https://api.ipify.org`;
  - setup: clone → `.env` → repo-root `data/proxies.txt` for manual fallback (Compose sees `/app/manual-data/proxies.txt`) → `docker compose up` or `docker compose --profile warp up --build` → verify `/api/v1/status` shows non-null active IP;
  - real chat request `POST /v1/chat/completions` with explicit `"model":"big-pickle"` (client body not rewritten);
  - interpretation: 200 pass, 429 upstream rejected/stop/report, 403 fingerprint issue/stop/report, 5xx outage/do not burn IP;
  - automated command `cd backend && OPENCODE_LIVE_PROXY=socks5://127.0.0.1:${WARP_SOCKS_PORT:-1080} go test -tags live ./...`;
  - WARP sidecar health, manual fallback, static single-IP limitation, and a checklist table.
- Update `docs/README.md` to add the operations doc type/index entry for `docs/operations/`.

## Acceptance Criteria

- A user can follow the procedure without reading source code; all relative links resolve and the document is ≤300 lines.
- Procedure includes prerequisites, real proxy check, startup rotation expectation without manual POST, explicit chat model body, status interpretation, live test command, WARP fallback/static limitation, and checklist.
- `make check-docs` exits 0 and `wc -l docs/operations/e2e-verification.md` is ≤300.
- Live-test skipped/unavailable outcome is documented honestly, never fabricated (D4).
- No API behavior or business-rule changes are introduced.
