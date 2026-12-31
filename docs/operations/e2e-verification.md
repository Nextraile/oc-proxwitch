# End-to-End Verification Procedure

Procedure for verifying the functional gateway with a real egress proxy and a
real upstream request. It assumes no source changes; use it after cloning the
repository or deploying the Compose stack.

Related references:
- [Deployment](../spec/architecture/deployment.md)
- [Upstream contract](../spec/architecture/upstream-contract.md)
- [Task 28 — E2E verification](../spec/tasks/task-28-e2e-verification.md)
- [Task 27 — Live verification](../spec/tasks/task-27-live-verification.md)
- [`.env.example`](../../.env.example)

## Prerequisites

- Repository checkout and `.env` copied from `.env.example`.
- Docker and Docker Compose for the Compose path, or a running backend for a
  local path.
- A real egress source: a reachable proxy/SOCKS5 endpoint or a reachable WARP
  sidecar. **Never** use TEST-NET/documentation addresses or fabricated
  proxies for verification.
- Proxy reachability and exit-IP check (run on the host):

```bash
curl -x <proxy> https://api.ipify.org
```

For a SOCKS5 proxy, include the scheme explicitly, for example:

```bash
curl -x socks5h://127.0.0.1:1080 https://api.ipify.org
```

Expect a real public IP from the proxy; a timeout or error means fix the proxy
before continuing. The optional host `warp-cli` mode can be checked with:

```bash
make check-warp
```

This command only reports whether `warp-cli` is found and does not fail when
it is absent.

## Setup

1. Clone the repository and create `.env` from the example:

   ```bash
   cp .env.example .env
   ```

   Ensure `OPENCODE_UPSTREAM_URL` is set to the intended upstream base URL
   (the `.env.example` value is the starting point).

2. For the manual/fallback path, create the proxy list used by Compose:

   ```bash
   mkdir -p data
   printf '%s\n' 'socks5://user:pass@real-proxy-host:1080' > data/proxies.txt
   ```

   Use one real `http://host:port` or `socks5://host:port` per line; comments
   and blank lines are ignored. Repo-root `data/` is mounted read-only at
   `/app/manual-data` and Compose sets
   `MANUAL_PROXY_FILE=/app/manual-data/proxies.txt`. For a local non-Compose
   run, the host default is `./data/proxies.txt`.

3. Start the stack. Default mode (manual proxy fallback, no WARP sidecar):

   ```bash
   docker compose --env-file .env -f docker/docker-compose.yml up --build
   ```

   Optional WARP sidecar mode:

   ```bash
   docker compose --env-file .env -f docker/docker-compose.yml --profile warp up --build
   ```

   The WARP sidecar requires `/dev/net/tun` and the capabilities in the
   Compose service. On Windows 11 use Docker Desktop with the WSL2 backend and
   verify `/dev/net/tun` is available; otherwise use the manual proxy path.
   See [Deployment](../spec/architecture/deployment.md) for the sidecar
   capabilities, sysctls, Windows note, and fallback selection details.

4. Wait for the backend health check:

   ```bash
   curl -sS "http://localhost:${ROTATOR_PORT:-8787}/health"
   ```

## Startup and active IP

Startup fires one asynchronous rotation before serving; no manual
`POST /api/v1/rotations` is required. Check the active IP:

```bash
curl -sS "http://localhost:${ROTATOR_PORT:-8787}/api/v1/status"
```

Verify `active-ip` is non-null. While startup rotation is still in progress it
may be `null`; wait and check again, and inspect `logs/backend/rotation.log`
and the container/entrypoint logs. A request arriving before the first lease
is ready waits up to `ROTATION_WAIT_MAX_MS` and may receive `503` with
`retry-after`.

Compose logs are available under repo-root `logs/`:

- `logs/backend/api.log`
- `logs/backend/gateway.log`
- `logs/backend/rotation.log`
- `logs/frontend.log`

These flat files are append-only and ignored by git except `.gitkeep` files.

## Real chat request

Send one real request through the gateway. Include an explicit model in the
client body:

```bash
curl -sS -i -X POST \
  "http://localhost:${ROTATOR_PORT:-8787}/v1/chat/completions" \
  -H 'Content-Type: application/json' \
  -d '{"model":"big-pickle","messages":[{"role":"user","content":"Reply with OK"}],"stream":false}'
```

The gateway does not rewrite the client request body and does not substitute
the default model into it. `OPENCODE_DEFAULT_MODEL` is only a probe fallback;
the explicit `"model":"big-pickle"` remains in the forwarded request. Use the
same explicit model for `/v1/messages` verification.

