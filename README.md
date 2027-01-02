# IP Rotator

Local IP rotation service and dashboard for OpenCode free tier. The backend
tracks egress IPs, rotates through a WARP wrapper or manual proxy list after
quota/failure signals, and keeps a TTL-based burn list until quota resets.

## Features

- Egress rotation engine with WARP wrapper and manual proxy providers; fail-closed outbound (`EGRESS_MODE`)
- Startup rotation plus manual trigger (`POST /api/v1/rotations`), stream-aware waits, failure cooldown (R22)
- TTL burn list with auto/manual purge, SQLite persistence, SSE dashboard, Prometheus `/metrics`
- Operational `/health/egress`, `/health/ready`, `/usage`; diagnostics and token-usage panels
- Model discovery cache, optional trace-verified rotation, experimental idle recycle
- Spec-first OpenAPI 3.1 contract; separately deployed Go backend and Svelte/Vite frontend

## Quickstart

### Prerequisites

- Go 1.22+; Node.js 20+ and npm; `make`; optional Docker and Docker Compose
- A real egress source: real proxy (never TEST-NET/documentation ranges) or
  reachable WARP wrapper / host `warp-cli`; verify with `curl -x <proxy> https://api.ipify.org`.

### Local development

```bash
make install
make dev-backend   # Terminal 1: backend on :8787
make dev-frontend  # Terminal 2: dashboard on :5173
```

- Dashboard: <http://localhost:5173> (`FRONTEND_PORT`)
- Backend: <http://localhost:8787> (`ROTATOR_PORT`; `/health`, `/health/egress`, `/health/ready`, `/usage`, `/metrics`, `/api/v1/...`)

Defaults are in [`.env.example`](.env.example). `make dev-backend` loads repo-root
`.env` literally (no shell execution); direct `go run ./cmd/rotator` reads process
env only and requires `OPENCODE_UPSTREAM_URL`. `make dev-frontend` also reads
`ROTATOR_PORT`, `FRONTEND_PORT`, and proxy settings.

Startup rotation runs asynchronously before serving; do not call
`POST /api/v1/rotations` for the first lease. Check `/api/v1/status`:
`curl -sS http://localhost:8787/api/v1/status`. Send a real chat request with an
explicit model (body is not rewritten; default model is only a probe fallback):

```bash
curl -sS -X POST http://localhost:8787/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"big-pickle","messages":[{"role":"user","content":"Reply with OK"}],"stream":false}'
```

See the [E2E verification procedure](docs/operations/e2e-verification.md).

### Docker Compose

From repo root, pass `--env-file .env` when `.env` exists (omit otherwise).
Dashboard: <http://localhost:5173>; backend health: <http://localhost:8787/health>.

```bash
# Default: manual proxy fallback (no WARP wrapper container)
docker compose --env-file .env -f docker/docker-compose.yml up --build
# Optional rotating WARP wrapper profile (build local image first)
make warp-build && docker compose --env-file .env -f docker/docker-compose.yml --profile warp up
```

`warp-rotating-proxy` runs with `--profile warp` from local image
`opencode-proxwitch/warp-rotating-proxy:v0.2.5` (`pull_policy: never`), publishing
`127.0.0.1:${WARP_PROXY_PORT:-40001}` to fixed port 40001 and needing
`/dev/net/tun` plus `NET_ADMIN` (Windows 11: Docker Desktop WSL2). Entrypoint
checks wrapper health (`WARP_CHECK_RETRIES`, default 30), else falls back WARP → manual proxy → clear error.
`WARP_ROTATE_MODE=static` fails fast after one lease instead of rotating (R11);
CLI/TUN requires `EGRESS_MODE=tun` (default `proxy` refuses direct egress with
502, no burn). Compose mounts `data/` at `/app/manual-data`
(`MANUAL_PROXY_FILE=/app/manual-data/proxies.txt`) and `logs/` at `/app/logs`;
flat logs: `logs/backend/{api,gateway,rotation}.log`, `logs/frontend.log`.

## Development commands

