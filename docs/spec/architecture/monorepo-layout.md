# Monorepo Layout

```
oc-proxwitch/
├── api/
│   └── openapi.yaml                # single source of truth
├── backend/
│   ├── cmd/rotator/main.go         # wiring only
│   ├── internal/
│   │   ├── config/                 # env → struct, fail-fast
│   │   ├── domain/                 # IP, BurnReason, Trigger, errors
│   │   ├── api/
│   │   │   ├── server.go
│   │   │   ├── jsonapi/            # envelope, errors, links
│   │   │   ├── middleware/         # OpenAPI validator, CORS, recovery
│   │   │   ├── handler/            # thin, one file per resource
│   │   │   └── sse/                # SSE hub + flusher
│   │   ├── rotation/
│   │   │   ├── engine.go           # state machine, mutex, async job
│   │   │   ├── search.go           # candidate search loop (R13)
│   │   │   ├── retry.go            # timeout backoff (R16)
│   │   │   ├── classifier.go       # failure → burn decision (R5)
│   │   │   └── repo.go             # rotation persistence
│   │   ├── pool/
│   │   │   ├── registry.go         # burn list + TTL (R6–R10)
│   │   │   ├── selector.go         # candidate eligibility (R2)
│   │   │   └── repo.go             # burn list persistence
│   │   ├── egress/
│   │   │   ├── egress.go           # Provider interface
│   │   │   ├── warp/               # warp-cli adapter
│   │   │   └── manual/             # proxies.txt adapter
│   │   ├── storage/
│   │   │   └── sqlite/             # connection, tx, migration runner
│   │   └── observability/
│   │       ├── metrics/            # Prometheus collectors
│   │       ├── events.go           # in-process event bus
│   │       └── status.go           # /status builder
│   ├── migrations/
│   │   ├── 0001_burned_ips.sql
│   │   └── 0002_rotations.sql
│   └── go.mod
├── frontend/
│   ├── src/
│   │   ├── App.svelte
│   │   ├── main.ts
│   │   ├── lib/
│   │   │   ├── api/                # generated client + wrapper
│   │   │   ├── sse/                # EventSource → store
│   │   │   ├── stores/             # status, burn, rotations
│   │   │   └── components/         # StatusCard, BurnTable, RotationList
│   │   └── routes/+page.svelte
│   ├── package.json
│   ├── vite.config.ts
│   └── tsconfig.json
├── docs/
│   ├── spec/                       # this document and siblings
│   └── adr/                        # architecture decision records
├── docker/
│   └── docker-compose.yml
├── .env.example
├── AGENTS.md
├── CONTRIBUTING.md
├── README.md
└── Makefile
```

Backend and frontend are two separate build units. They share no code — the only contract is [`api/openapi.yaml`](../../../api/openapi.yaml) and the media types (`application/vnd.api+json`, `text/event-stream`).
