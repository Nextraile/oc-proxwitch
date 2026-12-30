# Task 11 — Frontend API client + SSE

**Depends on:** Task 10, Task 7

## Deliverables
- `frontend/src/lib/api/schema.d.ts` — generated from [`api/openapi.yaml`](../../../api/openapi.yaml) via `openapi-typescript`
- `frontend/src/lib/api/client.ts` — `openapi-fetch` instance with `VITE_API_BASE_URL`
- `frontend/src/lib/sse/events.ts` — `EventSource` wrapper exposing a Svelte writable store

## Acceptance Criteria
- `npm run generate-api` regenerates `schema.d.ts`
- `client.ts` calls typed against `schema.d.ts`
- `events.ts` exposes events as a Svelte store; reconnects automatically
- On reconnect, triggers a refetch callback (per D7)