| Command | Purpose |
| :--- | :--- |
| `make install` | Download Go modules and install frontend packages |
| `make dev-backend` | Run backend on `ROTATOR_PORT`, loading repo-root `.env` |
| `make dev-frontend` | Run Vite on `FRONTEND_PORT`, proxying `/api`, `/health`, `/usage` to backend |
| `make test` | Run backend Go tests and frontend Vitest suite |
| `make build` | Build backend binary and frontend static assets |
| `make lint` | Run backend golangci-lint and frontend ESLint/Prettier |
| `make lint-spec` | Validate [`api/openapi.yaml`](api/openapi.yaml) |
| `make generate` | Regenerate backend API types and frontend schema |
| `make check-docs` | Check docs links, limits, and env coverage (requires `lychee`) |
| `make check-warp` | Report host `warp-cli` availability without failing |
| `make warp-build` | Clone pinned wrapper tag, verify SHA, build local image |
| `make warp-status` | Call wrapper `/_status` on host `WARP_PROXY_PORT` |
| `make warp-rotate` | POST wrapper `/_rotate` (optional bearer token) |
| `make recycle-check` | Inspect/remove the experimental recycle flag (local or Compose) |

Optional frontend E2E: `cd frontend && npx playwright test` (Playwright Chromium
required; see Troubleshooting). `make check-docs` checks every `.env.example`
key appears here.

## Configuration

All runtime settings are environment variables; defaults mirror [`.env.example`](.env.example). `OPENCODE_UPSTREAM_URL` is required with no config fallback; other runtime variables have defaults.

