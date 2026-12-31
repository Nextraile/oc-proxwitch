# Task 25 — Split flat logs

**Depends on:** nothing
**References:** L1, L2, L3

## Deliverables

- Add `backend/internal/observability/logging.go`, `event_logger.go`, `logging_test.go`, and `event_logger_test.go`:
  - shared `slog.TextHandler` format, append mode, no rotation, `MkdirAll`;
  - `LOG_DIR` (default `./logs`) creates `<LOG_DIR>/backend/{api,gateway,rotation}.log`;
  - event logger subscribes to the event bus and writes rotation lifecycle/attempts, egress failures, and burn/purge/IP-activation events to `rotation.log`.
- Route `/v1/*` access logs and gateway retry/probe logs to `gateway.log`; route management/API middleware logs to `api.log` (`backend/internal/api/server.go`, `middleware/logging.go`, gateway `retry.go`/`forward.go` as needed).
- Add `LOG_DIR` config in `backend/internal/config/config.go` and `config_test.go`; set `LOG_DIR=/app/logs` in Compose and `LOG_DIR="${LOG_DIR:-../logs}"` in Makefile `dev-backend` before `.env` loading.
- Add `backend/entrypoint.sh` creating/chowning `/app/logs/backend` and `/app/data`; update `backend/Dockerfile`; bind-mount repo-root `logs` into backend and frontend in `docker/docker-compose.yml`; redirect frontend preview output to `/app/logs/frontend.log`.
- Update `.gitignore` for `logs/*`, keeping `logs/.gitkeep`, `logs/backend/`, `logs/backend/.gitkeep`; retain `data/` and `*.log` rules.
- Tests: `TestNewFileLoggerCreatesFlatTextLog`, `TestEventLoggerSubscribesRotationAndBurnEvents`, `TestLoggingRoutesV1ToGatewayLogger`.

## Acceptance Criteria

- Flat log layout exists: `logs/backend/{api,gateway,rotation}.log` and `logs/frontend.log`; no per-frontend folders or rotation (L1, L2).
- All backend loggers share the same human-readable format and append behavior; `data/` and `logs/` are ignored by git with `.gitkeep` files present (L2, L3).
- After startup, expected entries are written to the correct module log; `git status` shows no log files tracked.
- `make test` passes, including the three logging tests.
- `sh -n backend/entrypoint.sh` succeeds and `docker compose --env-file .env -f docker/docker-compose.yml config` remains valid.
