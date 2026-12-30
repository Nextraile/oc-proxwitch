# D16 — `note` field on manual rotation

## Context

User may want to record why a manual rotation was triggered.

## Decision

Optional `note` string, max 500 chars, stored with rotation job.

## Rationale

Cheap audit trail; helps debugging; max length prevents abuse.
