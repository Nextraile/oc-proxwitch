# D09 — Startup is non-blocking (R18)

## Context

Gateway must obtain first IP from egress source. Options: block until ready, or listen immediately.

## Decision

Listen immediately. `active-ip` is nullable until first IP. Requests before readiness receive `503` with `retry-after`.

## Rationale

Dashboard remains responsive during startup; no blocking. `503` is the standard "try again later" signal.
