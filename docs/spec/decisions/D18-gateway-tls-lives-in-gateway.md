# D18 — Upstream TLS configuration lives in gateway

## Context

The gateway must reproduce the upstream client's TLS and HTTP fingerprint, while egress providers own only routing a connection through an IP (WARP or a proxy). The TLS profile depends on the client version sent to OpenCode, not on the egress source.

## Decision

Upstream TLS configuration and fingerprint profiles live in `gateway`, not in `egress`.

## Rationale

TLS fingerprint is specific to OpenCode, not to the egress source. Keeping it in gateway lets every egress provider expose only a `Lease` dialer and keeps upstream protocol details out of egress adapters.

## Timeout and overflow boundaries

Timeout retry semantics (R16 within an R19/R20 candidate attempt) and the non-replayable oversized-body boundary (R21) live in the gateway retry loop because they depend on buffered request bodies and streaming state; egress providers only route connections. See [`../business-rules/retry-and-probe.md`](../business-rules/retry-and-probe.md).
