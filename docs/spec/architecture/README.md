# Architecture

> **Status:** Final v1.1
> **Related documents:** [`business-rules/README.md`](../business-rules/README.md), [`decisions/README.md`](../decisions/README.md), [`openapi.yaml`](../../../api/openapi.yaml)

Architecture design of the IP rotator: monorepo layout, backend module map, runtime models and deployment.

## Contents

| File | Description |
| :--- | :--- |
| [monorepo-layout.md](./monorepo-layout.md) | Monorepo layout |
| [module-map.md](./module-map.md) | Backend SRP — module map |
| [dependency-direction.md](./dependency-direction.md) | Dependency direction, boundary rules and repository placement |
| [async-rotation.md](./async-rotation.md) | Async rotation model |
| [gateway.md](./gateway.md) | Gateway data plane: forward, retry/probe, streaming |
| [sse.md](./sse.md) | Real-time observability — SSE |
| [frontend.md](./frontend.md) | Frontend structure |
| [deployment.md](./deployment.md) | Deployment — always separate |
| [spec-first-workflow.md](./spec-first-workflow.md) | Spec-first workflow |
| [database.md](./database.md) | Database |
| [test-strategy.md](./test-strategy.md) | Test strategy |
| [upstream-contract.md](./upstream-contract.md) | Upstream contract |

*End of architecture document.*

## Related

- Parent index: [../README.md](../README.md)
- [../business-rules/README.md](../business-rules/README.md)
- [../decisions/README.md](../decisions/README.md)
- [../../../api/openapi.yaml](../../../api/openapi.yaml)
