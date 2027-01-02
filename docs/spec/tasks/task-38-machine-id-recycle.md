# Task 38 — Experimental machine-id recycle

**Depends on:** nothing (runs after T30/T37 gateway/engine tracking)
**References:** R3

## Deliverables

- Add `backend/internal/rotation/recycle.go` (`Recycler` threshold, flag path, `RecordSuccess`, idle wait, command, shutdown callback); add `EngineOptions.OnRotationSucceeded` hook and reuse `ActiveStreams` in `rotation/engine.go`.
- Add `inFlight` atomic counter to `backend/internal/gateway/gateway.go`, incremented at the start of `ServeHTTP` and decremented via `defer` on every return (including panics), with `InFlight() int32`.
- Add config defaults in `backend/internal/config/config.go` and `.env.example`: `AUTO_RECYCLE_ENABLED=false` (opt-in), `AUTO_RECYCLE_THRESHOLD=50`, `AUTO_RECYCLE_COMMAND=""`; wire recycler in `backend/cmd/rotator/main.go` with gateway and idle closure `engine.ActiveStreams()==0 && gateway.InFlight()==0 && engine.CurrentRotationID()==""`, graceful shutdown via cancel.
- Callback ordering: in engine `run`, call `e.finish(j, rot)` (clears `e.active`/`CurrentRotationID` and closes job done) before invoking `OnRotationSucceeded`, and only on success; callback is non-blocking (`RecordSuccess` signals recycler), so idle observation sees no active rotation and cannot deadlock.
- Recycle mechanism: do not kill the process inside SSE handling. Atomically write `filepath.Join(filepath.Dir(cfg.DBPath), ".recycle_requested")` and exit cleanly only when idle; if `AUTO_RECYCLE_COMMAND` is set, run `exec.CommandContext(ctx, "sh", "-c", command)` before shutdown.
- Flag paths: default `backend/data/.recycle_requested` under `make dev-backend`/`cd backend && go run ./cmd/rotator`; `/app/data/.recycle_requested` in Compose `rotator-data`; follows `ROTATOR_DB_PATH` directory when overridden.
- Add `Makefile` target `recycle-check`: resolve local path from `backend/` using `${ROTATOR_DB_PATH:-./data/rotator.db}` (default `backend/data/.recycle_requested`). For Compose, run `docker compose exec -T backend sh -c 'test -f /app/data/.recycle_requested'` when running, or `docker compose run --rm --no-deps --entrypoint sh backend -c 'test -f /app/data/.recycle_requested'` when exited; when found remove the flag inside `/app/data` and run `docker compose restart backend` if running, else `docker compose up -d backend`.
- Document the caveat that the standard backend image has no Docker CLI/socket, so in-container Compose `AUTO_RECYCLE_COMMAND` values are not expected to work; `make recycle-check` is recommended.
- Mark machine-id regeneration by the wrapper image and the whole mechanism **experimental/unverified — flag**; recommend keeping `AUTO_RECYCLE_ENABLED=false`.

## Acceptance Criteria

- Tests `TestRecycleThreshold_A8`, `TestRecycleBlockedByActiveStreams_A8`, flag/idle, callback-after-finish, and default-disabled tests pass.
- Targeted rotation/config/gateway tests and `make test` pass; no active stream or in-flight request lets the flag/exit occur until released.
- Manual threshold smoke (`AUTO_RECYCLE_ENABLED=true`, `AUTO_RECYCLE_THRESHOLD=3`, rotate 3x) and machine-id regeneration verification are recorded as skipped/unverified without Docker/WARP, never fabricated.
