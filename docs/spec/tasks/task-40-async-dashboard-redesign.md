# Task 40 — Async dashboard redesign

**Depends on:** Tasks 33, 37
**References:** D07, R14

## Deliverables

- Add `frontend/src/lib/stores/sync.ts` sync controller (`createDashboardSync`, `dashboardSync`, `syncState`, `start`/`stop`) with injectable stores, SSE stream, visibility adapter, clock, and cadence options; `frontend/src/routes/+page.svelte` owns lifecycle through `onMount`.
- Move polling ownership from `Diagnostics.svelte`/`Usage.svelte` into sync: initial full refresh; SSE events update live fields; status/burn/rotations refresh in the background every 15s while SSE is open (5s fallback otherwise); diagnostics and usage polls run every 5s while visible; reconnect triggers a full background resync (D07).
- Visibility lifecycle: hidden pauses the core timer, stops diagnostics, stops and cancels usage, keeps SSE open, and marks `paused`; visible background-refreshes all five stores, restarts timers, restarts a stalled stream, and clears `paused`.
- Heartbeat watchdog: any SSE event/heartbeat/open updates `lastActivityAt`; an open stream with over 75s inactivity disconnects, reconnects once, and background-resyncs without a reconnect loop.
- Race/error guards: optional `refresh({ background })` never flickers loading or clears data on failure; request sequence and event-revision guards discard superseded responses; diagnostics preserves previous values on transient failure; unknown rotation event IDs trigger one deduplicated background resync.
- Extend store event handling for rotation events (`rotation.started/attempt/succeeded/failed` update `searching`/`currentRotationId`/`activeIp`; terminal events refresh diagnostics and schedule background status refresh).
- Apply the Harbor Signal visual redesign to `+page.svelte`, the five panels, `ActionBar.svelte`, and `index.html` using the six-token palette (`--ink #081A20`, `--panel #102A31`, `--mist #EAF3EE`, `--haze #9AB4AE`, `--amber #FFB454`, `--coral #FF6B5E`), egress route rail, TTL bars, timeline/annunciator/ledger layout, skip link, visible focus, reduced-motion support, and responsive two-column desktop layout while preserving DOM block order, roles, labels, and e2e selectors.
- Update lifecycle/store tests deliberately and add sync tests covering fake timers, SSE, visibility, reconnect, watchdog, race guards, and stop cleanup; no new frontend dependencies/fonts and no backend/OpenAPI changes.

## Acceptance Criteria

- `cd frontend && npm test && npm run build` pass; new sync and store race tests run; unchanged `ActionBar`, `StatusCard`, `RotationList`, `BurnTable`, `events`, and e2e contracts still hold.
- Hidden tab cancels in-flight usage; visible tab resyncs and restarts polls; reconnect and stale-heartbeat watchdog resync without stale or blank panels.
- No `api/openapi.yaml` or backend changes; polling uses existing read endpoints only and sends no standalone probe (R14).
- Optional Playwright visual check is attempted or recorded as skipped with reason.
