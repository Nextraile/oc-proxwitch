# Deployment — Always Separate

| Aspect | Value |
| :--- | :--- |
| Backend port | `8787` |
| Frontend dev port | `5173` |
| Frontend production | Static build served by its own server |
| Dev communication | Vite proxy `/api` → `http://localhost:8787` (no CORS needed) |
| Production communication | Frontend `VITE_API_BASE_URL` → backend URL |
| CORS | Backend middleware, `CORS_ALLOWED_ORIGINS` comma-separated |
| No `embed.FS` | Frontend not bundled into Go binary |

## Compose deployment

Run from the repository root with `.env` copied from `.env.example`:

```bash
# Default: manual proxy file fallback (no WARP sidecar)
docker compose --env-file .env -f docker/docker-compose.yml up --build

# Optional WARP sidecar profile
docker compose --env-file .env -f docker/docker-compose.yml --profile warp up --build
```

The backend and frontend bind-mount repo-root `logs/` at `/app/logs`; the backend
writes `logs/backend/{api,gateway,rotation}.log` and the frontend writes
`logs/frontend.log`. Log files are append-only flat text with no rotation;
`.gitignore` ignores them except `.gitkeep` files. See
[Task 25 — Split flat logs](../tasks/task-25-split-logs.md).

## Optional WARP sidecar

The `warp` service is disabled by default and enabled with `--profile warp`.
It uses `zhengxiongzhao/warp-svc:latest-micro` (documented `:latest-micro` tag)
and exposes SOCKS5 on `warp:1080` inside the Compose network. It publishes the
SOCKS5 port only on host loopback: `127.0.0.1:${WARP_SOCKS_PORT:-1080}:1080`
(default `WARP_SOCKS_PORT=1080`). See
[Task 26 — WARP Docker integration](../tasks/task-26-warp-docker.md).

The service requires:

- `devices: ['/dev/net/tun']`
- `device_cgroup_rules: ['c 10:200 rwm']`
- `cap_add: [NET_ADMIN, MKNOD, AUDIT_WRITE]`
- `sysctls`: `net.ipv4.ip_forward=1`, `net.ipv4.conf.all.src_valid_mark=1`
- persistent volume `warp-data:/var/lib/cloudflare-warp`

It sets `BIND_PORT=1080`, `LOG_LEVEL=error`, `WARP_AUTO_RESTART=1`,
`WARP_MONITOR_INTERVAL=30`, and `restart: always`. `WARP_AUTO_RESTART` is
container self-healing, not IP rotation. `MicroWARP` is an alternative
lower-footprint image if `warp-svc` is too heavy; it is not configured by
default.

### Windows 11 note

`/dev/net/tun` must be available inside the Docker Linux VM. On Windows 11 use
Docker Desktop with the WSL2 backend and verify `/dev/net/tun` exists in the
Linux environment before enabling the `warp` profile. Without TUN support the
sidecar cannot create its tunnel; use the manual proxy fallback instead.

### Static proxy limitation

`WARP_PROXY_ADDR=socks5://warp:1080` selects static-proxy WARP mode. It does
not run `WARP_ROTATE_COMMAND` or check for an IP change. The sidecar provides a
single exit IP; after that IP is burned the same candidate is rejected by R2/R13
and rotation fails honestly. Restart the sidecar manually (`docker compose ...
restart warp`) if a new exit IP is needed. No periodic rotation is added (R11),
and the gateway performs no account-level fallback (R15).

If `WARP_PROXY_ADDR` is empty, `EGRESS_SOURCE=warp` uses the existing
`WARP_ROTATE_COMMAND` warp-cli/TUN mode instead. `make check-warp` reports
`warp-cli` availability on the host (`where` on Windows, `command -v` on Unix)
without failing when it is absent.

## Egress selection and fallback

`backend/entrypoint.sh` prepares `/app/logs/backend` and `/app/data` as root,
then selects the egress mode before dropping to `rotator` via `su-exec`:

1. Check `WARP_PROXY_ADDR` with a bounded TCP retry loop
   (`WARP_CHECK_RETRIES`, default 15, one second apart). If reachable, set
   `EGRESS_SOURCE=warp`.
2. Otherwise, if `MANUAL_PROXY_FILE` exists with at least one non-comment,
   non-empty line, set `EGRESS_SOURCE=manual` and print a warning.
3. Otherwise print a clear error and exit 1.

Fallback chain: WARP → manual proxy → clear error (W3). For Compose, the
backend mounts repo-root `data/` read-only at `/app/manual-data` and sets
`MANUAL_PROXY_FILE=/app/manual-data/proxies.txt`; on the host, the default is
`./data/proxies.txt`. `WARP_PROXY_ADDR` defaults to `socks5://warp:1080` in
Compose and `.env.example`. `OPENCODE_LIVE_PROXY` is an optional
`socks5://host:port` proxy for live verification tests, not the runtime egress
setting.

## Logging

Backend log files are `<LOG_DIR>/backend/{api,gateway,rotation}.log` with
`LOG_DIR=./logs` by default and `LOG_DIR=/app/logs` in Compose. `/v1/*` access
and gateway logs route to `gateway.log`, management/API logs to `api.log`, and
rotation/burn/purge/activation events to `rotation.log`; all use the same
human-readable append-only text format (L1–L3).
