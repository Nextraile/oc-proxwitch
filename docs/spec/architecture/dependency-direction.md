# Dependency Direction

```mermaid
flowchart TD
    cmd[cmd/rotator] --> config
    cmd --> api
    cmd --> gateway
    cmd --> storage
    cmd --> observability

    api --> rotation
    api --> pool
    api --> observability
    api --> domain

    gateway --> rotation
    gateway --> observability
    gateway --> domain

    rotation --> pool
    rotation --> egress
    rotation --> observability
    rotation --> domain

    pool --> domain
    observability --> pool
    observability --> domain
    egress --> domain
```

**Boundary rules enforced in CI:**

- `api/handler` must not import `egress` or `storage` directly.
- `gateway` must not import `api`, `pool`, `storage`, `egress`, or `config`; it burns via `rotation.BurnAndRotateAsync` and receives options from `cmd` wiring.
- Upstream TLS profiles live in `gateway`, not `egress` ([D18](../decisions/D18-gateway-tls-lives-in-gateway.md)).
- `rotation` depends on interfaces (`Pool`, `Egress`, `Store`, `EventBus`), not implementations — for mocking in tests.
- `egress` must not touch the burn registry; it only "request new IP, confirm IP changed".
- `storage/sqlite` must not contain business rules (TTL is a `pool` concept).
- `api/sse` must not import `rotation`; it subscribes to the event bus.

## Repository placement

Repositories live in the module that owns the data, **not** in `storage`:

- `pool/repo.go` — burn list queries (`burned_ips` table)
- `rotation/repo.go` — rotation job queries (`rotations` table)
- `storage/sqlite` — only *how to open, migrate, and tx*

This prevents `storage` from becoming a god module.
