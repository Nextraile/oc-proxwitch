# IP Rotator

Local IP rotation service and dashboard for OpenCode free tier. The backend
tracks egress IPs, rotates them through Cloudflare WARP or a manual proxy list
after quota/failure signals, and maintains a TTL-based burn list so exhausted
IPs are not reused until their quota resets.

## Features

- Egress rotation engine with WARP and manual proxy providers
- TTL-based burn list per reason with automatic purge and manual purge
- Asynchronous rotation jobs with manual trigger (`POST /api/v1/rotations`)
- SQLite persistence for burn history and rotation jobs
- Real-time dashboard over SSE with status, TTL countdown, and rotation history
- Prometheus metrics at `/metrics` and health check at `/health`
- Spec-first JSON:API contract in OpenAPI 3.1
- Separately deployable Go backend and Svelte/Vite frontend

## Quickstart

### Prerequisites

- Go 1.22+
- Node.js 20+ and npm
- `make`
- Optional: Docker and Docker Compose (containerized local stack)
- Optional: `warp-cli` on `PATH` when using `EGRESS_SOURCE=warp`

### Local development

```bash
make install
# Terminal 1 — backend
make dev-backend
# Terminal 2 — frontend
make dev-frontend
```

- Dashboard: <http://localhost:5173> (default `FRONTEND_PORT`)
- Backend API: <http://localhost:8787> (`/health`, `/metrics`, `/api/v1/...`; default `ROTATOR_PORT`)

Defaults match [`.env.example`](.env.example). `make dev-backend` safely loads
repo-root `.env` if present (values are parsed literally; shell commands are
not executed). Direct `go run ./cmd/rotator` reads process environment only
and requires `OPENCODE_UPSTREAM_URL`.
`make dev-frontend` also reads repo-root `.env` for `ROTATOR_PORT`,
`FRONTEND_PORT`, and proxy settings. Export variables in your shell to
override `.env` values.

### Docker Compose

Compose resolves its default `.env` from `docker/`, so from the repo root pass
the repo-root `.env` explicitly for interpolation; without a `.env` file, omit
`--env-file` to use defaults:

```bash
# With repo-root .env
docker compose --env-file .env -f docker/docker-compose.yml up --build

# Without .env (defaults: backend :8787, frontend :5173)
docker compose -f docker/docker-compose.yml up --build
```

- Dashboard: <http://localhost:5173> (`FRONTEND_PORT`)
- Backend health: <http://localhost:8787/health> (`ROTATOR_PORT`)

Compose builds the backend and frontend separately. Backend port mapping,
container port, and healthcheck follow `ROTATOR_PORT` (default `8787`);
backend env comes from `.env.example` plus an optional repo-root `.env`.
Frontend port mapping and preview server follow `FRONTEND_PORT` (default
`5173`); its build uses `VITE_API_BASE_URL` when set, otherwise
`http://localhost:<ROTATOR_PORT>`. Backend CORS allows
`CORS_ALLOWED_ORIGINS` (`http://localhost:5173` by default), and SQLite data
persists in the named volume `rotator-data`. Stop with
`docker compose -f docker/docker-compose.yml down`.

## Development commands

| Command | Purpose |
| :--- | :--- |
| `make install` | Download Go modules and install frontend packages |
| `make dev-backend` | Run backend on `ROTATOR_PORT` (default `8787`), loading repo-root `.env` |
| `make dev-frontend` | Run Vite on `FRONTEND_PORT` (default `5173`), proxying `/api` to backend port |
| `make test` | Run backend Go tests and frontend Vitest suite |
| `make build` | Build backend binary and frontend static assets |
| `make lint` | Run backend golangci-lint and frontend ESLint/Prettier |
| `make lint-spec` | Validate [`api/openapi.yaml`](api/openapi.yaml) |
| `make generate` | Regenerate backend API types and frontend schema |
| `make check-docs` | Check docs links and size limits (requires `lychee`) |

Optional frontend E2E smoke test: `cd frontend && npx playwright test`
(requires Playwright Chromium; see Troubleshooting).

## Configuration

All runtime settings are environment variables. Defaults and descriptions
below mirror [`.env.example`](.env.example). `OPENCODE_UPSTREAM_URL` is
required; the remaining gateway variables have defaults.

