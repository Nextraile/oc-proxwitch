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
- A real egress source: a reachable proxy/SOCKS5 endpoint or a reachable
  WARP rotating wrapper (`warp-rotating-proxy`). **Never** use
  TEST-NET/documentation addresses or fabricated proxies for verification.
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

3. Start the stack. Default mode (manual proxy fallback, no WARP wrapper):

   ```bash
   docker compose --env-file .env -f docker/docker-compose.yml up --build
   ```

   Optional rotating WARP wrapper mode (build the local image first):

   ```bash
   make warp-build
   docker compose --env-file .env -f docker/docker-compose.yml --profile warp up
   ```

   The wrapper image is `opencode-proxwitch/warp-rotating-proxy:v0.2.5`
   (`pull_policy: never`) built from pinned tag `v0.2.5` with fixed container
   port `40001` (host loopback `${WARP_PROXY_PORT:-40001}`). It requires
   `/dev/net/tun` and `NET_ADMIN`. On Windows 11 use Docker Desktop with the
   WSL2 backend and verify `/dev/net/tun` is available; otherwise use the manual
   proxy path. See [Deployment](../spec/architecture/deployment.md) for ports,
   health, mode precedence, and fallback details.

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

## Operational endpoints and dashboard

Check the local operational endpoints after a lease is active:

```bash
curl -sS -i "http://localhost:${ROTATOR_PORT:-8787}/health/egress"
curl -sS -i "http://localhost:${ROTATOR_PORT:-8787}/health/ready"
curl -sS "http://localhost:${ROTATOR_PORT:-8787}/usage"
```

- `/health/egress` returns 200 with `status:"ok"` when a lease is active and the
  provider is healthy, 503 `degraded` otherwise. Fields: `active_ip`,
  `egress_source`, `lease_age_seconds`, `direct_egress`. Provider health uses
  wrapper-local `/_status` or manual proxy-file/TCP checks only (no OpenCode
  probe; R14).
