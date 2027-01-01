# Task 26 — WARP Docker integration

**Depends on:** nothing
**References:** W1, W2, W3, D10

## Deliverables

- Update `docker/docker-compose.yml` with an optional `warp-rotating-proxy` service under `profiles: ["warp"]` using the locally built image `opencode-proxwitch/warp-rotating-proxy:v0.2.5` (`pull_policy: never`, `restart: unless-stopped`), including:
  - host loopback port `127.0.0.1:${WARP_PROXY_PORT:-40001}:40001` with fixed container port `40001`; internal SOCKS5 on `127.0.0.1:40000`, `WARP_PROXY_HOST=0.0.0.0`, `WARP_PROTOCOL=MASQUE`, shared `WARP_ROTATE_COOLDOWN`, optional `WARP_ROTATE_TOKEN`;
  - minimal privileges: `cap_add: [NET_ADMIN]`, `devices: ['/dev/net/tun:/dev/net/tun']`, persistent `warp-data:/var/lib/cloudflare-warp`; no old sysctls, device rules, `MKNOD`, or `AUDIT_WRITE`;
  - wrapper `/health` healthcheck (`python3`, interval 5s, retries 12, start 10s);
  - backend keeps `rotator-data:/app/data`, read-only `../data:/app/manual-data:ro` with `MANUAL_PROXY_FILE=/app/manual-data/proxies.txt`, fixed `WARP_PROXY_ADDR=http://warp-rotating-proxy:40001` and `WARP_ROTATE_URL=http://warp-rotating-proxy:40001/_rotate`; no backend `depends_on`;
  - `.env.example` defaults `WARP_PROXY_ADDR=http://warp-rotating-proxy:40001`, `WARP_PROXY_PORT=40001`, `WARP_ROTATE_URL=http://warp-rotating-proxy:40001/_rotate`, `WARP_ROTATE_MODE=control-api`, `WARP_ROTATE_COOLDOWN=15`, optional commented `WARP_ROTATE_TOKEN`; remove the old host SOCKS5 port variable.
- Implement `WARPControlProvider` in `backend/internal/egress/warp`: wrapper-local `/_status`, `/_rotate`, `/health` origin derivation; one attempt per `Acquire` with status readiness checks, optional bearer token, cooldown/IP-unchanged retryable errors, permanent `401`/`503` handling, exact rotate URL without `?force=1`; static mode fails fast after one lease with `static egress has a single IP; configure WARP_ROTATE_URL or use manual proxies`; no periodic rotation or account fallback (R11/R13/R14/R15).
- Add config validation for `WARP_ROTATE_MODE`, `WARP_PROXY_PORT`, `WARP_ROTATE_URL`, `WARP_ROTATE_COOLDOWN`, wrapper `http://` scheme in control-api mode, and legacy `socks5://warp:1080` rejection with migration guidance; preserve CLI/TUN precedence when `WARP_PROXY_ADDR` is empty.
- Add `backend/entrypoint.sh` auto-selection:
  - derive wrapper health URL from `WARP_ROTATE_URL`/`WARP_PROXY_ADDR`, poll with `WARP_CHECK_RETRIES` (default 30) using `wget` and require `status:ok` plus `warp_connected:true`; if healthy set `EGRESS_SOURCE=warp`;
  - else if non-empty `MANUAL_PROXY_FILE` exists set `EGRESS_SOURCE=manual` with warning naming health URL/`WARP_PROXY_ADDR`;
  - else print clear error listing `WARP_PROXY_ADDR`, health URL, `WARP_ROTATE_URL`, `MANUAL_PROXY_FILE`, and `make warp-build`/`--profile warp`, then exit 1;
  - run as root, prepare `/app/logs/backend` and `/app/data`, then drop to `rotator` via `su-exec` and execute `/app/rotator`.
- Add Makefile targets: `check-warp` (host `warp-cli` report), `warp-build` (clone pinned upstream tag `v0.2.5` at SHA `fe4bc26e32d0aa297b270015d0ffffd94669cf07` into ignored `.cache/`, verify SHA, build local image), `warp-status`, `warp-rotate` (optional Bearer `WARP_ROTATE_TOKEN`) against host `WARP_PROXY_PORT`.
- Update tests (`TestControlProvider*`, `TestStaticProxyAcquireWithoutRotateCommand`, `TestStaticProxyFirstFailureDoesNotLockout_R13`, config mode/default tests) and `docs/spec/architecture/deployment.md` with wrapper build/ports/privileges, control schema, cooldown/token, mode precedence, legacy rejection, fallback/retry, Windows 11 WSL2 `/dev/net/tun`, health, and Make targets.

## Acceptance Criteria

- Fallback chain is wrapper → manual proxy → clear error (W3); no periodic rotation, account fallback, or standalone upstream probe is added (R11/R14/R15).
- `sh -n backend/entrypoint.sh` exits 0; healthy response sets `EGRESS_SOURCE=warp`, unhealthy/missing falls back or exits with clear error.
- `docker compose --env-file .env -f docker/docker-compose.yml --profile warp config` exits 0 with wrapper profile/image/ports/caps/devices/volume/healthcheck and no forbidden old privileges.
- `make warp-build` builds `opencode-proxwitch/warp-rotating-proxy:v0.2.5` locally after SHA check; `warp-status`/`warp-rotate` target host `WARP_PROXY_PORT` and fixed container `40001`.
- `make check-warp` exits 0 on host shell and prints `warp-cli` status.
- Static mode fails fast on second `Acquire` with the exact single-IP error; failed first attempt does not lock out; control provider honors wrapper schema and R13 retryable cooldown/unchanged-IP errors.
- `make test`, `make lint`, `make lint-spec`, `make check-docs`, and `make build` pass.
- User verifies wrapper on Windows 11 host with WSL2 `/dev/net/tun` and records live results; not fabricated here.
