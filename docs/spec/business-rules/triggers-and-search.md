# Triggers and Search

**R11. Rotation triggers are reactive, manual, and one startup trigger.**
Rotation is triggered reactively (request failure), manually (`POST /api/v1/rotations`), or by one asynchronous reactive trigger at startup before serving. The startup trigger uses the existing reactive trigger type and does not block the HTTP listener (R18). No periodic rotation or background rotation timer is allowed — as long as an IP remains usable, it stays active until burned.

**R12. Minimum interval between requests to the egress source.**
The system must not request a new IP from the egress source faster than the minimum interval. This is **protection for the egress source** (WARP CLI can hang or be slow), **not** a business restriction. Cooldown **does not** stop the search for a valid IP.

**R13. Candidate search continues until valid or max attempts is reached.**
When rotation yields an invalid candidate (burned or same as active IP), the system **must** retry (respecting the minimum interval R12) until a valid candidate is obtained. The upper bound is **attempt-count based**, not time-based.

**R14. No token-consuming health checks.**
Because Cloudflare WARP IPs are contested (many users share the IP pool), standalone health-check probes to OpenCode **must not** be sent — they would consume quota. Validation follows the request body size:
- **Body below `GATEWAY_PROBE_THRESHOLD_BYTES`.** No probe is sent. A candidate is considered valid **only** based on R2 (not burned + different from active IP). Actual validation happens when the **user request is retried**: if it succeeds, the IP is valid; if it fails with an IP-blamed reason, the IP is immediately burned and the search continues (back to R13). The body itself is sent and retried, so it is validated twice.
- **Body at or above `GATEWAY_PROBE_THRESHOLD_BYTES`.** A minimal probe validates the candidate IP before the full body is sent, as defined in R20. The probe is part of the retry flow, not a standalone health check; a failing probe follows R20 (including R16 timeout retries on the same IP before burning). After the probe passes, the full body follows the R19 send/retry rules.
- Therefore, **no tokens are wasted on unrelated health checks** — every request sent is either the user request itself or a probe required before a large body.
- **Opt-in rotation-time trace exception.** With `WARP_VERIFY_TRACE=true` on the control-api wrapper path, rotation may request `https://www.cloudflare.com/cdn-cgi/trace` through the new lease to require `warp=on` and a changed IP. This is not an OpenCode probe, not a user-request probe, and not a standalone health check; failure is a retryable rotation error bounded by R13 (never a burn), and health endpoints use cached trace fields only.

**R15. No account signal.**
Because this is free tier and limits are purely per-IP, repeated failures after rotate + retry are simply returned to the client.
