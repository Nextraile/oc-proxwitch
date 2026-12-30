# D08 — Reason enum without numeric suffixes

## Context

Initial names included `quota_429`, `connect_fail`, `tls_fail`.

## Decision

Renamed to `quota_exceeded`, `connection_failed`, `tls_failed`. `timeout` and `manual` unchanged.

## Rationale

Descriptive, no numeric coupling to HTTP status. Consistent noun-based naming (`quota_exceeded`, `connection_failed`, `tls_failed`).
