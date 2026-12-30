# Real-time Observability — SSE

SSE is chosen over WebSocket because:
- **One-way** (server → client) — dashboard only receives
- **Native in browser** via `EventSource`, no library
- **Native in Go** via `http.Flusher` + `text/event-stream` (~50 lines for hub + broadcast)
- **Auto-reconnect** built into `EventSource`

```mermaid
sequenceDiagram
    participant D as Dashboard
    participant A as api/sse
    participant E as observability/events
    participant R as rotation/engine

    D->>A: GET /api/v1/events
    A-->>D: 200 + stream open
    R->>E: publish(rotation.started, id)
    E->>A: broadcast
    A-->>D: event: rotation.started
    R->>E: publish(rotation.attempt, id, candidate)
    E->>A: broadcast
    A-->>D: event: rotation.attempt
    R->>E: publish(rotation.succeeded, id, new_ip)
    E->>A: broadcast
    A-->>D: event: rotation.succeeded
```

**Events streamed:**

```
rotation.started     → { id, trigger, started-at }
rotation.attempt     → { id, attempt, outcome: valid|burned|unchanged, candidate }
rotation.succeeded   → { id, new-ip, attempts }
rotation.failed      → { id, attempts, reason }
ip.activated         → { ip }
ip.burned            → { ip, reason, expires-at }
ip.purged            → { ip?, reason?, source: ttl|manual }
heartbeat            → { timestamp }
```

`Last-Event-ID` is **not supported** (R7 in [decisions](../decisions/D07-last-event-id-not-supported.md)). On reconnect, clients refetch state via `GET`.

## Prometheus Metrics

`GET /metrics` exposes these counters in Prometheus text format. Label values match the event and business-rule enums.

| Metric | Type | Labels | Semantics |
| :--- | :--- | :--- | :--- |
| `rotator_rotations_total` | counter | `trigger="reactive\|manual"` | Rotation jobs started, by [trigger](../business-rules/manual-rotation-convention.md). |
| `rotator_candidates_total` | counter | `outcome="valid\|burned\|unchanged"` | Candidate evaluations during search (R2, R13), by outcome. |
| `rotator_burns_total` | counter | `reason="quota_exceeded\|connection_failed\|tls_failed\|timeout\|manual"` | IPs added to the burn list, by [reason](../business-rules/reason-enum.md) (R6). |
| `rotator_retries_total` | counter | none | Timeout retry attempts on the same IP (R16). |
| `rotator_burned_purged_total` | counter | `source="ttl\|manual"` | Burn-list entries removed: automatic TTL expiry (R9) or manual purge (R10). |
