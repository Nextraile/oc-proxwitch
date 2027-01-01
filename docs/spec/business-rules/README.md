# Business Rules

> **Status:** v1.4
> **Scope:** Local MVP, no authentication required
> **Related documents:** [`architecture/README.md`](../architecture/README.md), [`decisions/README.md`](../decisions/README.md), [`openapi.yaml`](../../../api/openapi.yaml)

Domain rules R1–R22 for the IP rotator, grouped by topic, with reference tables and flows.

## Contents

| File | Description |
| :--- | :--- |
| [actors-and-objects.md](./actors-and-objects.md) | Actors and business objects |
| [ip-and-rotation.md](./ip-and-rotation.md) | Rules R1–R4: active IP and rotation |
| [flagging.md](./flagging.md) | Rules R5–R10: failure blame, burn reasons and TTL |
| [triggers-and-search.md](./triggers-and-search.md) | Rules R11–R15: triggers, candidate search and validation |
| [timeout.md](./timeout.md) | Rule R16: timeout backoff |
| [async-and-startup.md](./async-and-startup.md) | Rules R17–R18: async wait bound and non-blocking startup |
| [retry-and-probe.md](./retry-and-probe.md) | Rules R19–R22: bounded retry loop, probe-first large bodies, body buffering limit, failure cooldown |
| [reason-enum.md](./reason-enum.md) | Reason enum |
| [ttl-defaults.md](./ttl-defaults.md) | TTL defaults |
| [runtime-defaults.md](./runtime-defaults.md) | Runtime numeric defaults |
| [manual-rotation-convention.md](./manual-rotation-convention.md) | Manual rotation convention |
| [revision-history.md](./revision-history.md) | Revision history |
| [flows/README.md](./flows/README.md) | Rotation and timeout flows |

## Rules

| Rule | Description | File |
| :--- | :--- | :--- |
| R1 | Single active IP at a time. | [ip-and-rotation.md](./ip-and-rotation.md) |
| R2 | A candidate IP is valid only if it satisfies two conditions. | [ip-and-rotation.md](./ip-and-rotation.md) |
| R3 | In-flight requests are not moved to a new IP, unless the old IP is detected invalid mid-process. | [ip-and-rotation.md](./ip-and-rotation.md) |
| R4 | Rotation is serial. | [ip-and-rotation.md](./ip-and-rotation.md) |
| R5 | Only failures attributable to the IP burn the IP. | [flagging.md](./flagging.md) |
| R6 | Every burned IP has a reason. | [flagging.md](./flagging.md) |
| R7 | TTL is variable per reason — not uniformly 24 hours. | [flagging.md](./flagging.md) |
| R8 | A burned IP must not be selected as a candidate. | [flagging.md](./flagging.md) |
| R9 | The burn list is purged automatically after each entry's TTL expires. | [flagging.md](./flagging.md) |
| R10 | Manual purge is available. | [flagging.md](./flagging.md) |
| R11 | Rotation triggers are reactive, manual, and one startup trigger; no periodic rotation. | [triggers-and-search.md](./triggers-and-search.md) |
| R12 | Minimum interval between requests to the egress source. | [triggers-and-search.md](./triggers-and-search.md) |
| R13 | Candidate search continues until valid or max attempts is reached. | [triggers-and-search.md](./triggers-and-search.md) |
| R14 | No token-consuming health checks; probe-first exception (R20) and opt-in rotation-time trace exception. | [triggers-and-search.md](./triggers-and-search.md) |
| R15 | No account signal. | [triggers-and-search.md](./triggers-and-search.md) |
| R16 | Timeout does not burn the IP immediately. | [timeout.md](./timeout.md) |
| R17 | Async rotation wait bound. | [async-and-startup.md](./async-and-startup.md) |
| R18 | Startup is non-blocking. | [async-and-startup.md](./async-and-startup.md) |
| R19 | Retry loop is bounded by failed candidate attempts. | [retry-and-probe.md](./retry-and-probe.md) |
| R20 | Probe-first for large request bodies. | [retry-and-probe.md](./retry-and-probe.md) |
| R21 | Body buffering limit for retry. | [retry-and-probe.md](./retry-and-probe.md) |
| R22 | Failure cooldown after a failed rotation. | [retry-and-probe.md](./retry-and-probe.md) |

*End of specification.*

## Related

- Parent index: [../README.md](../README.md)
- [../architecture/README.md](../architecture/README.md)
- [../decisions/README.md](../decisions/README.md)
- [../../../api/openapi.yaml](../../../api/openapi.yaml)
