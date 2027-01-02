# Backend SRP — Module Map

| Module | Single Responsibility | Must NOT know about |
| :--- | :--- | :--- |
| `config` | env → validated struct, fail-fast | Everything else |
| `domain` | Core types + domain errors | Everything else |
| `api/server` | Router, lifecycle, graceful shutdown | Handler logic, storage |
| `api/jsonapi` | Envelope, error objects, links | Business logic |
| `api/middleware` | OpenAPI validator, CORS, recovery, logging | Domain logic |
| `api/handler` | Translate HTTP ↔ service call | Storage, concrete egress |
| `api/sse` | Hub, broadcast, flusher | Event source (delegated) |
| `rotation/engine` | Orchestrate R1–R22, stream wait, failure cooldown, mutex, async job | HTTP, JSON:API |
| `rotation/recycle` | Experimental idle machine-id recycle threshold/flag/command (A8) | HTTP, storage |
| `rotation/search` | Candidate search loop (R13) | Transport |
| `rotation/retry` | Timeout backoff (R16) | Transport |
| `rotation/classifier` | Status → burn decision (R5) | Transport |
| `pool/registry` | Burn list + TTL + purge (R6–R10) | Egress, HTTP |
| `pool/selector` | Candidate eligibility (R2) | Egress, HTTP |
| `egress` | Lease-based routing abstraction (`Provider`, `Lease` with IP + `DialContext` + `Close`) and adapters | Burn, retry, HTTP |
| `gateway` | Data plane: `/v1/*` forwarding, fail-closed guard, R19 retry loop, R20 probe, R21 body limit, SSE streaming/stream tracking, model discovery cache, token usage, upstream contract/TLS | Management API, pool, storage |
| `storage/sqlite` | Connection, tx, migration runner | Business rules |
| `observability/metrics` | Prometheus collectors | Business logic |
| `observability/events` | In-process bus | Transport |
| `observability/status` | `/status` builder | Transport |
