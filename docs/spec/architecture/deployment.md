# Deployment — Always Separate

| Aspect | Value |
| :--- | :--- |
| Backend port | `8787` |
| Frontend dev port | `5173` |
| Frontend production | Static build served by its own server |
| Dev communication | Vite proxy `/api`, `/health`, `/usage` → `http://localhost:8787` (no CORS needed) |
| Production communication | Frontend `VITE_API_BASE_URL` → backend URL |
| CORS | Backend middleware, `CORS_ALLOWED_ORIGINS` comma-separated |
| No `embed.FS` | Frontend not bundled into Go binary |

## Compose deployment

Run from the repository root. Compose loads `.env.example` and an optional
`.env`; copy `.env` from `.env.example` when using `--env-file .env` below
(omit the flag when `.env` does not exist):

```bash
# Default: manual proxy file fallback (no WARP wrapper container)
docker compose --env-file .env -f docker/docker-compose.yml up --build

# Optional rotating WARP wrapper profile (build local image first)
make warp-build
docker compose --env-file .env -f docker/docker-compose.yml --profile warp up
```

The backend and frontend bind-mount repo-root `logs/` at `/app/logs`; the backend
writes `logs/backend/{api,gateway,rotation}.log` and the frontend writes
`logs/frontend.log`. Log files are append-only flat text with no rotation;
`.gitignore` ignores them except `.gitkeep` files. See
[Task 25 — Split flat logs](../tasks/task-25-split-logs.md).

## Optional WARP rotating wrapper

The `warp-rotating-proxy` service is disabled by default and enabled with
`--profile warp`. It uses the local image
`opencode-proxwitch/warp-rotating-proxy:v0.2.5` (`pull_policy: never`,
`restart: unless-stopped`) built from upstream tag `v0.2.5` pinned at commit
`fe4bc26e32d0aa297b270015d0ffffd94669cf07` in
`.cache/warp-rotating-proxy-v0.2.5`. See
[Task 26 — WARP Docker integration](../tasks/task-26-warp-docker.md).

- Compose maps host loopback `${WARP_PROXY_PORT:-40001}` (`WARP_PROXY_PORT=40001`
  default, validated `1..65535`) to fixed container port `40001`; the wrapper
  always listens on `40001` and serves internal SOCKS5 on `127.0.0.1:40000`.
- Wrapper env: `WARP_PROXY_HOST=0.0.0.0`, `WARP_PROXY_PORT=40001`,
  internal SOCKS5 listener on `127.0.0.1:40000` (not host-published),
  `WARP_PROTOCOL=MASQUE`, `WARP_ROTATE_COOLDOWN=${WARP_ROTATE_COOLDOWN:-15}`,
  `WARP_ROTATE_TOKEN=${WARP_ROTATE_TOKEN:-}`.
- Minimal privileges: `cap_add: [NET_ADMIN]`, device `/dev/net/tun`, persistent
  volume `warp-data:/var/lib/cloudflare-warp`; no `sysctls`,
  `device_cgroup_rules`, `MKNOD`, or `AUDIT_WRITE`.
- Healthcheck: `python3` GET `http://127.0.0.1:40001/health`, interval `5s`,
  retries `12`, start period `10s`.
- Backend uses fixed targets `WARP_PROXY_ADDR=http://warp-rotating-proxy:40001`
  and `WARP_ROTATE_URL=http://warp-rotating-proxy:40001/_rotate`; there is no
  backend `depends_on` so manual fallback works when the profile is absent.

### Control API contract

The wrapper is the egress source, not an upstream; its control API is
wrapper-local (R14). The backend provider performs one attempt per `Acquire`
with no internal retry loop:

| Endpoint | Request | Response and handling |
| :--- | :--- | :--- |
| `/_status` (derived from `WARP_ROTATE_URL` origin) | `GET` | `200` JSON with `warp_connected`, `rotating`, `egress_ip` (`null` when down), plus wrapper fields `socks_upstream`, `protocol`, `prefix64`, `bad_prefixes_count`. Requires `warp_connected:true`, `rotating:false`, non-empty `egress_ip`; not ready is retryable after `1s`; non-`200` or invalid JSON is permanent. |
| `/_rotate` (exact `WARP_ROTATE_URL`, no `?force=1`) | `POST`, optional `Authorization: Bearer <WARP_ROTATE_TOKEN>`, no body | `200`/`503` JSON `ok`, `rotated`, `cooldown`, `old_ip`, `new_ip`. `401` is permanent and names `WARP_ROTATE_TOKEN`. `cooldown:true` is retryable `ErrCooldown` after `WARP_ROTATE_COOLDOWN` (default `15s`) without burning. `503`/`ok:false`/`cooldown:false` is permanent. `200`/`ok:true`/`cooldown:false` verifies via `/_status`; unchanged IP is retryable `ErrIPUnchanged` after the cooldown; changed IP returns the proxy lease. |
| `/health` | `GET` | Wrapper health (`status`, `warp_connected`); used by Compose healthcheck and entrypoint only. |

