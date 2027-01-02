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
│   │   │   ├── recycle.go          # opt-in machine-id recycle (Task 38)
│   │   │   └── repo.go             # rotation persistence
│   │   ├── pool/
│   │   │   ├── registry.go         # burn list + TTL (R6–R10)
│   │   │   ├── selector.go         # candidate eligibility (R2)
│   │   │   └── repo.go             # burn list persistence
│   │   ├── egress/
│   │   │   ├── egress.go           # Provider interface
│   │   │   ├── proxy.go            # HTTP/SOCKS proxy dialer
│   │   │   ├── warp/warp.go        # warp-cli/wrapper adapter
│   │   │   └── manual/manual.go    # proxies.txt adapter
│   │   ├── gateway/
│   │   │   ├── gateway.go          # data plane routing + options
│   │   │   ├── forward.go          # lease dialer + TLS profile client
│   │   │   ├── retry.go            # R16/R19/R20/R21 retry loop
│   │   │   ├── stream.go           # SSE passthrough + usage observer
│   │   │   ├── upstream.go         # upstream URLs, headers, profiles
│   │   │   ├── body.go             # body buffering/overflow (R21)
│   │   │   ├── models.go           # model discovery + cache
│   │   │   └── usage.go            # token usage store + /usage
│   │   ├── storage/
│   │   │   └── sqlite/             # connection, tx, migration runner
│   │   └── observability/
│   │       ├── metrics/            # Prometheus collectors
│   │       ├── events.go           # in-process event bus
│   │       └── status.go           # /status builder
│   ├── migrations/
│   │   ├── 0001_burned_ips.sql
│   │   ├── 0002_rotations.sql
│   │   ├── 0003_model_catalog.sql
│   │   └── 0004_token_usage.sql
│   └── go.mod
├── frontend/
│   ├── src/
│   │   ├── App.svelte
│   │   ├── main.ts
│   │   ├── lib/
│   │   │   ├── api/                # generated client + wrapper
│   │   │   ├── sse/                # EventSource → store
│   │   │   ├── format.ts           # number/token formatting
│   │   │   ├── stores/
│   │   │   │   ├── status.ts
│   │   │   │   ├── burn.ts
│   │   │   │   ├── rotations.ts
│   │   │   │   ├── diagnostics.ts
│   │   │   │   └── usage.ts
│   │   │   └── components/
│   │   │       ├── StatusCard.svelte
│   │   │       ├── BurnTable.svelte
│   │   │       ├── RotationList.svelte
│   │   │       ├── Diagnostics.svelte
│   │   │       └── Usage.svelte
│   │   └── routes/+page.svelte
│   ├── package.json
│   ├── vite.config.ts
│   └── tsconfig.json
├── docs/
│   ├── spec/                       # this document and siblings
│   │   └── decisions/              # architecture decision records
│   └── operations/                 # verification procedures
├── docker/
│   └── docker-compose.yml
├── .env.example
├── AGENTS.md
├── CONTRIBUTING.md
├── README.md
└── Makefile
```

Backend and frontend are two separate build units. They share no code — the only contract is [`api/openapi.yaml`](../../../api/openapi.yaml) and the media types (`application/vnd.api+json`, `text/event-stream`).
