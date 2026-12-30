# Reason Enum (final)

| Reason | Meaning |
| :--- | :--- |
| `quota_exceeded` | Upstream returned 429 / `FreeUsageLimitError` |
| `connection_failed` | TCP/TLS connection could not be established |
| `tls_failed` | TLS handshake failed (certificate, cipher, etc.) |
| `timeout` | Request timed out after all retries |
| `manual` | User explicitly requested burn via `burn-current: true` |

No numeric suffixes. All reason names are descriptive.