| Variable | Default | Description |
| :--- | :--- | :--- |
| `ROTATOR_PORT` | `8787` | Backend listen port |
| `ROTATOR_DB_PATH` | `./data/rotator.db` | SQLite database file path |
| `LOG_LEVEL` | `info` | Log level: `debug`, `info`, `warn`, or `error` |
| `EGRESS_SOURCE` | `warp` | Egress provider: `warp` or `manual` |
| `WARP_ROTATE_COMMAND` | `warp-cli disconnect && warp-cli registration delete && warp-cli registration new && warp-cli connect` | WARP rotation command; must be executable from `PATH` |
| `MANUAL_PROXY_FILE` | `./data/proxies.txt` | Manual proxy list, one `http://host:port` or `socks5://host:port` per line |
| `ROTATION_MAX_ATTEMPTS` | `5` | Maximum candidate search attempts (R13) |
| `ROTATION_MIN_INTERVAL_MS` | `3000` | Minimum interval between requests to egress source, in ms (R12) |
| `ROTATION_WAIT_MAX_MS` | `15000` | Maximum wait for async rotation completion, in ms (R17) |
| `TIMEOUT_RETRY_MAX` | `3` | Same-IP timeout retries before burning the IP (R16); gateway applies within one candidate attempt |
| `TIMEOUT_BACKOFF_BASE_MS` | `1000` | Base timeout backoff, in ms; doubles each retry |
| `TIMEOUT_BACKOFF_MAX_MS` | `8000` | Maximum timeout backoff, in ms |
| `TTL_QUOTA_EXCEEDED` | `86400` | TTL for `quota_exceeded` burns, in seconds (24 hours) |
| `TTL_CONNECTION_FAILED` | `600` | TTL for `connection_failed` burns, in seconds (10 minutes) |
| `TTL_TLS_FAILED` | `600` | TTL for `tls_failed` burns, in seconds (10 minutes) |
| `TTL_TIMEOUT` | `120` | TTL for `timeout` burns, in seconds (2 minutes) |
| `TTL_MANUAL` | `86400` | TTL for `manual` burns, in seconds (24 hours) |
| `FRONTEND_PORT` | `5173` | Vite dev/preview server port (also used by Docker Compose) |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173` | Comma-separated allowed origins for separate frontend deployment (D10) |
| `BURN_PURGE_INTERVAL_SECONDS` | `60` | Interval for automatic burn-list purge ticker, in seconds |
| `OPENCODE_UPSTREAM_URL` | (required) | Upstream OpenAI-compatible base URL (no endpoint path; gateway appends `/chat/completions`, `/responses`) |
| `OPENCODE_ANTHROPIC_URL` | `https://opencode.ai/inference/anthropic/v1/messages` | Anthropic-protocol endpoint for `/v1/messages` |
| `OPENCODE_MODELS_URL` | `https://opencode.ai/inference/v1/models` | Model catalog URL for `/v1/models` |
| `OPENCODE_API_KEY` | `public` | Value for the upstream `Authorization: Bearer` header |
| `GATEWAY_MAX_RETRIES` | `7` | Candidate attempts per request (R19); timeout retries bounded by `TIMEOUT_RETRY_MAX` |
| `GATEWAY_PROBE_THRESHOLD_BYTES` | `102400` | Body size at or above which a probe runs first (R20) |
| `GATEWAY_PROBE_MAX_TOKENS` | `1` | `max_tokens` sent in probe requests (R20) |
| `GATEWAY_PROBE_ENABLED` | `true` | Set `false` to disable probe-first for large bodies (R20) |
| `GATEWAY_MAX_RETRY_BODY_BYTES` | `10485760` | Maximum body size buffered for retry (R21) |
| `GATEWAY_UPSTREAM_TIMEOUT_MS` | `120000` | Non-streaming upstream request timeout, in ms |

Frontend dev/build also reads `VITE_API_PROXY_TARGET` (optional Vite `/api`
proxy target override; default `http://localhost:${ROTATOR_PORT}`) and
`VITE_API_BASE_URL` (default empty, using relative `/api` through the Vite dev
proxy; the Docker build defaults it to `http://localhost:${ROTATOR_PORT}`
unless explicitly set).

