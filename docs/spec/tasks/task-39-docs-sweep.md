# Task 39 — Docs sweep

**Depends on:** Tasks 30–38
**References:** R11, R14, R15, R22

## Deliverables

- Update `docs/spec/architecture/deployment.md` for T30–T38 behavior and operational endpoints.
- Update `docs/spec/architecture/upstream-contract.md` for model discovery, trace, and streaming behavior.
- Update `docs/spec/business-rules/retry-and-probe.md` for R22.
- Preserve `docs/spec/business-rules/revision-history.md` at v1.4; v1.3 already covers R11, so do not copy the stale v1.3 reference or downgrade revision history.
- Update `docs/operations/e2e-verification.md` for health, usage, and diagnostics checks.
- Update `docs/spec/tasks/README.md` for Tasks 30–38 plus Task 39.
- Update `.env.example` env comments and `README.md`.
- Update `AGENTS.md` only if a new non-negotiable emerges.

## Acceptance Criteria

- `make check-docs` and `make test` pass.
- Every `.env.example` key is documented in `README.md`; internal links resolve.
- Limits hold: `AGENTS.md ≤80`, `README.md ≤200`, `CONTRIBUTING.md ≤150`, `docs/**/*.md ≤300`.
- No `api/openapi.yaml` change.