Cooldown is shared through `WARP_ROTATE_COOLDOWN`; `WARP_ROTATE_TOKEN` is
optional and empty by default (no auth header sent when empty). Wrapper
control requests use a 60s HTTP timeout, provider health checks are bounded at
2s, and trace verification uses a 10s timeout. No standalone upstream probe
and no periodic rotation are added (R11, R14), and the gateway performs no
account-level fallback (R15). Retries are bounded by R13.

### Modes and precedence

`EGRESS_SOURCE=warp` selects among three paths:

1. `WARP_ROTATE_MODE=static` requires non-empty `WARP_PROXY_ADDR` (existing
   `http://` or `socks5://` proxy validation) and uses `warp.NewStaticProxy`.
   The first successful `Acquire` returns the lease; every later `Acquire` fails
   fast with `static egress has a single IP; configure WARP_ROTATE_URL or use
   manual proxies`. A failed first attempt does not lock out retries. No
   periodic rotation (R11); burned IPs are rejected by R2/R13 and rotation fails
   honestly.
2. `WARP_ROTATE_MODE=control-api` (default) with non-empty `WARP_PROXY_ADDR`
   requires an `http://` proxy URL and uses `WARPControlProvider`. Legacy
   `WARP_PROXY_ADDR=socks5://warp:1080` is rejected with migration guidance:
   use `http://warp-rotating-proxy:40001`, leave empty for CLI/TUN, or use
   `EGRESS_SOURCE=manual`.
3. `WARP_ROTATE_MODE=control-api` with empty `WARP_PROXY_ADDR` keeps host
   `WARP_ROTATE_COMMAND` warp-cli/TUN mode; `WARP_ROTATE_COMMAND` is then
   required. CLI/TUN requires explicit `EGRESS_MODE=tun`; the default
   `EGRESS_MODE=proxy` fails closed rather than sending direct egress.

`make check-warp` reports host `warp-cli` availability (`where` on Windows,
`command -v` on Unix) without failing when absent.

### Windows 11 note

`/dev/net/tun` must exist inside the Docker Linux VM. On Windows 11 use Docker
Desktop with the WSL2 backend and verify `/dev/net/tun` before enabling the
`warp` profile; without TUN the wrapper cannot create its tunnel, so use manual
proxies.

## Egress selection and fallback

`backend/entrypoint.sh` prepares `/app/logs/backend` and `/app/data` as root,
then selects the egress mode before dropping to `rotator` via `su-exec`:

1. Derive wrapper health from `WARP_ROTATE_URL` (`.../_rotate` → `.../health`)
   or an `http://` `WARP_PROXY_ADDR`; poll with `WARP_CHECK_RETRIES` (default
   30, one second apart) using `wget` and require both `"status":"ok"` and
   `"warp_connected":true`. If healthy, set `EGRESS_SOURCE=warp`.
2. Otherwise, if `MANUAL_PROXY_FILE` exists with at least one non-comment,
   non-empty line, set `EGRESS_SOURCE=manual` and print a warning naming the
   health URL and `WARP_PROXY_ADDR`.
3. Otherwise print a clear error listing `WARP_PROXY_ADDR`, health URL,
   `WARP_ROTATE_URL`, `MANUAL_PROXY_FILE`, and `make warp-build`/`--profile
   warp`, then exit 1.

Fallback chain: wrapper → manual proxy → clear error (W3). For Compose, the
backend mounts repo-root `data/` read-only at `/app/manual-data` and sets
`MANUAL_PROXY_FILE=/app/manual-data/proxies.txt`; on the host, the default is
`./data/proxies.txt`. Go config keeps `WARP_PROXY_ADDR` default empty to
preserve CLI/TUN precedence; `.env.example` and Compose set the wrapper URL.
`OPENCODE_LIVE_PROXY` is an optional `http://host:port` (wrapper) or
`socks5://host:port` proxy for live verification tests, not the runtime egress
setting.

### Wrapper Make targets

- `make warp-build` clones the pinned tag into `.cache/`, verifies the commit
  SHA, and builds `opencode-proxwitch/warp-rotating-proxy:v0.2.5` locally.
- `make warp-status` calls `http://127.0.0.1:${WARP_PROXY_PORT:-40001}/_status`.
- `make warp-rotate` POSTs `/_rotate` to the same host port, adding
  `Authorization: Bearer` only when `WARP_ROTATE_TOKEN` is set.