| Variable | Default | Description |
| :--- | :--- | :--- |
| `ROTATOR_PORT` | `8787` | Backend listen port |
| `ROTATOR_DB_PATH` | `./data/rotator.db` | SQLite database file path |
| `LOG_LEVEL` | `info` | Log level: `debug`, `info`, `warn`, or `error` |
| `LOG_DIR` | `./logs` | Flat log root; writes `<LOG_DIR>/backend/{api,gateway,rotation}.log` |
| `EGRESS_SOURCE` | `warp` | Egress provider: `warp` or `manual`; Compose entrypoint auto-selects |
| `EGRESS_MODE` | `proxy` | `proxy` fails closed without a dialer; explicit `tun` for CLI/TUN warp-cli mode |
| `WARP_PROXY_ADDR` | `http://warp-rotating-proxy:40001` | Wrapper HTTP proxy URL; empty selects `WARP_ROTATE_COMMAND`; legacy `socks5://warp:1080` rejected in control-api |
| `WARP_PROXY_PORT` | `40001` | Host loopback port for wrapper profile; container fixed 40001 |
| `WARP_ROTATE_URL` | `http://warp-rotating-proxy:40001/_rotate` | Wrapper rotate endpoint; `/_status` and `/health` derived from origin |
| `WARP_ROTATE_MODE` | `control-api` | `control-api` (wrapper) or `static` (single-IP, fails fast, no rotation) |
| `WARP_ROTATE_COOLDOWN` | `15` | Shared rotation cooldown seconds; backend backs off on cooldown/unchanged IP (R13) |
| `WARP_ROTATE_TOKEN` | (empty) | Optional bearer token for wrapper/backend rotate requests |
| `WARP_ROTATE_COMMAND` | `warp-cli disconnect && warp-cli registration delete && warp-cli registration new && warp-cli connect` | Host WARP CLI/TUN rotation command; required only when `WARP_PROXY_ADDR` is empty |
| `WARP_VERIFY_TRACE` | `false` | Opt-in rotation-time Cloudflare `cdn-cgi/trace` check (`warp=on`, changed IP); R14 trace exception, no OpenCode probe |
| `MANUAL_PROXY_FILE` | `./data/proxies.txt` | Proxy list, one `http://host:port` or `socks5://host:port` per line; Compose uses `/app/manual-data/proxies.txt` |
| `ROTATION_MAX_ATTEMPTS` | `5` | Maximum candidate search attempts (R13) |
| `ROTATION_MIN_INTERVAL_MS` | `3000` | Minimum interval between egress source checks, ms (R12) |
| `ROTATION_WAIT_MAX_MS` | `15000` | Maximum wait for async rotation completion, ms (R17) |
| `ROTATE_ON_FAILURE_COOLDOWN` | `300` | Seconds after a failed rotation when new rotations are rejected (R22) |
| `TIMEOUT_RETRY_MAX` | `3` | Same-IP timeout retries before burning the IP (R16) |
| `TIMEOUT_BACKOFF_BASE_MS` | `1000` | Base timeout backoff, ms; doubles each retry |
| `TIMEOUT_BACKOFF_MAX_MS` | `8000` | Maximum timeout backoff, ms |
| `TTL_QUOTA_EXCEEDED` | `86400` | TTL for `quota_exceeded` burns, seconds (24 hours) |
| `TTL_CONNECTION_FAILED` | `600` | TTL for `connection_failed` burns, seconds (10 minutes) |
| `TTL_TLS_FAILED` | `600` | TTL for `tls_failed` burns, seconds (10 minutes) |
| `TTL_TIMEOUT` | `120` | TTL for `timeout` burns, seconds (2 minutes) |
| `TTL_MANUAL` | `86400` | TTL for `manual` burns, seconds (24 hours) |
| `FRONTEND_PORT` | `5173` | Vite dev/preview server port (also Docker Compose) |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173` | Comma-separated allowed origins for separate frontend deployment (D10) |
| `BURN_PURGE_INTERVAL_SECONDS` | `60` | Interval for automatic burn-list purge ticker, seconds |
| `OPENCODE_UPSTREAM_URL` | (required) | Upstream OpenAI-compatible base URL; no config fallback (example `https://opencode.ai/inference/openai/v1`) |
| `OPENCODE_ANTHROPIC_URL` | `https://opencode.ai/inference/anthropic/v1/messages` | Anthropic-protocol endpoint for `/v1/messages` |
| `OPENCODE_MODELS_URL` | `https://opencode.ai/inference/v1/models` | Model catalog URL for `/v1/models` |
| `MODEL_DISCOVERY_ENABLED` | `true` | Cache model discovery; fetch uses lease routing and never direct egress in proxy mode |
| `MODEL_DISCOVERY_INTERVAL_SECONDS` | `300` | Discovery worker interval, seconds |
| `MODEL_DISCOVERY_URL` | (empty) | Discovery fetch URL; defaults to `OPENCODE_MODELS_URL` when empty |
| `OPENCODE_API_KEY` | `public` | Value for upstream `Authorization: Bearer` header |
| `OPENCODE_CLIENT_VERSION` | `2.6.7` | Pinned client version upstream (D2); env wins over request headers |
| `OPENCODE_DEFAULT_MODEL` | `big-pickle` | Probe fallback model only (D5, R20); client bodies not rewritten |
| `OPENCODE_LIVE_PROXY` | (empty) | Optional `http://host:port` wrapper proxy or `socks5://host:port` for `-tags live` tests |
| `GATEWAY_MAX_RETRIES` | `7` | Candidate attempts per request (R19); timeout retries bounded by `TIMEOUT_RETRY_MAX` |
| `GATEWAY_PROBE_THRESHOLD_BYTES` | `102400` | Body size at or above which a probe runs first (R20) |
| `GATEWAY_PROBE_MAX_TOKENS` | `1` | `max_tokens` sent in probe requests (R20) |
| `GATEWAY_PROBE_ENABLED` | `true` | Set `false` to disable probe-first for large bodies (R20) |
| `GATEWAY_MAX_RETRY_BODY_BYTES` | `10485760` | Maximum body size buffered for retry (R21) |
| `GATEWAY_UPSTREAM_TIMEOUT_MS` | `120000` | Non-streaming upstream request timeout, ms |
| `AUTO_RECYCLE_ENABLED` | `false` | Experimental opt-in idle machine-id recycle; keep `false` |
| `AUTO_RECYCLE_THRESHOLD` | `50` | Successful rotations before requesting recycle |
| `AUTO_RECYCLE_COMMAND` | (empty) | Command run before clean recycle exit; standard image lacks Docker CLI/socket |

