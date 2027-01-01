# Task 33 — Dashboard diagnostics panel

**Depends on:** Task 32
**References:** R11, R14

## Deliverables

- Add `frontend/src/lib/components/Diagnostics.svelte` and `frontend/src/lib/stores/diagnostics.ts`; wire the panel into `frontend/src/routes/+page.svelte` below existing panels preserving order.
- Poll `/health/egress` every 5s, `/health/ready`, and `/api/v1/status`; refresh on SSE `ip.activated`; no new SSE event. Treat 503 as degraded without console errors.
- Host IP comes from browser `window.location.hostname` through a safe test-injectable accessor in the diagnostics store; egress IP comes from `/health/egress.active_ip` (not host IP). Show egress source and lease age from `/health/egress`, tunnel state from `/health/ready`, and a red flag/alert when `direct_egress` is true.
- Add `/health` (and `/usage` for Task 37) proxy entries in `frontend/vite.config.ts`.
- Add/update frontend tests for store/component behavior, including distinct host IP vs egress IP values and degraded 503 handling.

## Acceptance Criteria

- Store/component tests assert host IP comes from `window.location.hostname` and egress IP from `active_ip`, including when they differ; direct-egress flag renders red/alert state.
- `cd frontend && npm test && npm run build` pass; no generated OpenAPI client/schema changes.
- Manual dev panel check when a backend is available; otherwise record skipped/unverified, never fabricated.
