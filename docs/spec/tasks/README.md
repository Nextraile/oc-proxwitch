# Tasks

> **Status:** v1.4
> Tasks are ordered by dependency. Each task has acceptance criteria and
> references to relevant business rules or decisions.
>
> **Execution order matters.** Do not start a task until its dependencies are
> complete and their acceptance criteria pass.

Executable work items for AI agents, one file per task.

## Contents

| Task | Summary | Depends on |
| :--- | :--- | :--- |
| [task-00-monorepo-skeleton.md](./task-00-monorepo-skeleton.md) | Monorepo skeleton | nothing |
| [task-01-backend-config.md](./task-01-backend-config.md) | Backend config + domain | Task 0 |
| [task-02-backend-storage.md](./task-02-backend-storage.md) | Backend storage | Task 1 |
| [task-03-backend-pool.md](./task-03-backend-pool.md) | Backend pool | Task 2 |
| [task-04-backend-egress.md](./task-04-backend-egress.md) | Backend egress | Task 1 |
| [task-05-backend-rotation.md](./task-05-backend-rotation.md) | Backend rotation | Task 3, Task 4 |
| [task-06-backend-observability.md](./task-06-backend-observability.md) | Backend observability | Task 3, Task 5 |
| [task-07-backend-api.md](./task-07-backend-api.md) | Backend API | Task 5, Task 6 |
| [task-08-backend-sse.md](./task-08-backend-sse.md) | Backend SSE | Task 6, Task 7 |
| [task-09-backend-integration.md](./task-09-backend-integration.md) | Backend tests (integration) | Task 8 |
| [task-10-frontend-setup.md](./task-10-frontend-setup.md) | Frontend setup | Task 0 |
| [task-11-frontend-api-sse.md](./task-11-frontend-api-sse.md) | Frontend API client + SSE | Task 10, Task 7 |
| [task-12-frontend-stores.md](./task-12-frontend-stores.md) | Frontend stores | Task 11 |
| [task-13-frontend-components.md](./task-13-frontend-components.md) | Frontend components | Task 12 |
| [task-14-frontend-page.md](./task-14-frontend-page.md) | Frontend page | Task 13 |
| [task-15-integration-e2e.md](./task-15-integration-e2e.md) | Integration + E2E | Task 9, Task 14 |
| [task-16-final-docs.md](./task-16-final-docs.md) | Final documentation | Task 15 |
| [task-17-egress-lease-refactor.md](./task-17-egress-lease-refactor.md) | Egress lease refactor | Task 4, Task 5 |
| [task-18-gateway-forward.md](./task-18-gateway-forward.md) | Gateway forward | Task 6, Task 17 |
| [task-19-gateway-retry-probe.md](./task-19-gateway-retry-probe.md) | Gateway retry and probe | Task 18 |
| [task-20-gateway-streaming.md](./task-20-gateway-streaming.md) | Gateway streaming | Task 19 |
| [task-21-gateway-wiring.md](./task-21-gateway-wiring.md) | Gateway wiring | Task 18, Task 19, Task 20 |
| [task-22-gateway-tests.md](./task-22-gateway-tests.md) | Gateway tests | Task 21 |
| [task-23-startup-rotation.md](./task-23-startup-rotation.md) | Startup rotation | nothing |
| [task-24-client-version.md](./task-24-client-version.md) | Client version pinning | nothing |
| [task-25-split-logs.md](./task-25-split-logs.md) | Split flat logs | nothing |
| [task-26-warp-docker.md](./task-26-warp-docker.md) | WARP Docker integration | nothing |
| [task-27-live-verification.md](./task-27-live-verification.md) | Live upstream verification | Task 26 or manual proxy |
| [task-28-e2e-verification.md](./task-28-e2e-verification.md) | E2E verification procedure | Task 27 |
| [task-29-docs-defaults.md](./task-29-docs-defaults.md) | Docs and defaults sweep | Tasks 23–28 |
| [task-30-stream-safety.md](./task-30-stream-safety.md) | Stream safety | nothing |
| [task-31-fail-closed-egress.md](./task-31-fail-closed-egress.md) | Fail-closed outbound guard | nothing |
| [task-32-health-endpoints.md](./task-32-health-endpoints.md) | Health endpoints | nothing |
| [task-33-diagnostics-panel.md](./task-33-diagnostics-panel.md) | Dashboard diagnostics panel | Task 32 |
| [task-34-trace-verification.md](./task-34-trace-verification.md) | Trace-verified rotation | nothing |
| [task-35-failure-cooldown.md](./task-35-failure-cooldown.md) | Failure cooldown (R22) | nothing |
| [task-36-model-discovery.md](./task-36-model-discovery.md) | Model discovery | nothing |
| [task-37-token-usage.md](./task-37-token-usage.md) | Token usage metrics and panel | nothing |
| [task-38-machine-id-recycle.md](./task-38-machine-id-recycle.md) | Experimental machine-id recycle | nothing |
| [task-39-docs-sweep.md](./task-39-docs-sweep.md) | Docs sweep | Tasks 30–38 |
| [task-40-async-dashboard-redesign.md](./task-40-async-dashboard-redesign.md) | Async dashboard redesign | Tasks 33, 37 |

## Task ordering summary

```
Task 0 → Task 1 → Task 2 → Task 3 → Task 4 → Task 5 → Task 6 → Task 7 → Task 8 → Task 9
Task 0 → Task 10 → Task 11 → Task 12 → Task 13 → Task 14
Task 9 + Task 14 → Task 15 → Task 16
Task 4 + Task 5 → Task 17 → Task 18 → Task 19 → Task 20 → Task 21 → Task 22
{23,24,25,26} → 27 → 28 → 29
{30,31,32,33,34,35,36,37,38} → 39
32 → 33
33 + 37 → 40
```

Tasks 10–14 (frontend) can run in parallel with Tasks 2–9 (backend) after Task 0 and Task 7 are done.
Tasks 17–22 add the gateway data plane; Task 18 also depends on Task 6 (metrics).
Tasks 23–26 are parallel; Task 27 depends on Task 26 or a manual proxy, Task 28 depends on Task 27, and Task 29 depends on Tasks 23–28.
Tasks 30–38 are independent except Task 33 depends on Task 32; Task 37's frontend panel follows its backend work; Task 38 runs after T30/T37 gateway/engine tracking; all feed Task 39. Task 40 builds on the Task 33 and Task 37 panels.

*End of task list.*

## Related

- Parent index: [../README.md](../README.md)
- [../business-rules/README.md](../business-rules/README.md)
- [../architecture/README.md](../architecture/README.md)
- [../decisions/README.md](../decisions/README.md)
- [AGENTS.md](../../../AGENTS.md)
