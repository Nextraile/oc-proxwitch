# Decisions Log

> **Status:** Final v1.1
> Each decision is recorded with context, options considered, and rationale.
> Format follows the ADR (Architecture Decision Record) pattern.

Architecture decision records D1–D18.

## Contents

| File | Description |
| :--- | :--- |
| [D01-backend-language-go.md](./D01-backend-language-go.md) | D1. Backend language: Go |
| [D02-frontend-svelte.md](./D02-frontend-svelte.md) | D2. Frontend framework: Svelte + Vite + TypeScript |
| [D03-api-style-jsonapi.md](./D03-api-style-jsonapi.md) | D3. API style: JSON:API for resources, operational endpoints outside JSON:API |
| [D04-persistence-sqlite.md](./D04-persistence-sqlite.md) | D4. Persistence: SQLite |
| [D05-realtime-sse.md](./D05-realtime-sse.md) | D5. Real-time: SSE over WebSocket |
| [D06-r14-bounded-wait.md](./D06-r14-bounded-wait.md) | D6. R14 in async era: bounded wait (Option A) |
| [D07-last-event-id-not-supported.md](./D07-last-event-id-not-supported.md) | D7. `Last-Event-ID` not supported |
| [D08-reason-enum-no-suffix.md](./D08-reason-enum-no-suffix.md) | D8. Reason enum without numeric suffixes |
| [D09-non-blocking-startup.md](./D09-non-blocking-startup.md) | D9. Startup is non-blocking (R18) |
| [D10-separate-deployment.md](./D10-separate-deployment.md) | D10. Frontend and backend deployed separately in all environments |
| [D11-manual-burn-reason.md](./D11-manual-burn-reason.md) | D11. `manual` as burn reason |
| [D12-no-active-filter.md](./D12-no-active-filter.md) | D12. No `active` filter alias |
| [D13-remove-canceled-error.md](./D13-remove-canceled-error.md) | D13. `canceled` removed from RotationError codes |
| [D14-page-size-max.md](./D14-page-size-max.md) | D14. `page[size]` max 200 |
| [D15-rotation-id-uuid.md](./D15-rotation-id-uuid.md) | D15. Rotation ID is UUID |
| [D16-note-field-manual-rotation.md](./D16-note-field-manual-rotation.md) | D16. `note` field on manual rotation |
| [D17-lease-abstraction.md](./D17-lease-abstraction.md) | D17. Egress provider returns a Lease (IP + DialContext) |
| [D18-gateway-tls-lives-in-gateway.md](./D18-gateway-tls-lives-in-gateway.md) | D18. Upstream TLS configuration lives in gateway |

*End of decisions log.*

## Related

- Parent index: [../README.md](../README.md)
- [../architecture/README.md](../architecture/README.md)
- [../business-rules/README.md](../business-rules/README.md)
