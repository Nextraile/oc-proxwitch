# D13 — `canceled` removed from RotationError codes

## Context

No cancel endpoint in MVP, so `canceled` would never appear.

## Decision

Removed. Enum is `[max_attempts_exhausted, egress_source_failed]`.

## Rationale

Dead code in spec. Add back if cancel endpoint is added later.
