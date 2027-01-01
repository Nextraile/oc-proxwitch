# Task 29 — Docs and defaults sweep

**Depends on:** Tasks 23–28
**References:** D1, D2, D5, R14, R20

## Deliverables

- Update `.env.example` with final defaults and comments:
  - `OPENCODE_DEFAULT_MODEL=big-pickle`, `OPENCODE_CLIENT_VERSION=2.6.7`, `WARP_PROXY_ADDR=http://warp-rotating-proxy:40001` (comment empty selects CLI/TUN; legacy `socks5://warp:1080` rejected), `WARP_PROXY_PORT=40001`, `WARP_ROTATE_URL=http://warp-rotating-proxy:40001/_rotate`, `WARP_ROTATE_MODE=control-api`, `WARP_ROTATE_COOLDOWN=15`, commented optional `# WARP_ROTATE_TOKEN=`, `OPENCODE_LIVE_PROXY=` (wrapper HTTP or SOCKS5 comment), `LOG_DIR=./logs`; remove the old host SOCKS5 port variable; comments cite R11/R13/R14/R19.
- Update `README.md` (≤200 lines):
  - quickstart notes automatic startup rotation (no manual `POST /api/v1/rotations`), real proxies not TEST-NET, E2E doc link, explicit chat model body, and all `.env.example` variable names covered;
  - Docker section notes `make warp-build` + local image `opencode-proxwitch/warp-rotating-proxy:v0.2.5`, optional `warp` profile, `/dev/net/tun` and `NET_ADMIN`, fallback chain, static fail-fast, health, and logging layout; commands table adds `make warp-build`, `make warp-status`, `make warp-rotate`; remove obsolete static-sidecar wording.
  - config table removes the old host SOCKS5 port variable and adds `WARP_PROXY_PORT`, `WARP_ROTATE_URL`, `WARP_ROTATE_MODE`, `WARP_ROTATE_COOLDOWN`, `WARP_ROTATE_TOKEN`; updates `WARP_PROXY_ADDR` default/description.
- Keep `scripts/check-docs.sh` and `docs/README.md` limits: `AGENTS.md` ≤80, `README.md` ≤200, `docs/**/*.md` ≤300, and env coverage of every active `.env.example` key in README.
- Update `docs/spec/architecture/upstream-contract.md` rows and `Live verification`: accepted `http://` wrapper proxy and `socks5://` proxy, wrapper is an egress source not an upstream (control API wrapper-local), preserve not-run result honestly; keep required `OPENCODE_UPSTREAM_URL` row, `OPENCODE_CLIENT_VERSION` env precedence, and probe-only `OPENCODE_DEFAULT_MODEL`.
- Update `docs/spec/architecture/deployment.md` with wrapper build/tag/context, Compose ports/privileges/volume/healthcheck, control schema, cooldown, optional token, mode precedence, legacy env rejection, fallback/retry, WSL2/tun, and Make targets; ensure `docs/spec/tasks/README.md` index and dependency summary match `{23,24,25,26} → 27 → 28 → 29` and no `spec` doc type is added.

## Acceptance Criteria

- `make check-docs` exits 0, including link check, env coverage, and size limits.
- `wc -l AGENTS.md README.md` reports `AGENTS.md` ≤80 and `README.md` ≤200; every `docs/**/*.md` is ≤300 lines.
- No active env variable in `.env.example` is undocumented in README; the removed host SOCKS5 port variable has no hits in `.env.example`, README, architecture/deployment, e2e, or task-26–29.
- README quickstart makes startup rotation automatic and real-proxy requirement explicit; chat example includes explicit model body.
- Upstream contract and deployment docs contain no stale defaults or unverified claims; task dependency summary matches `{23,24,25,26} → 27 → 28 → 29`.
- `make test`, `make lint`, `make lint-spec`, `make check-docs`, and `make build` pass (final verification follows repo gates); no attribution or unrequested doc types added.
