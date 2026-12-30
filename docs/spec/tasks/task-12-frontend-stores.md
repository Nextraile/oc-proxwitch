# Task 12 — Frontend stores

**Depends on:** Task 11

## Deliverables
- `frontend/src/lib/stores/status.ts` — fetches `/status`, updates from SSE `ip.activated`
- `frontend/src/lib/stores/burn.ts` — fetches `/burned-ips`, updates from SSE `ip.burned`, `ip.purged`
- `frontend/src/lib/stores/rotations.ts` — fetches `/rotations`, updates from SSE rotation events
- TTL countdown ticker in `burn.ts` (client-side `setInterval`)

## Acceptance Criteria
- Stores are singleton Svelte writables
- On initial load, each store fetches its endpoint
- SSE events update stores without manual refetch
- TTL countdown decrements every second
