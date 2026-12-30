# D06 — R14 in async era: bounded wait (Option A)

## Context

R14 requires validation of new IP via retry of the user request. With async rotation, there's a question whether the triggering request waits.

## Options

- A. Bounded wait — the request waits up to `ROTATION_WAIT_MAX_MS` for rotation, then retries.
- B. Pure async — the request returns `503`; next request validates.

## Decision

A.

## Rationale

WARP rotation typically 1–5s, well within 15s bound. R14 stays intact. If bound exceeded, request fails but rotation continues — nothing lost. SSE pushes events during wait, so dashboard stays real-time.
