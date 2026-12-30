# IP Rotator

Local IP rotation gateway for OpenCode free tier. Automatically rotates
egress IPs (via Cloudflare WARP or a manual proxy list) when the upstream
returns a quota-exceeded signal, and maintains a TTL-based burn list so
exhausted IPs are not reused until their quota resets.

## Features

- One-port gateway (OpenAI-compatible) for OpenCode clients
- Automatic IP rotation on quota-exceeded / connection failure / timeout
- TTL-based burn list (variable per reason; auto-purged)
- Manual rotation and manual purge
- Real-time dashboard (SSE) with TTL countdown
- Prometheus metrics
- Spec-first API (OpenAPI 3.1, JSON:API)
- Monorepo: Go backend + Svelte frontend, separately deployed

## Quickstart

### Prerequisites

- Go 1.22+
- Node.js 20+
- `warp-cli` (for WARP egress source)
- `make`

### Install

```bash
git clone <repo>
cd oc-proxwitch
cp .env.example .env
make install
```

### Run

```bash
# Terminal 1 — backend
make dev-backend

# Terminal 2 — frontend
make dev-frontend
```

Dashboard: http://localhost:5173
Backend API: http://localhost:8787

### Docker

```bash
cd docker && docker compose up
```

## Configuration

All configuration is via environment variables. See [`.env.example`](.env.example) for the
full list with defaults and descriptions.

Key variables:

| Variable | Default | Description |
| :--- | :--- | :--- |
| `ROTATOR_PORT` | `8787` | Backend listen port |
| `EGRESS_SOURCE` | `warp` | `warp` or `manual` |
| `ROTATION_MAX_ATTEMPTS` | `5` | Max candidate search attempts |
| `ROTATION_WAIT_MAX_MS` | `15000` | Max wait for async rotation |
| `TTL_QUOTA_EXCEEDED` | `86400` | Burn TTL for quota exceeded (s) |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173` | Allowed CORS origins |

## Usage

### Point OpenCode at the gateway

Configure OpenCode (or 9Router) to use `http://localhost:8787/v1` as the
OpenAI-compatible base URL.

### Dashboard

Open http://localhost:5173 to see:
- Active IP, egress source, uptime
- Burn list with live TTL countdown
- Recent rotations
- "Rotate now" button

### API

See [`api/openapi.yaml`](api/openapi.yaml) for the full contract. Key endpoints:

| Method | Path | Description |
| :--- | :--- | :--- |
| GET | `/api/v1/status` | Current active IP and state |
| GET | `/api/v1/burned-ips` | Burn list (TTL-filtered) |
| DELETE | `/api/v1/burned-ips/{ip}` | Purge one burned IP |
| DELETE | `/api/v1/burned-ips` | Purge entire burn list |
| POST | `/api/v1/rotations` | Trigger manual rotation |
| GET | `/api/v1/rotations` | Rotation history |
| GET | `/api/v1/rotations/{id}` | Rotation job detail |
| GET | `/api/v1/events` | SSE event stream |
| GET | `/metrics` | Prometheus metrics |
| GET | `/health` | Health check |

## Architecture

See [`docs/spec/architecture/README.md`](docs/spec/architecture/README.md) for the full design. Module map:

| Module | Responsibility |
| :--- | :--- |
| `config` | Env parsing, fail-fast |
| `domain` | Core types, errors |
| `api` | HTTP, JSON:API, middleware, SSE |
| `rotation` | Orchestration, search, retry, classify |
| `pool` | Burn list, candidate selection |
| `egress` | Provider interface + WARP/manual adapters |
| `storage` | SQLite connection, migrations |
| `observability` | Metrics, events, status |

## Business rules

See [`docs/spec/business-rules/README.md`](docs/spec/business-rules/README.md) for R1–R18. Key rules:

- **R5**: Only IP-blamed failures burn the IP (429, connection, TLS). Timeout burns only after backoff retries.
- **R13**: Candidate search continues until valid or max attempts.
- **R14**: No probe requests — validation is via retry of real user requests.
- **R16**: Timeout uses exponential backoff before burning.
- **R11**: No periodic rotation — IP stays active until burned.

## Development

See [`CONTRIBUTING.md`](CONTRIBUTING.md) for the workflow. Spec-first: edit [`api/openapi.yaml`](api/openapi.yaml)
before code.

## Troubleshooting

**WARP not rotating:** ensure `warp-cli` is on PATH and `warp-ctl status`
works. Check `WARP_ROTATE_COMMAND` in `.env`.

**Dashboard can't reach backend:** check `CORS_ALLOWED_ORIGINS` includes
`http://localhost:5173`. Check `VITE_API_BASE_URL` in `frontend/.env`.

**Burn list not auto-purging:** check `BURN_PURGE_INTERVAL_SECONDS` and the
`/metrics` endpoint for `rotator_burned_purged_total{source="ttl"}`.

**Rotation stuck in `searching`:** check `ROTATION_MAX_ATTEMPTS` and the
egress source. The dashboard shows live attempts via SSE.

## License

[MIT](LICENSE)