Frontend dev/build also reads `VITE_API_PROXY_TARGET` (optional Vite proxy target
for `/api`, `/health`, and `/usage`; default `http://localhost:${ROTATOR_PORT}`)
and `VITE_API_BASE_URL` (default empty using relative `/api`; Docker builds
default it to `http://localhost:${ROTATOR_PORT}` unless set).

## API and dashboard

The dashboard (`FRONTEND_PORT`, default `5173`) updates without manual refresh:
SSE drives live events, background polling/resync covers the rest (15s with SSE
open, 5s fallback; reconnect resync; paused hidden). Panels show active IP,
burn list with TTL countdown, recent rotations, rotate/purge actions,
diagnostics (host IP from `window.location.hostname`, egress IP/source/age,
tunnel state, direct-egress alert), usage (today totals, per-model breakdown,
recent tok/s). Contract: [`api/openapi.yaml`](api/openapi.yaml); endpoints:
`/api/v1/status`, `/api/v1/burned-ips`, `/api/v1/rotations`, `/api/v1/events`
(SSE), `/metrics`, `/health`, plus non-OpenAPI `/health/egress`, `/health/ready`,
`/usage` (health 503 when degraded/not ready; usage best-effort JSON).
`WARP_VERIFY_TRACE=true` is the narrow opt-in R14 trace exception; standalone health checks and OpenCode probes remain prohibited.

## Architecture and docs

The Go backend exposes JSON:API/SSE, rotation, burn-list pool, WARP/manual egress adapters, SQLite storage, and observability. The Svelte 5/Vite TypeScript frontend consumes generated OpenAPI types, SSE events, and stores. The two units deploy separately with no `embed.FS`; dev uses the Vite `/api`, `/health`, `/usage` proxy and production-style builds use `VITE_API_BASE_URL` plus backend CORS.

- Documentation governance: [`docs/README.md`](docs/README.md)
- Architecture: [`docs/spec/architecture/README.md`](docs/spec/architecture/README.md)
- Business rules: [`docs/spec/business-rules/README.md`](docs/spec/business-rules/README.md)
- Decisions: [`docs/spec/decisions/README.md`](docs/spec/decisions/README.md)
- Tasks: [`docs/spec/tasks/README.md`](docs/spec/tasks/README.md)
- E2E verification: [`docs/operations/e2e-verification.md`](docs/operations/e2e-verification.md)
- Contributing: [`CONTRIBUTING.md`](CONTRIBUTING.md)
- Compose stack: [`docker/docker-compose.yml`](docker/docker-compose.yml)

## Troubleshooting

- **Port in use (`ROTATOR_PORT`/`FRONTEND_PORT`):** stop conflicting process; Vite uses `strictPort`; adjust port and optional `VITE_API_PROXY_TARGET`.
- **Dashboard cannot reach backend:** local Vite derives proxy targets from `ROTATOR_PORT`; Docker builds derive `VITE_API_BASE_URL` from `ROTATOR_PORT`. For separate origins add dashboard origin to `CORS_ALLOWED_ORIGINS`.
- **Docker unhealthy:** run from repo root with `--env-file .env` when present; check `docker info`, `docker compose logs -f`, port conflicts. Data persists in `rotator-data`.
- **`warp-cli` missing or rotation fails:** run `make warp-build` with `--profile warp`, put `warp-cli` on `PATH` with `WARP_ROTATE_COMMAND` and `EGRESS_MODE=tun`, or use manual proxies.
- **Recycle in Compose:** check `/app/data/.recycle_requested` via `make recycle-check`; standard image lacks Docker CLI/socket for `AUTO_RECYCLE_COMMAND`.
- **Playwright Chromium on Linux/WSL:** `cd frontend && npx playwright install chromium`; if libraries missing, `npx playwright install-deps chromium` (sudo; e.g. `libnspr4`, `libnss3`, `libasound2`/`libasound2t64`).
- **Burn list not auto-purging:** check `BURN_PURGE_INTERVAL_SECONDS` and `rotator_burned_purged_total` at `/metrics` (`source="ttl"`).
- **Go tooling errors:** verify Go 1.22+ on `PATH` and run `make install`; `make lint` uses `go run` and may need network.

## License

[MIT](LICENSE)
