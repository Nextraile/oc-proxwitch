# D12 — No `active` filter alias

## Context

Considered `filter[status]=active` as alias for `pending` OR `searching`.

## Decision

No alias. Clients do two requests if needed.

## Rationale

Simpler API; JSON:API filter values should map to real states. Two requests from dashboard is trivial.
