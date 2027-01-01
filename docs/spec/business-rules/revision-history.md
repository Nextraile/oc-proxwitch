# Revision History

| Version | Date | Changes |
| :--- | :--- | :--- |
| 1.0 | — | Initial consolidated specification, sequential R1–R16. |
| 1.1 | — | Renamed reasons without numeric suffixes (`quota_exceeded`, `connection_failed`, `tls_failed`). Added R17 (async wait bound) and R18 (non-blocking startup). Added `manual` as burn reason with its own TTL. |
| 1.2 | — | R14 revised (probe exception large bodies). Added R19 (retry loop bounded), R20 (probe-first large bodies), R21 (body buffering limit). |
| 1.3 | — | R11 revised: one asynchronous startup reactive trigger permitted before serving; no periodic rotation or background timer. |
| 1.4 | — | Added R22 (failure cooldown). R14 revised with an opt-in rotation-time Cloudflare trace exception (`WARP_VERIFY_TRACE`); OpenCode probes and standalone health checks remain prohibited. |
