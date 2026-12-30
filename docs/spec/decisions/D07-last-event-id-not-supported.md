# D07 — `Last-Event-ID` not supported

## Context

`EventSource` sends `Last-Event-ID` on reconnect. Supporting replay requires an event buffer.

## Decision

Not supported. On reconnect, clients refetch state via `GET`.

## Rationale

Simpler, no buffer, dashboard already refetches on reconnect. Sufficient for MVP.
