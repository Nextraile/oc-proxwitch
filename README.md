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

- Dashboard: <http://localhost:5173>
- Backend API: <http://localhost:8787> (`/health`, `/metrics`, `/api/v1/...`)

Defaults match [`.env.example`](.env.example). The backend reads process
environment variables directly; it does not auto-load a `.env` file. Export
variables in your shell to override defaults.

### Docker Compose

```bash
cd docker
docker compose up --build
```

- Dashboard: <http://localhost:5173>
- Backend health: <http://localhost:8787/health>

Compose builds the backend and frontend separately, serves the frontend build
on `:5173` with `VITE_API_BASE_URL=http://localhost:8787`, and allows
`http://localhost:5173` through backend CORS. It loads defaults from
`.env.example` plus an optional repo-root `.env`, and persists SQLite data in
the named volume `rotator-data`. Stop with `docker compose down`.

## Development commands

| Command | Purpose |
| :--- | :--- |
| `make install` | Download Go modules and install frontend packages |
| `make dev-backend` | Run backend on `:8787` |
| `make dev-frontend` | Run Vite dev server on `:5173` (proxies `/api` to `:8787`) |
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
below mirror [`.env.example`](.env.example).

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
| `TIMEOUT_RETRY_MAX` | `3` | Timeout retries before burning the IP (R16) |
| `TIMEOUT_BACKOFF_BASE_MS` | `1000` | Base timeout backoff, in ms; doubles each retry |
| `TIMEOUT_BACKOFF_MAX_MS` | `8000` | Maximum timeout backoff, in ms |
| `TTL_QUOTA_EXCEEDED` | `86400` | TTL for `quota_exceeded` burns, in seconds (24 hours) |
| `TTL_CONNECTION_FAILED` | `600` | TTL for `connection_failed` burns, in seconds (10 minutes) |
| `TTL_TLS_FAILED` | `600` | TTL for `tls_failed` burns, in seconds (10 minutes) |
| `TTL_TIMEOUT` | `120` | TTL for `timeout` burns, in seconds (2 minutes) |
| `TTL_MANUAL` | `86400` | TTL for `manual` burns, in seconds (24 hours) |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173` | Comma-separated allowed origins for separate frontend deployment (D10) |
| `BURN_PURGE_INTERVAL_SECONDS` | `60` | Interval for automatic burn-list purge ticker, in seconds |

Frontend builds also read `VITE_API_BASE_URL` (default empty, using relative
`/api` through the Vite dev proxy; the Docker build defaults it to
`http://localhost:8787`).

## API and dashboard

The dashboard at `:5173` shows the active IP, burn list with live TTL
countdown, recent rotations, and actions to rotate or purge.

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

**Port already in use (`8787` or `5173`):** stop the conflicting process. Vite
uses `strictPort`; change `ROTATOR_PORT` and the matching client/proxy target
if the backend port must differ.

**Dashboard cannot reach backend:** local Vite development expects the backend
on `:8787`. Docker builds use `VITE_API_BASE_URL=http://localhost:8787`; when
frontend and backend are separate origins, ensure `CORS_ALLOWED_ORIGINS`
includes the dashboard origin (`http://localhost:5173` by default).

**Docker stack fails or stays unhealthy:** confirm the daemon is running with
`docker info`, inspect `docker compose logs -f`, and check for host port
conflicts on `8787`/`5173`. Data persists in the `rotator-data` volume.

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
