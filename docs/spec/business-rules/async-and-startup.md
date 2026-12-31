# Async and Startup

**R17. Async rotation wait bound.**
Because rotation runs asynchronously (see [`architecture/README.md`](../architecture/README.md)), the request that triggered a rotation — or a request arriving while the startup rotation is in progress — waits up to `ROTATION_WAIT_MAX_MS` for the rotation to complete before retrying with the new IP. If the bound is exceeded, the request fails with `503` and a `retry-after` header; the rotation continues in the background.

**R18. Startup is non-blocking.**
The gateway listens immediately on startup. Before serving, `main` fires one asynchronous reactive startup rotation (R11); the HTTP listener starts immediately and does not wait for the rotation to complete. `active-ip` is `null` until the first IP is obtained from the egress source. Requests that arrive before an IP is ready wait up to `ROTATION_WAIT_MAX_MS` (R17) and receive `503` with `retry-after` if no lease becomes available.
