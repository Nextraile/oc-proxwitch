# Flagging

**R5. Only failures attributable to the IP burn the IP.**

| Failure | Blamed on IP? | Reason | Handling |
| :--- | :--- | :--- | :--- |
| 429 / `FreeUsageLimitError` | Yes | `quota_exceeded` | Burn immediately |
| Connection refused / reset | Yes | `connection_failed` | Burn immediately |
| TLS handshake fail | Yes | `tls_failed` | Burn immediately |
| Timeout | Not directly | `timeout` | Exponential backoff first, burn only if all attempts fail |
| 5xx from upstream | No | — | Return failure, do not burn |
| 4xx other than 429 | No | — | Return failure, do not burn |

**R6. Every burned IP has a reason.**
The reason determines the TTL.

**R7. TTL is variable per reason** — not uniformly 24 hours.

**R8. A burned IP must not be selected as a candidate.**

**R9. The burn list is purged automatically** after each entry's TTL expires.

**R10. Manual purge is available.**
An endpoint/action exists to remove a specific entry or the entire burn list before TTL expiry, for emergency cases (e.g., mis-flagging, or the egress source has recovered).
