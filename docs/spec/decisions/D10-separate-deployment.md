# D10 — Frontend and backend deployed separately in all environments

## Context

Could bundle frontend into Go binary via `embed.FS`.

## Decision

Always separate. Dev uses Vite proxy; production uses `VITE_API_BASE_URL` + CORS.

## Rationale

Clean separation of concerns; independent deployment; matches user preference for separated environments.
