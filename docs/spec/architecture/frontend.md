# Frontend Structure

Svelte + Vite + TypeScript. Deployed separately from backend in all environments.

```
frontend/
├── src/
│   ├── App.svelte
│   ├── main.ts
│   ├── lib/
│   │   ├── api/
│   │   │   ├── client.ts          # openapi-fetch instance
│   │   │   └── schema.d.ts        # generated from openapi.yaml
│   │   ├── sse/
│   │   │   └── events.ts          # EventSource wrapper → writable store
│   │   ├── stores/
│   │   │   ├── status.ts
│   │   │   ├── burn.ts
│   │   │   ├── rotations.ts
│   │   │   ├── diagnostics.ts
│   │   │   ├── usage.ts
│   │   │   ├── sync.ts            # dashboard sync controller
│   │   │   └── errors.ts
│   │   └── components/
│   │       ├── StatusCard.svelte
│   │       ├── BurnTable.svelte
│   │       ├── RotationList.svelte
│   │       ├── Diagnostics.svelte
│   │       ├── Usage.svelte
│   │       └── ActionBar.svelte
│   └── routes/
│       └── +page.svelte
```

**One page, five blocks:**
1. **StatusCard** — active IP, egress source, uptime, "Rotate now" button
2. **BurnTable** — burned IPs with real-time TTL countdown, purge per row / purge all
3. **RotationList** — recent rotations, live-updated from SSE
4. **Diagnostics** — polls `/health/egress`, `/health/ready`, and `/api/v1/status` every 5s and refreshes on SSE `ip.activated`; host IP comes from `window.location.hostname`, egress IP from `/health/egress.active_ip`, `searching` comes from `/api/v1/status`, and `direct_egress` renders a red alert
5. **Usage** — polls `/usage` every 5s; today totals, per-model breakdown, and recent tokens/second; non-OK renders an inline error without console errors

**Data flow:**

```mermaid
flowchart LR
    API["GET /api/v1/status, /burned-ips, /rotations"] --> ST[stores]
    SSE["SSE /api/v1/events"] --> ETS[events.ts]
    ETS --> ST
    ETS -.->|"connection/reconnect"| SYNC[stores/sync.ts]
    SYNC -->|"background timers, resync"| ST
    SYNC -->|"start/stop timers"| DIAG
    SYNC -->|"start/stop/cancel"| UST
    HEALTH["/health/egress, /health/ready, /api/v1/status"] --> DIAG[diagnostics.ts]
    USAGE["/usage"] --> UST[usage.ts]
    ST --> C1[StatusCard]
    ST --> C2[BurnTable]
    ST --> C3[RotationList]
    DIAG --> C4[Diagnostics]
    UST --> C5[Usage]
    C1 --> ACT[ActionBar]
    ACT -->|"POST /rotations, DELETE /burned-ips"| API
```

**Async sync controller (`stores/sync.ts`):**
- `+page.svelte` starts/stops `dashboardSync` in `onMount`; the controller performs the initial non-background refresh and owns polling/timer lifecycle for all five stores. SSE events keep rotation/IP fields live.
- Cadence: status, burn, and rotations background-refresh every 15s while SSE is open and every 5s as fallback when disconnected; diagnostics and usage poll every 5s while visible. Reconnect triggers a full background resync (D07 last-event-id is not supported).
- Visibility: hidden pauses the core timer, stops diagnostics, stops and cancels usage, keeps SSE open, and marks `paused`; visible immediately background-refreshes all stores, restarts polls, restarts a stale stream, and clears `paused`.
- Reconnect/watchdog: any SSE event updates `lastActivityAt`; an open stream inactive for over 75s disconnects and reconnects once with a background resync, resetting activity to avoid loops.
- Race/error handling: background refreshes do not set `loading` or clear data on failure; request sequence and event-revision guards discard stale snapshots, diagnostics preserves prior values on transient failure, and unknown rotation event IDs trigger one deduplicated resync.

**Design/layout:** Harbor Signal uses hard-edged fields and a six-token dark palette (`--ink #081A20`, `--panel #102A31`, `--mist #EAF3EE`, `--haze #9AB4AE`, `--amber #FFB454`, `--coral #FF6B5E`), an egress route rail in `StatusCard`, TTL bars in `BurnTable`, and timeline/annunciator/ledger zones while preserving block order Status → Burn → Rotations → Diagnostics → Usage. Desktop uses two columns for Rotations + Diagnostics and mobile stacks in DOM order. Includes a skip link to `#dashboard-main`, `:focus-visible` outlines, and reduced-motion handling; no new dependencies or fonts.

No additional state management library — Svelte store is sufficient. TTL countdown is computed client-side from `expires-at` with `setInterval`. Vite dev proxies `/api`, `/health`, and `/usage` to the backend so no CORS is needed in development.
