# Task 10 — Frontend setup

**Depends on:** Task 0

## Deliverables
- `frontend/package.json` — Svelte 5, Vite, TypeScript, `openapi-fetch`, `openapi-typescript`
- `frontend/vite.config.ts` — proxy `/api` → `http://localhost:8787`
- `frontend/tsconfig.json` — strict
- `frontend/src/main.ts`, `frontend/src/App.svelte` — minimal shell

## Acceptance Criteria
- `npm run dev` starts on `:5173`
- `npm run build` produces static output
- `npm run lint` runs (ESLint + Prettier)
- Vite proxy routes `/api` to backend
