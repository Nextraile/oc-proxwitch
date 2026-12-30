# Task 15 — Integration + E2E

**Depends on:** Task 9, Task 14

## Deliverables
- `frontend/e2e/dashboard.spec.ts` — Playwright smoke test
- Docker Compose for local (`docker/docker-compose.yml`)

## Acceptance Criteria
- Playwright test: load dashboard → trigger rotation → verify status updates → verify burn list updates
- `docker compose up` starts both services, dashboard reachable at `http://localhost:5173`
- CORS works between frontend and backend in Docker