## API and dashboard

The dashboard (`FRONTEND_PORT`, default `5173`) shows the active IP, burn list
with live TTL countdown, recent rotations, and actions to rotate or purge.

The HTTP contract is [`api/openapi.yaml`](api/openapi.yaml):

| Method | Path | Description |
| :--- | :--- | :--- |
| GET | `/api/v1/status` | Current active IP and state |
| GET | `/api/v1/burned-ips` | Burn list (TTL-filtered) |
| DELETE | `/api/v1/burned-ips/{ip}` | Purge one burned IP |
| DELETE | `/api/v1/burned-ips` | Purge entire burn list (optional reason filter) |
| POST | `/api/v1/rotations` | Trigger manual rotation |
| GET | `/api/v1/rotations` | Rotation history |
| GET | `/api/v1/rotations/{id}` | Rotation job detail |
| GET | `/api/v1/events` | SSE event stream |
| GET | `/metrics` | Prometheus metrics |
| GET | `/health` | Health check |

## Architecture and docs

The Go backend exposes the JSON:API/SSE service, rotation engine, burn-list
pool, WARP/manual egress adapters, SQLite storage, and observability. The
Svelte 5/Vite TypeScript frontend consumes the generated OpenAPI types, SSE
events, and writable stores. The two units are deployed separately with no
`embed.FS`; development uses the Vite `/api` proxy and production-style builds
use `VITE_API_BASE_URL` plus backend CORS.

- Documentation index and governance: [`docs/README.md`](docs/README.md)
- Architecture: [`docs/spec/architecture/README.md`](docs/spec/architecture/README.md)
- Business rules: [`docs/spec/business-rules/README.md`](docs/spec/business-rules/README.md)
- Decisions: [`docs/spec/decisions/README.md`](docs/spec/decisions/README.md)
- Tasks: [`docs/spec/tasks/README.md`](docs/spec/tasks/README.md)
- Contributing workflow: [`CONTRIBUTING.md`](CONTRIBUTING.md)
- Local Compose stack: [`docker/docker-compose.yml`](docker/docker-compose.yml)

## Troubleshooting

**Port already in use (`ROTATOR_PORT` or `FRONTEND_PORT`):** stop the
conflicting process. Vite uses `strictPort`; adjust `ROTATOR_PORT` and/or
`FRONTEND_PORT` in the environment (and `VITE_API_PROXY_TARGET` if overriding
the backend target).

**Dashboard cannot reach backend:** local Vite development derives the `/api`
proxy target from `ROTATOR_PORT` (override with `VITE_API_PROXY_TARGET`).
Docker builds derive `VITE_API_BASE_URL` from `ROTATOR_PORT` unless explicitly
set. For separate origins, ensure `CORS_ALLOWED_ORIGINS` includes the
dashboard origin (`http://localhost:5173` or the configured frontend origin).

**Docker stack fails or stays unhealthy:** run Compose from the repo root and
pass `--env-file .env` (omit it if no `.env` exists) so `.env` values apply to
port interpolation; confirm the daemon with `docker info`, inspect
`docker compose logs -f`, and check `ROTATOR_PORT`/`FRONTEND_PORT` conflicts.
Data persists in `rotator-data`.

**`warp-cli` missing or rotation fails:** ensure `warp-cli` is on `PATH` and
`WARP_ROTATE_COMMAND` is valid, or switch to `EGRESS_SOURCE=manual` with a
readable `MANUAL_PROXY_FILE`.

**Playwright cannot launch Chromium on Linux/WSL:** install the browser with
`cd frontend && npx playwright install chromium`. If launch fails due to
missing shared libraries, install system dependencies with
`npx playwright install-deps chromium` (requires sudo/admin); common
Debian/Ubuntu runtime packages are `libnspr4`, `libnss3`, and `libasound2`
(`libasound2t64` on Ubuntu 24.04+).

**Burn list not auto-purging:** check `BURN_PURGE_INTERVAL_SECONDS` and
`rotator_burned_purged_total` at `/metrics` (`source="ttl"`).

**Go tooling errors:** verify Go 1.22+ is on `PATH` and run `make install`.
`make lint` runs golangci-lint via `go run` and may need network access.

## License

[MIT](LICENSE)
