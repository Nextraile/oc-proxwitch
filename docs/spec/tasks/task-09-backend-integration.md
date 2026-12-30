# Task 09 — Backend tests (integration)

**Depends on:** Task 8

## Deliverables
- `backend/test/integration_test.go` — end-to-end: start server, trigger rotation via API, verify SSE events
- `backend/test/` uses fake egress provider returning scripted IPs

## Acceptance Criteria
- Full rotation flow test: POST rotation → SSE events → GET status shows new IP → burn list shows old IP
- Manual purge test: burn IP → DELETE → GET burn list empty
- Startup test: server starts, `active-ip` null, first rotation activates IP (R18)