- `/health/ready` returns 200 only when a lease is active, egress is not direct,
  the provider is healthy, and trace verification is disabled or cached
  `TraceChecked && TraceVerified` is true; otherwise 503. With
  `WARP_VERIFY_TRACE=true`, readiness stays 503 until a successful trace
  verification is cached; handlers never call Cloudflare or OpenCode. See
  [deployment](../spec/architecture/deployment.md#operational-endpoints-and-behavior).
- `/usage` returns 200 operational JSON (`window_seconds`, `generated_at`,
  `today`, `by_model`, `recent` with `tokens_per_second`). After the chat request
  above, confirm request/token totals update; missing usage is debug-logged only
  and never fails a request.
- Open the dashboard (`FRONTEND_PORT`, default `5173`); it updates without manual
  refresh. SSE drives live rotation/IP events while the sync controller refreshes
  status/burn/rotations in the background every 15s with SSE open (5s fallback)
  and resyncs all stores on reconnect (D07); diagnostics polls `/health/egress`,
  `/health/ready`, and `/api/v1/status` every 5s and usage polls `/usage` every
  5s while visible. Host IP comes from `window.location.hostname`, egress IP from
  `/health/egress.active_ip`, `searching` from `/api/v1/status`, with source,
  lease age, tunnel state, and a red alert when `direct_egress` is true. A 503 or
  degraded health response renders quietly without console errors; a non-OK
  `/usage` renders an inline error. Verify:
  - rotate/purge actions and backend changes update panels without page reload;
  - a hidden tab pauses polling, stops/cancels usage, and keeps SSE open; returning
    visible resyncs and restarts polls;
  - an SSE disconnect/reconnect (or stale heartbeat over 75s) reconnects,
    resyncs, and shows connection state without stale or blank panels;
  - no panel requires manual browser refresh.
- Model discovery: with `MODEL_DISCOVERY_ENABLED=true` (default) and a populated
  cache, `/v1/models` serves the cached OpenAI list and `/v1/models/{id}` serves
  cached hits; a cache miss, disabled discovery, empty cache, or fetch failure
  falls through to upstream pass-through. Cache semantics are defined in the
  [upstream contract](../spec/architecture/upstream-contract.md#model-list);
  do not fabricate model-list results here.
- Experimental recycle: keep `AUTO_RECYCLE_ENABLED=false` for verification.
  Machine-id regeneration and the recycle mechanism are unverified; if enabled
  locally for a smoke, `.recycle_requested` appears beside `ROTATOR_DB_PATH`
  only after the threshold and idle, and `make recycle-check` inspects/removes it
  (see [deployment](../spec/architecture/deployment.md#operational-endpoints-and-behavior)).

## Interpreting results

| Result | Meaning | Action |
| :--- | :--- | :--- |
| `200` | End-to-end request reached upstream through the gateway and succeeded. | Pass; record status and response. |
| `429` | Upstream rejected the request (quota/free limit); the gateway classifies it as quota and applies its rotation rules. | Stop and report the exact status/body; do not claim pass. |
| `403` | Upstream/edge rejected the request (for example fingerprint/policy rejection); non-`429` errors are passed through without burning the IP. | Stop and report; do not claim pass. |
| `5xx` | Upstream outage or failure; the gateway passes it through without burning the IP. | Stop and report; retry after the upstream recovers. Do not burn the IP for this. |
| `503` | Gateway has no ready lease, rotation wait timed out, or retry budget was exhausted (check `retry-after`). | Check `/api/v1/status`, egress reachability, and `rotation.log`; report. |

## WARP wrapper, fallback, and live test

The wrapper publishes fixed container port `40001` (internal SOCKS5 stays on
`127.0.0.1:40000` inside the container) to host loopback
`127.0.0.1:${WARP_PROXY_PORT:-40001}`. Check health, status, and rotation from
the host:

```bash
docker compose --env-file .env -f docker/docker-compose.yml --profile warp ps
curl -fsS "http://127.0.0.1:${WARP_PROXY_PORT:-40001}/health"
make warp-status
make warp-rotate
```

`make warp-status` calls `/_status`; `make warp-rotate` POSTs `/_rotate`
(adding `Authorization: Bearer $WARP_ROTATE_TOKEN` only when set). The backend
uses wrapper endpoints `/_status`, `/_rotate`, and `/health` only; there is no
upstream probe and no periodic rotation.

The entrypoint polls the wrapper health URL derived from `WARP_ROTATE_URL`
(or `WARP_PROXY_ADDR`) with `WARP_CHECK_RETRIES` (default 30, one second apart)
and requires `warp_connected:true`. Selection chain:

1. Wrapper healthy → `EGRESS_SOURCE=warp`.
2. Otherwise `MANUAL_PROXY_FILE` exists with a non-comment, non-empty line →
   `EGRESS_SOURCE=manual` with a warning.
3. Otherwise the entrypoint prints a clear error and exits `1`.

`WARP_ROTATE_MODE=control-api` (default) uses the wrapper when
`WARP_PROXY_ADDR` is `http://...`; legacy `socks5://warp:1080` is rejected with
migration guidance. `WARP_ROTATE_MODE=static` keeps a single exit IP and fails
fast after the first lease with
`static egress has a single IP; configure WARP_ROTATE_URL or use manual proxies`;
after a burn, rotation fails honestly (no periodic rotation, R11). A reachable
wrapper is not proof of automatic rotation; follow `/api/v1/status` above.

Run the live verification test from the repository root (it needs a real proxy
and `OPENCODE_UPSTREAM_URL` in the environment):

```bash
# Wrapper HTTP CONNECT proxy
cd backend && OPENCODE_LIVE_PROXY=http://127.0.0.1:${WARP_PROXY_PORT:-40001} go test -tags live ./...

# Manual SOCKS5 proxy
cd backend && OPENCODE_LIVE_PROXY=socks5://127.0.0.1:1080 go test -tags live ./...
```

The test accepts `http://host:port` (wrapper HTTP CONNECT) or
`socks5://host:port`, skips honestly when the proxy is unset or unreachable,
sends one request each to `/v1/chat/completions`, `/v1/messages`, and
`/v1/models`, and records actual statuses without fabricating results. Record
observed results or the explicit not-run reason in
[`upstream-contract.md`](../spec/architecture/upstream-contract.md#live-verification),
including the `/v1/models` shape check and any gap.

## Checklist

| Done | Check | Expected |
| :--- | :--- | :--- |
| [ ] | Real proxy or reachable WARP wrapper confirmed; not TEST-NET. | `curl -x <proxy> https://api.ipify.org` returns a public IP. |
| [ ] | `.env` created and `OPENCODE_UPSTREAM_URL` set. | Config loads without missing required URL. |
| [ ] | Manual proxies at repo-root `data/proxies.txt` or wrapper built via `make warp-build` and `--profile warp` selected. | Compose sees `/app/manual-data/proxies.txt` or wrapper `/health` returns `status:ok`, `warp_connected:true`. |
| [ ] | `make warp-status` and (optional) `make warp-rotate` checked on host `WARP_PROXY_PORT`. | `/_status` shows connected and non-null `egress_ip`; rotation reports `ok` or cooldown. |
| [ ] | Stack started and `/health` responds. | Backend is listening and healthy. |
| [ ] | `/api/v1/status` checked. | `active-ip` is non-null after startup rotation; no manual rotation POST needed. |
| [ ] | Static mode (`WARP_ROTATE_MODE=static`) fail-fast understood. | Second acquisition fails with the documented single-IP error; no periodic rotation. |
| [ ] | Chat request sent with explicit `"model":"big-pickle"`. | Status interpreted with the table above; body was not rewritten. |
| [ ] | Logs present under `logs/backend/` and `logs/frontend.log`. | Expected module entries exist; no log files staged by git. |
| [ ] | `/health/egress` and `/health/ready` checked. | `/health/egress` 200 `ok` with `active_ip`/source/age; `/health/ready` 200 only when non-direct/healthy/trace satisfied; 503 understood as degraded. |
| [ ] | `/usage` checked after a real request. | 200 JSON with `today`, `by_model`, and `recent.tokens_per_second`; totals update without failing requests. |
| [ ] | Dashboard Diagnostics and Usage panels checked. | Host vs egress IP differ, direct-egress alert renders, 503 degrades quietly, usage totals and recent tok/s show. |
| [ ] | Model discovery behavior checked or disabled explained. | Cached `/v1/models`/`/v1/models/{id}` when enabled and populated; pass-through on cache miss/empty/error/disabled per `upstream-contract.md`. |
| [ ] | Recycle kept disabled or `make recycle-check` understood. | No machine-id regeneration claimed; flag absent unless enabled and threshold+idle reached. |
| [ ] | Live test run or explicitly skipped. | Actual statuses and `/v1/models` shape/gap recorded in `upstream-contract.md`, or explicit not-run reason. |
| [ ] | Result recorded honestly. | Pass only for `200`; report `429`, `403`, `5xx`, or gaps without inventing data. |