Optional model-list request:

```bash
curl -sS -i "http://localhost:${ROTATOR_PORT:-8787}/v1/models"
```

The expected OpenAI-shaped response is `{"data":[{"id": ...}]}`. If the live
response has a different shape, record the gap without transforming it and
note it in the live-verification section of
[`upstream-contract.md`](../spec/architecture/upstream-contract.md#live-verification).

## Interpreting results

| Result | Meaning | Action |
| :--- | :--- | :--- |
| `200` | End-to-end request reached upstream through the gateway and succeeded. | Pass; record status and response. |
| `429` | Upstream rejected the request (quota/free limit); the gateway classifies it as quota and applies its rotation rules. | Stop and report the exact status/body; do not claim pass. |
| `403` | Upstream/edge rejected the request (for example fingerprint/policy rejection); non-`429` errors are passed through without burning the IP. | Stop and report; do not claim pass. |
| `5xx` | Upstream outage or failure; the gateway passes it through without burning the IP. | Stop and report; retry after the upstream recovers. Do not burn the IP for this. |
| `503` | Gateway has no ready lease, rotation wait timed out, or retry budget was exhausted (check `retry-after`). | Check `/api/v1/status`, egress reachability, and `rotation.log`; report. |

## WARP sidecar, fallback, and live test

Check sidecar health from the host:

```bash
docker compose --env-file .env -f docker/docker-compose.yml --profile warp ps
nc -z 127.0.0.1 "${WARP_SOCKS_PORT:-1080}"
```

The backend entrypoint performs a bounded TCP check of `WARP_PROXY_ADDR`
(default `socks5://warp:1080`) with retries. The selection chain is:

1. WARP reachable → `EGRESS_SOURCE=warp`.
2. Otherwise `MANUAL_PROXY_FILE` exists with a non-comment, non-empty line →
   `EGRESS_SOURCE=manual` with a warning.
3. Otherwise the entrypoint prints a clear error and exits `1`.

With the WARP sidecar, `WARP_PROXY_ADDR` selects static-proxy mode: one exit IP
is reused and the sidecar does not provide automatic rotation. After that IP
is burned, the same candidate is rejected by R2/R13 and rotation fails
honestly. Restart the sidecar manually if a new exit IP is needed; no periodic
or background IP rotation is added (R11). A reachable sidecar is not proof of
automatic rotation; follow the status table above.

Run the live verification test from the repository root (it needs a real
SOCKS5 proxy and `OPENCODE_UPSTREAM_URL` in the environment):

```bash
cd backend && OPENCODE_LIVE_PROXY=socks5://127.0.0.1:${WARP_SOCKS_PORT:-1080} go test -tags live ./...
```

When running from inside the Compose network, the sidecar address is
`socks5://warp:1080`:

```bash
cd backend && OPENCODE_LIVE_PROXY=socks5://warp:1080 go test -tags live ./...
```

The test only accepts `socks5://host:port`, skips honestly when the proxy is
unset or unreachable, sends one request each to `/v1/chat/completions`,
`/v1/messages`, and `/v1/models`, and records actual statuses without
fabricating results. Record observed results or the explicit not-run reason in
[`upstream-contract.md`](../spec/architecture/upstream-contract.md#live-verification),
including the `/v1/models` shape check and any gap.

## Checklist

| Done | Check | Expected |
| :--- | :--- | :--- |
| [ ] | Real proxy or reachable WARP sidecar confirmed; not TEST-NET. | `curl -x <proxy> https://api.ipify.org` returns a public IP. |
| [ ] | `.env` created and `OPENCODE_UPSTREAM_URL` set. | Config loads without missing required URL. |
| [ ] | Manual proxies at repo-root `data/proxies.txt` or WARP `--profile warp` selected. | Compose sees `/app/manual-data/proxies.txt` or WARP is reachable. |
| [ ] | Stack started and `/health` responds. | Backend is listening and healthy. |
| [ ] | `/api/v1/status` checked. | `active-ip` is non-null after startup rotation; no manual rotation POST needed. |
| [ ] | Chat request sent with explicit `"model":"big-pickle"`. | Status interpreted with the table above; body was not rewritten. |
| [ ] | Logs present under `logs/backend/` and `logs/frontend.log`. | Expected module entries exist; no log files staged by git. |
| [ ] | Live test run or explicitly skipped. | Actual statuses and `/v1/models` shape/gap recorded in `upstream-contract.md`, or explicit not-run reason. |
| [ ] | Result recorded honestly. | Pass only for `200`; report `429`, `403`, `5xx`, or gaps without inventing data. |
