# Task 00 — Monorepo skeleton

**Depends on:** nothing

## Deliverables
- Directory structure per [`architecture/monorepo-layout.md`](../architecture/monorepo-layout.md)
- `backend/go.mod` with module name `rotator/backend`
- `frontend/package.json` with Vite + Svelte + TypeScript
- `.gitignore` covering Go binaries, `node_modules/`, `data/`, `.env`
- `Makefile` with targets: `dev-backend`, `dev-frontend`, `test`, `lint-spec`, `build`
- [`README.md`](../../../README.md) (see separate section)

## Acceptance Criteria
- `make dev-backend` starts a stub HTTP server on `:8787` with `/health` returning `200 ok`
- `make dev-frontend` starts Vite dev server on `:5173`
- `make lint-spec` fails if [`api/openapi.yaml`](../../../api/openapi.yaml) is invalid
