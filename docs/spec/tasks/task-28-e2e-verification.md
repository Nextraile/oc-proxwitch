# Task 28 — E2E verification procedure

**Depends on:** Task 27
**References:** D4, D5

## Deliverables

- Add `docs/operations/e2e-verification.md` with:
  - prerequisites: real proxy (not TEST-NET) or reachable WARP wrapper, and `curl -x <proxy> https://api.ipify.org`;
  - setup: clone → `.env` → repo-root `data/proxies.txt` for manual fallback (Compose sees `/app/manual-data/proxies.txt`) → `make warp-build` → `docker compose up` or `docker compose --profile warp up` → verify `/api/v1/status` shows non-null active IP;
  - wrapper health/status/rotate commands using host `WARP_PROXY_PORT` (default `40001`) and fixed internal container port `40001`; no host SOCKS5 port variable;
  - real chat request `POST /v1/chat/completions` with explicit `"model":"big-pickle"` (client body not rewritten);
  - interpretation: 200 pass, 429 upstream rejected/stop/report, 403 fingerprint issue/stop/report, 5xx outage/do not burn IP;
  - live test commands for wrapper HTTP proxy (`OPENCODE_LIVE_PROXY=http://127.0.0.1:${WARP_PROXY_PORT:-40001}`) and manual SOCKS5 (`socks5://127.0.0.1:1080`);
  - wrapper fallback, static fail-fast single-IP limitation, and checklist additions.
- Update `docs/README.md` to add the operations doc type/index entry for `docs/operations/`.

## Acceptance Criteria

- A user can follow the procedure without reading source code; all relative links resolve and the document is ≤300 lines.
- Procedure includes prerequisites, real proxy check, startup rotation expectation without manual POST, explicit chat model body, status interpretation, both live test command forms, wrapper fallback/static fail-fast limitation, and checklist.
- `make check-docs` exits 0 and `wc -l docs/operations/e2e-verification.md` is ≤300.
- Live-test skipped/unavailable outcome is documented honestly, never fabricated (D4).
- No API behavior or business-rule changes are introduced.
