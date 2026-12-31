# Task 29 — Docs and defaults sweep

**Depends on:** Tasks 23–28
**References:** D1, D2, D5, R14, R20

## Deliverables

- Update `.env.example` with final defaults and comments:
  - `OPENCODE_DEFAULT_MODEL=big-pickle`, `OPENCODE_CLIENT_VERSION=2.6.7`, `WARP_PROXY_ADDR=socks5://warp:1080`, `OPENCODE_LIVE_PROXY=` (SOCKS5-only comment), `WARP_SOCKS_PORT=1080`, `LOG_DIR=./logs`, with rule references where applicable.
- Update `README.md` (≤200 lines):
  - quickstart notes automatic startup rotation (no manual `POST /api/v1/rotations`), real proxies not TEST-NET, E2E doc link, explicit chat model body, and all `.env.example` variable names covered;
  - Docker section notes optional WARP sidecar/profile, `/dev/net/tun` WSL2 requirement, fallback chain, and logging layout.
- Update `scripts/check-docs.sh` and `docs/README.md`:
  - env-coverage loop over `.env.example` keys requiring a matching token in README;
  - docs limits become `AGENTS.md` ≤80, `README.md` ≤200, `docs/**/*.md` ≤300.
- Update `docs/spec/architecture/upstream-contract.md` rows: `OPENCODE_UPSTREAM_URL` required with no config fallback and example `https://opencode.ai/inference/openai/v1`; `OPENCODE_CLIENT_VERSION=2.6.7` env wins over headers; `OPENCODE_DEFAULT_MODEL=big-pickle` probe-only; remove stale `OPENCODE_ZEN_TARGET_BASE`/unset-default contradictions; include Live verification cross-reference.
- Update `docs/spec/architecture/deployment.md` with logging layout (Task 25) and WARP sidecar section (Task 26); ensure `docs/spec/tasks/README.md` index and dependency summary match `{23,24,25,26} → 27 → 28 → 29`.

## Acceptance Criteria

- `make check-docs` exits 0, including link check, env coverage, and size limits.
- `wc -l AGENTS.md README.md` reports `AGENTS.md` ≤80 and `README.md` ≤200; every `docs/**/*.md` is ≤300 lines.
- No env variable in `.env.example` is undocumented in README.
- README quickstart makes startup rotation automatic and real-proxy requirement explicit; chat example includes explicit model body.
- Upstream contract and deployment docs contain no stale defaults or unverified claims; task dependency summary matches `{23,24,25,26} → 27 → 28 → 29`.
- `make test`, `make lint`, `make lint-spec`, `make build` pass (final verification follows repo gates).