## Operational endpoints and behavior

Operational endpoints are mounted on the outer mux outside the OpenAPI
validator and are not JSON:API resources or `api/openapi.yaml` changes.

- `GET /health/egress` — 200 when a lease is active and the egress provider is
  healthy, 503 otherwise. JSON: `status` (`ok|degraded`), `active_ip`,
  `egress_source`, `lease_age_seconds`, `direct_egress`. Provider health uses
  wrapper-local `/_status` or manual proxy-file/TCP checks only, bounded at 2s
  (no OpenCode probe; R14).
- `GET /health/ready` — 200 when a lease is active, egress is not direct, the
  provider is healthy, and (`WARP_VERIFY_TRACE=false` default or cached
  `TraceChecked && TraceVerified`). 503 otherwise. JSON: `status`, `tunnel`,
  `direct_egress`, `egress_source`. Reads cached trace fields only and never
  calls Cloudflare or OpenCode.
- `GET /usage` — 200 operational token usage JSON (`window_seconds`,
  `generated_at`, `today`, `by_model`, `recent` with `tokens_per_second`).
  Best-effort usage from non-stream and stream responses; missing usage is
  debug-logged, never a request failure. Prometheus counters/histograms are at
  `/metrics`.

### Task 30–38 operational behavior

- **Stream safety (T30):** an active SSE stream delays triggered rotations and
  burns up to `ROTATION_WAIT_MAX_MS`; timeout returns without job insert,
  event, or burn. A mid-stream failure releases the stream before burn and
  rotation.
- **Fail-closed egress (T31):** `EGRESS_MODE=proxy` with no lease dialer
  returns 502 `no outbound proxy configured; refusing direct egress`, no burn,
  and logs `endpoint`/`lease_source`. `EGRESS_MODE=tun` is explicit for CLI/TUN.
- **Trace verification (T34):** `WARP_VERIFY_TRACE=true` enables the opt-in
  rotation-time Cloudflare `cdn-cgi/trace` exception (R14) after wrapper
  rotation; details are in the [upstream contract](./upstream-contract.md#trace-verification-r14-exception).
- **Failure cooldown (T35/R22):** configurable with
  `ROTATE_ON_FAILURE_COOLDOWN` (default `300`); gateway requests during cooldown
  use the current lease when available or return 503, manual rotation requests
  return 409 `rotation_conflict`, and nothing is burned.
- **Model discovery (T36):** periodic cache population of `model_catalog`;
  contract, cache serving, `/v1/models/{id}` cache-miss pass-through, and
  disable/empty fallbacks are in the [upstream contract](./upstream-contract.md#model-list).
- **Diagnostics/usage panels (T33/T37):** dashboard polls `/health/egress`,
  `/health/ready`, and `/api/v1/status` every 5s and refreshes on SSE
  `ip.activated`; host IP comes from `window.location.hostname`, egress IP from
  `/health/egress.active_ip`, and `searching` from `/api/v1/status`. Health
  endpoints may return 503 and render degraded state quietly. Usage panel polls
  `/usage` every 5s; non-OK renders an inline error without console errors.
- **Experimental recycle (T38):** `AUTO_RECYCLE_ENABLED=false` by default.
  When enabled, after `AUTO_RECYCLE_THRESHOLD` successful rotations and while
  idle (no streams/in-flight/rotation), the backend writes
  `.recycle_requested` beside `ROTATOR_DB_PATH` (`backend/data/` under `make
  dev-backend`/direct `go run`, `/app/data/` in Compose) and exits cleanly;
  `AUTO_RECYCLE_COMMAND`, if set, runs first. The standard image has no Docker
  CLI/socket, so in-container Compose commands are not expected to work;
  `make recycle-check` loads repo-root `.env` with the same precedence as
  `make dev-backend` (existing environment wins), resolves the local flag path
  from `backend/` using `${ROTATOR_DB_PATH:-./data/rotator.db}`, or checks/removes
  `/app/data/.recycle_requested` in Compose (`docker compose exec -T backend
  sh -c 'test -f /app/data/.recycle_requested'`, or `docker compose run --rm
  --no-deps --entrypoint sh backend -c ...` when exited) and restarts/starts
  the backend. Machine-id regeneration by the wrapper image and the whole
  mechanism are experimental/unverified; keep it disabled.

## Logging

Backend log files are `<LOG_DIR>/backend/{api,gateway,rotation}.log` with
`LOG_DIR=./logs` by default and `LOG_DIR=/app/logs` in Compose. `/v1/*` access
and gateway logs route to `gateway.log`, management/API logs to `api.log`, and
rotation/burn/purge/activation events to `rotation.log`; all use the same
human-readable append-only text format (L1–L3).
