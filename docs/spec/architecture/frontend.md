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
│   │   │   └── rotations.ts
│   │   └── components/
│   │       ├── StatusCard.svelte
│   │       ├── BurnTable.svelte
│   │       ├── RotationList.svelte
│   │       └── ActionBar.svelte
│   └── routes/
│       └── +page.svelte
```

**One page, three blocks:**
1. **StatusCard** — active IP, egress source, uptime, "Rotate now" button
2. **BurnTable** — burned IPs with real-time TTL countdown, purge per row / purge all
3. **RotationList** — recent rotations, live-updated from SSE

**Data flow:**

```mermaid
flowchart LR
    API["GET /status, /burned-ips, /rotations"] --> ST[stores]
    SSE["SSE /api/v1/events"] --> ETS[events.ts]
    ETS --> ST
    ST --> C1[StatusCard]
    ST --> C2[BurnTable]
    ST --> C3[RotationList]
    C1 --> ACT[ActionBar]
    ACT -->|"POST /rotations, DELETE /burned-ips"| API
```

No additional state management library — Svelte store is sufficient. TTL countdown is computed client-side from `expires-at` with `setInterval`.
