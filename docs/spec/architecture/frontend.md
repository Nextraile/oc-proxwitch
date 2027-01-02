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

No additional state management library — Svelte store is sufficient. TTL countdown is computed client-side from `expires-at` with `setInterval`. Vite dev proxies `/api`, `/health`, and `/usage` to the backend so no CORS is needed in development.
