# Upstream Contract

This document records the upstream contract; it is not a business rule (see [`../business-rules/README.md`](../business-rules/README.md)).

## Upstream Endpoints and Environment

| Variable | Default |
| :--- | :--- |
| `OPENCODE_UPSTREAM_URL` | **required**, no config fallback; example `https://opencode.ai/inference/openai/v1` |
| `OPENCODE_ANTHROPIC_URL` | `https://opencode.ai/inference/anthropic/v1/messages` |
| `OPENCODE_MODELS_URL` | `https://opencode.ai/inference/v1/models` |
| `OPENCODE_API_KEY` | `public` |
| `OPENCODE_CLIENT_VERSION` | `2.6.7`; env override wins over request headers (`x-opencode-version`, `User-Agent`); D2 |
| `OPENCODE_DEFAULT_MODEL` | `big-pickle`; probe fallback only, client request bodies are not rewritten; D5/R20 |
| `GATEWAY_UPSTREAM_TIMEOUT_MS` | `120000`; non-streaming upstream timeout; streaming uses internal `defaultStreamTimeout` (`600` seconds, not an env var) |

See [Live verification](#live-verification) for the `-tags live` procedure and recorded result status.

### Exposed Paths

| Exposed path | Method | Upstream target |
| :--- | :--- | :--- |
| `/v1/chat/completions` | `POST` | `{OPENCODE_UPSTREAM_URL}/chat/completions` |
| `/v1/responses` | `POST` | `{OPENCODE_UPSTREAM_URL}/responses` |
| `/v1/messages` | `POST` | `OPENCODE_ANTHROPIC_URL` (Anthropic URL, not derived from the OpenAI base) |
| `/v1/models` | `GET` | Discovery cache when enabled/populated; otherwise proxied `OPENCODE_MODELS_URL` pass-through |
| `/v1/models/{id}` | `GET` | Cache lookup when enabled; cache miss falls through to proxied models URL suffix |
| `/health`, `/status` | `GET` | Local liveness/status |
| `/health/egress` | `GET` | Local operational JSON: 200 iff active lease and healthy provider; 503 otherwise |
| `/health/ready` | `GET` | Local operational JSON: 200 iff active lease, non-direct egress, healthy provider, and trace requirement satisfied; 503 otherwise |
| `/usage` | `GET` | Local operational token usage JSON outside OpenAPI |
| `/metrics` | `GET` | Local metrics (JSON or Prometheus by `Accept`) |
| `/dashboard`, `/dashboard/stats` | `GET` | Local dashboard/JSON |

Auth: incoming client credentials are never forwarded. Upstream authentication uses `Authorization: Bearer public`; `/v1/messages` additionally sends `x-api-key: public`.

Request body buffering and overflow follow R21 (`backend/internal/gateway/body.go`); no `413`/oversized rejection path exists.

### Model List

- Discovery worker (Task 36): when `MODEL_DISCOVERY_ENABLED=true` (default), a periodic worker (`MODEL_DISCOVERY_INTERVAL_SECONDS`, default `300`) fetches `MODEL_DISCOVERY_URL` (default `OPENCODE_MODELS_URL`) with no auth/token headers and stores rows in `model_catalog` (`backend/migrations/0003_model_catalog.sql`). Discovery fetch uses lease routing: nil dialer is allowed only with `EGRESS_MODE=tun`; in proxy mode a nil dialer skips with a warning and never fetches directly. No lease or fetch failure logs a warning and is never cached.
- Cache serving: unseen rows from a successful fetch are marked `discovered_at=0` (not deleted); only `discovered_at>0` rows are served. With an enabled populated cache, `/v1/models` returns OpenAI-compatible `{"object":"list","data":[{"id","object":"model","created","owned_by"}]}` with metadata fallbacks. Empty cache/fetch error falls back to upstream pass-through; `/v1/models/{id}` cache miss falls through to upstream pass-through; disabled means existing pass-through.
- Discovery is a suggestion catalog; upstream remains the authority for model acceptance. The upstream model list is not transformed when discovery is disabled and no default-model fallback is applied.

## Upstream Header Contract

Endpoint-family mapping matters: `/v1/messages` uses the Anthropic protocol and URL; `/v1/responses` and `/v1/chat/completions` use the OpenAI base.

### Inbound Fields Read

| Client input | Behavior |
| :--- | :--- |
| `x-opencode-version` | Semver parsed for client version selection; not forwarded as a header |
| `user-agent` | Only parsed for version if it starts with `opencode` and contains a semver segment |
| `x-opencode-session-id` | Own session if valid `^ses_[0-9a-f]{12}[0-9A-Za-z]{14}$` |
| `x-opencode-session`, `x-session-affinity`, `x-session-id` | Root/affinity session in that order |
| `x-opencode-parent-session-id`, `x-parent-session-id` | Parent session; if valid, sent as both parent headers |
| `x-opencode-project` | Used only if non-empty, no surrounding whitespace, no CR/LF/NUL; else `global` |
| `b3`, `traceparent` | Kept only if both match regexes and trace/span ids agree; otherwise a matching pair is minted from `session_id` |
| `anthropic-version`, `anthropic-beta` | Forwarded only for messages endpoint when value is a string without CR/LF; `anthropic-version` defaults to `2023-06-01` |
| `authorization`, `x-api-key`, other `x-opencode-*` / `x-session-*` | Not forwarded; no blanket header copy |

Version selection precedence: `OPENCODE_CLIENT_VERSION` env override, then valid `x-opencode-version`, then OpenCode `User-Agent`, then the `2.6.7` fallback.

### Headers Synthesized or Forwarded

| Outbound header | Value / rule |
| :--- | :--- |
| `Authorization` | `Bearer public` |
| `Content-Type` | `application/json` |
| `User-Agent` | `opencode/latest/<version>/cli` (channel/name are internal constants, not env); defaults `opencode/latest/2.6.7/cli` |
| `b3`, `traceparent` | Preserved valid pair or minted pair |
| `x-opencode-client` | fixed `cli` (internal constant) |
| `x-opencode-project` | Validated project or `global` |
| `x-opencode-session` | Affinity/root session (defaults own session) |
| `x-opencode-session-id` | Own session (defaults affinity/fallback/generated) |
| `x-session-affinity`, `x-session-id` | Affinity/root session |
| `Accept` | `*/*` |
| `x-opencode-parent-session-id`, `x-parent-session-id` | Present only when a valid parent is supplied |
| `x-api-key` | `public` for `/v1/messages` only |
| `Host` | Target URL netloc |
| `Accept-Encoding` | Go profile (`HTTP/2`): `gzip`; other profiles (HTTP/1.1): `gzip, deflate, br, zstd` |
| `Connection` | Go profile: header removed; other profiles: `keep-alive` |

Minted session ids follow `ses_<12 hex time chars><14 base62 chars>`.

`SAFE_UPSTREAM_HEADERS` retained on proxied error replies: `content-type`, `retry-after`, `x-request-id`, `x-ratelimit-limit`, `x-ratelimit-remaining`, `x-ratelimit-reset`, `cf-ray`; diagnostic forwarding excludes `content-type` and `retry-after` because they are handled separately. Sensitive log keys excluded: `authorization`, `api_key`, `apikey`, `token`, `password`, `secret`.

## TLS Profile Contract

`TLSClientProfile` is a frozen dataclass with fields `name: str`, `ja3: str`, `signature_algorithms: Tuple[str, ...]`, `http_version: CurlHttpVersion`. The contract uses `curl_cffi>=0.18.0` with explicit `http_version`, `ja3`, and `extra_fp["tls_signature_algorithms"]`; no `impersonate` preset is used. Session options also set `ACCEPT_ENCODING: "gzip, deflate, br, zstd"`, `TLS_STATUS_REQUEST: 1`, `TLS_SIGNED_CERT_TIMESTAMPS: 1`.

### JA3 Constants

| Constant | Value |
| :--- | :--- |
| `BUN_1_4_4_JA3` | `771,4865-4866-4867-49195-49199-49196-49200-52393-52392-49161-49171-49162-49172-156-157-47-53,0-23-65281-10-11-35-16-5-13-18-51-45-43,4588-29-23-24,0` |
| `BUN_CLASSIC_PADDED_JA3` | `771,4865-4866-4867-49195-49199-49196-49200-52393-52392-49161-49171-49162-49172-156-157-47-53,0-23-65281-10-11-35-16-5-13-18-51-45-43-21,29-23-24,0` |
| `BUN_CLASSIC_UNPADDED_JA3` | `771,4865-4866-4867-49195-49199-49196-49200-52393-52392-49161-49171-49162-49172-156-157-47-53,0-23-65281-10-11-35-16-5-13-18-51-45-43,29-23-24,0` |
| `GO_1_24_CURL_JA3` | `771,4865-4866-4867-49195-49199-49196-49200-52393-52392-49161-49171-49162-49172,0-11-65281-23-18-5-10-13-16-43-51,4588-29-23-24-25,0` |

`BUN_CLASSIC_UNPADDED_JA3` is the reference configuration input for `bun-1.3.0-to-1.3.13`; `curl_cffi 0.18.0` re-adds padding extension `21` at runtime, so the effective reference handshake is `BUN_CLASSIC_PADDED_JA3`.

### Signature Algorithm Constants

- `BUN_1_4_4_SIGNATURE_ALGORITHMS`: `ecdsa_secp256r1_sha256`, `rsa_pss_rsae_sha256`, `rsa_pkcs1_sha256`, `ecdsa_secp384r1_sha384`, `rsa_pss_rsae_sha384`, `rsa_pkcs1_sha384`, `rsa_pss_rsae_sha512`, `rsa_pkcs1_sha512`, `ed25519`, `ecdsa_secp521r1_sha512`, `rsa_pkcs1_sha1`.
- `BUN_CLASSIC_SIGNATURE_ALGORITHMS`: `ecdsa_secp256r1_sha256`, `rsa_pss_rsae_sha256`, `rsa_pkcs1_sha256`, `ecdsa_secp384r1_sha384`, `rsa_pss_rsae_sha384`, `rsa_pkcs1_sha384`, `rsa_pss_rsae_sha512`, `rsa_pkcs1_sha512`, `rsa_pkcs1_sha1`.
- `GO_1_24_SIGNATURE_ALGORITHMS`: `rsa_pss_rsae_sha256`, `ecdsa_secp256r1_sha256`, `ed25519`, `rsa_pss_rsae_sha384`, `rsa_pss_rsae_sha512`, `rsa_pkcs1_sha256`, `rsa_pkcs1_sha384`, `rsa_pkcs1_sha512`, `ecdsa_secp384r1_sha384`, `ecdsa_secp521r1_sha512`, `rsa_pkcs1_sha1`, `ecdsa_sha1`.

### Profiles and Version Mapping

| Profile name | JA3 constant | Signature constant | `http_version` |
| :--- | :--- | :--- | :--- |
| `go-1.24` | `GO_1_24_CURL_JA3` | `GO_1_24_SIGNATURE_ALGORITHMS` | `CurlHttpVersion.V2TLS` |
| `bun-1.2.x` | `BUN_CLASSIC_PADDED_JA3` | `BUN_CLASSIC_SIGNATURE_ALGORITHMS` | `CurlHttpVersion.V1_1` |
| `bun-1.3.0-to-1.3.13` | `BUN_CLASSIC_PADDED_JA3` (effective; reference config input `BUN_CLASSIC_UNPADDED_JA3`) | `BUN_CLASSIC_SIGNATURE_ALGORITHMS` | `CurlHttpVersion.V1_1` |
| `bun-1.3.14` | `BUN_CLASSIC_PADDED_JA3` | `BUN_CLASSIC_SIGNATURE_ALGORITHMS` | `CurlHttpVersion.V1_1` |
| `bun-1.4.2` | `BUN_1_4_4_JA3` | `BUN_CLASSIC_SIGNATURE_ALGORITHMS` | `CurlHttpVersion.V1_1` |
| `bun-1.4.4` | `BUN_1_4_4_JA3` | `BUN_1_4_4_SIGNATURE_ALGORITHMS` | `CurlHttpVersion.V1_1` |

| Detected OpenCode version | Selected profile |
| :--- | :--- |
| `< 0.0.53` | `go-1.24` |
| `>= 0.0.53` and `< 0.15.0` | `bun-1.2.x` |
| `>= 0.15.0` and `< 1.15.5` | `bun-1.3.0-to-1.3.13` |
| `>= 1.15.5` and `< 1.19.4` | `bun-1.3.14` |
| `>= 1.19.4` and `< 2.0.0` | `bun-1.4.4` |
| `>= 2.0.0` and `< 2.1.3` | `bun-1.4.2` |
| `>= 2.1.3` and future versions | `bun-1.4.4` |

Invalid or missing input falls back to the `2.6.7` version default (selecting `bun-1.4.4`); if that is also not a valid semver, the selector returns `bun-1.4.4`.

### Implementation Direction

The Go implementation uses `bogdanfinn/tls-client` with custom profiles built from contract JA3/signature lists, not stdlib `crypto/tls`; this contract is the prerequisite for selecting the matching profile. The matching criterion is that the Go client reproduces the profile's JA3, signature algorithm list, and HTTP version per detected OpenCode version. A manual-only verifier (`backend/internal/gateway/fingerprint_manual_test.go`, build tag `manual`) compared Go profiles with reference `curl_cffi 0.18.0` configured with explicit `http_version`, `ja3`, `extra_fp["tls_signature_algorithms"]`, session options, and no `impersonate`, both hitting `https://tls.peet.ws/api/all`. All six profiles match reference JA3, JA3 hash, JA4, and peetprint hash; for `go-1.24`, the Akamai fingerprint (`1:65536;2:0;4:6291456;6:262144|15663105|0|m,a,s,p`, hash `52d84b11737d980aef856699f885ca86`) matches. Residual raw HTTP/2 frame differences remain: reference sent an extra `SETTINGS: INITIAL_WINDOW_SIZE = 1048576` frame and stream priority `exclusive=0` vs Go `exclusive=1`; gateway request headers per profile match this contract (`Accept-Encoding` and `Connection` rules), but raw frame equality is not claimed.

## Streaming and SSE Behavior

- Client request bodies are never rewritten: no forced `stream: true`, no `stream_options.include_usage` injection, and no free-tier shaping. The gateway reads `model`/`stream` from the body for probing and routing then forwards the original bytes.
- Body buffering (`backend/internal/gateway/body.go`, R21): when `Content-Length` is known and exceeds `GATEWAY_MAX_RETRY_BODY_BYTES` (default `10485760`), the gateway reads up to a 64 KiB prefix (`overflowPrefixLimit`) and streams the remainder via `MultiReader(prefix, body)`, preserving `Content-Length`. For unknown/chunked lengths or bodies not known-over-limit, it buffers through `LimitReader(body, maxBytes+1)`; if buffered bytes exceed `maxBytes`, it keeps the `maxBytes+1` bytes in `prefix` and streams the remainder via `MultiReader(data, body)` with `contentLength=0` and `overflow=true`, otherwise it buffers for retry/replay.
- Upstream requests reuse a cached Go TLS client keyed by lease IP, dialer function, and TLS profile; a new client is created when the key changes and the previous client's idle connections are closed (`forward.go`). Non-streaming requests use `GATEWAY_UPSTREAM_TIMEOUT_MS` (default `120000`); streaming requests use internal `defaultStreamTimeout` (`600` seconds).
- When streaming is requested and the upstream response is SSE, the gateway peeks 1 byte (so pre-header failures can be retried), sets `Cache-Control: no-cache`, `X-Accel-Buffering: no`, and `Connection: keep-alive`, then copies raw response chunks (32 KiB buffer) unchanged and flushes each chunk (`stream.go`).
- Non-streaming responses read the full upstream body (`retry.go`), copy success headers, and return it unchanged; usage is parsed best-effort.
- SSE tracking uses `StreamStarted()`/`StreamFinished()` on the rotation engine (R3); there is no stream-lease TTL or 30-second lease renewal.
- Retry behavior follows R19 (bounded candidate attempts), R20 (probe-first for large bodies), and R16 (same-lease timeout backoff); upstream error statuses pass through with safe diagnostic headers (`SAFE_UPSTREAM_HEADERS`).

## Trace verification (R14 exception)

The narrow opt-in exception to R14 applies only when `WARP_VERIFY_TRACE=true` on the control-api wrapper path. After a wrapper rotation, the provider may GET `https://www.cloudflare.com/cdn-cgi/trace` through the new lease to require `warp=on` and an IP different from the previous IP. Verification failure returns a retryable `ErrTraceVerificationFailed` (no burn; bounded by R13), and success records `TraceChecked`/`TraceVerified` on the lease plus a `rotation.log` entry with `warp=on` and the new IP. Unsupported modes warn and do not fabricate a verified trace. This exception never sends an OpenCode probe, a user-request probe, or a standalone health check; `/health/ready` reads cached trace fields only.

## Live verification

`backend/internal/gateway/live_test.go` has build tag `live` and is excluded from normal tests. It accepts `OPENCODE_LIVE_PROXY=http://host:port` (wrapper HTTP CONNECT) or `OPENCODE_LIVE_PROXY=socks5://host:port` and skips when unset or unreachable; other schemes or URL shapes fail with a clear message. SOCKS5 uses `golang.org/x/net/proxy.SOCKS5`; HTTP uses a stdlib `CONNECT` dialer in the test file, so there is no `egress` import, and TLS fingerprints are not re-run. It sends one request each through the gateway to `/v1/chat/completions` (explicit body with `"model":"big-pickle"`), `/v1/messages`, and `/v1/models`, records the actual statuses, and checks the OpenAI model-list shape `{"data":[{"id": ...}]}` without transforming any response.

Procedure (see [Task 27 — Live upstream verification](../tasks/task-27-live-verification.md)):

```bash
# Wrapper HTTP proxy (host loopback port)
cd backend && OPENCODE_LIVE_PROXY=http://127.0.0.1:${WARP_PROXY_PORT:-40001} go test -tags live ./...

# Manual SOCKS5 proxy
cd backend && OPENCODE_LIVE_PROXY=socks5://127.0.0.1:1080 go test -tags live ./...
```

The wrapper is an egress source, not an upstream; its `/_status`, `/_rotate`, and `/health` control API is wrapper-local and never contacted by this test. `OPENCODE_LIVE_PROXY` is not set and no WARP wrapper/proxy is available in this environment, so the test was **not run** on `2026-12-31T11:11:04Z`; no live statuses or model-shape results are recorded or fabricated. Live tests, the `WARP_VERIFY_TRACE` rotation-log check, and machine-id recycle remain unverified until an environment exists; no results are fabricated. `OPENCODE_UPSTREAM_URL` is required by config with no fallback (`.env.example` example `https://opencode.ai/inference/openai/v1`); `OPENCODE_ANTHROPIC_URL` defaults to `https://opencode.ai/inference/anthropic/v1/messages` and `OPENCODE_MODELS_URL` defaults to `https://opencode.ai/inference/v1/models`. The test uses these env values/defaults and requires `OPENCODE_UPSTREAM_URL`.

### Results

| Timestamp (UTC) | Proxy | `/v1/chat/completions` | `/v1/messages` | `/v1/models` | Models shape | Status |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| 2026-12-31T11:11:04Z | unavailable (`OPENCODE_LIVE_PROXY` unset) | not run | not run | not run | not run | Not run: no real proxy/wrapper available; no fake results. |

## Uncertainty

- TLS verification is manual against `tls.peet.ws`; reference `curl_cffi 0.18.0` and Go match for all six profiles on JA3/JA3 hash/JA4/peetprint and `go-1.24` Akamai fingerprint/hash, but raw HTTP/2 frames differ (extra `INITIAL_WINDOW_SIZE` SETTINGS frame and stream priority `exclusive` flag), and `go-1.24` H2 settings reuse a `profiles.Chrome_133`-derived profile.
