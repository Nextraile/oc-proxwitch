# Task 26 — WARP Docker integration

**Depends on:** nothing
**References:** W1, W2, W3, D10

## Deliverables

- Update `docker/docker-compose.yml` with an optional `warp` service under `profiles: ["warp"]` using `zhengxiongzhao/warp-svc` (document `:latest-micro`), including:
  - `restart: always`, image-documented `sysctls` (`net.ipv4.ip_forward=1`, `net.ipv4.conf.all.src_valid_mark=1`), `device_cgroup_rules: ['c 10:200 rwm']`, `devices: ['/dev/net/tun']`, `cap_add` (`NET_ADMIN`, `MKNOD`, `AUDIT_WRITE`), `expose: ['1080']`, localhost port `127.0.0.1:${WARP_SOCKS_PORT:-1080}:1080`, `BIND_PORT: "1080"`, `LOG_LEVEL: error`, and persistent `warp-data:/var/lib/cloudflare-warp`;
  - backend keeps `rotator-data:/app/data` and adds read-only `../data:/app/manual-data:ro` with `MANUAL_PROXY_FILE=/app/manual-data/proxies.txt`;
  - `WARP_PROXY_ADDR=socks5://warp:1080` and `WARP_SOCKS_PORT=1080` defaults in `.env.example`.
- Add `backend/entrypoint.sh` auto-selection:
  - bounded TCP reachability check for `WARP_PROXY_ADDR`; if reachable set `EGRESS_SOURCE=warp`;
  - else if non-empty `MANUAL_PROXY_FILE` exists set `EGRESS_SOURCE=manual` with warning;
  - else print clear error and exit 1;
  - run as root, prepare `/app/logs/backend` and `/app/data`, then drop to `rotator` via `su-exec` and execute `/app/rotator`.
- Implement static WARP proxy mode with `warp.NewStaticProxy`: acquires through `ProxyDialer`, performs exit-IP lookup through proxy, returns a lease without `WARP_ROTATE_COMMAND` or IP-change check; same burned IP is rejected by R2/R13 and rotation fails honestly; no periodic rotation.
- Add Makefile `check-warp` target using `command -v` on Unix and `where` on `ifeq ($(OS),Windows_NT)`, printing found/not-found and always succeeding.
- Add config validation tests and `TestStaticProxyAcquireWithoutRotateCommand`; update `docs/spec/architecture/deployment.md` with sidecar profile, sysctls/restart, fallback chain, Windows 11 WSL2 `/dev/net/tun`, static single-IP limitation, and both Compose commands.

## Acceptance Criteria

- Fallback chain is WARP → manual proxy → clear error (W3); no periodic rotation is added.
- `sh -n backend/entrypoint.sh` exits 0.
- `docker compose --env-file .env -f docker/docker-compose.yml --profile warp config` exits 0 and includes warp sysctls/devices/profile/port.
- `make check-warp` exits 0 on host shell and prints `warp-cli` status.
- Manual smoke: reachable sidecar selects `EGRESS_SOURCE=warp`; with neither sidecar nor manual file, startup exits with a clear error.
- `make test` passes, including `TestStaticProxyAcquireWithoutRotateCommand` and config WARP validation tests.
- User verifies WARP sidecar on Windows 11 host as documented.
