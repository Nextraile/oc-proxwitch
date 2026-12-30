# D11 — `manual` as burn reason

## Context

Manual rotation with `burn-current: true` needs a reason for the burn list.

## Decision

`manual` is a first-class reason with its own TTL (`TTL_MANUAL`, default 24h).

## Rationale

User-initiated burn is semantically distinct from automatic detection; separate TTL allows independent configuration.
