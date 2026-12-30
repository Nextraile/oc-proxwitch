# D14 — `page[size]` max 200

## Context

Pagination needs a reasonable cap to prevent abuse.

## Decision

Max 200, default 50.

## Rationale

Local MVP; 200 covers typical dashboards; default 50 balances payload size.
