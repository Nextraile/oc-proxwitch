# Triggers and Search

**R11. Rotation triggers are reactive and manual only.**
No periodic rotation — as long as an IP remains usable, it stays active until burned.

**R12. Minimum interval between requests to the egress source.**
The system must not request a new IP from the egress source faster than the minimum interval. This is **protection for the egress source** (WARP CLI can hang or be slow), **not** a business restriction. Cooldown **does not** stop the search for a valid IP.

**R13. Candidate search continues until valid or max attempts is reached.**
When rotation yields an invalid candidate (burned or same as active IP), the system **must** retry (respecting the minimum interval R12) until a valid candidate is obtained. The upper bound is **attempt-count based**, not time-based.

**R14. No token-consuming health checks.**
Because Cloudflare WARP IPs are contested (many users share the IP pool), IP verification **must not** be performed by sending probe requests to OpenCode — that would consume quota. Instead:
- A candidate is considered valid **only** based on R2 (not burned + different from active IP). No probe.
- Actual validation happens when the **user request is retried**: if it succeeds, the IP is valid; if it fails with an IP-blamed reason, the IP is immediately burned and the search continues (back to R13).
- Therefore, **no tokens are wasted on health checks** — every request sent is a user request that is actually needed.

**R15. No account signal.**
Because this is free tier and limits are purely per-IP, repeated failures after rotate + retry are simply returned to the client.
