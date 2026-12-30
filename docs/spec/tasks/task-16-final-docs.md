# Task 16 — Final documentation

**Depends on:** Task 15

## Deliverables
- Finalize [`README.md`](../../../README.md) with quickstart, env var table, troubleshooting
- `docs/adr/` — copy decisions from [`decisions/README.md`](../decisions/README.md) into individual ADR files (optional for MVP)
- Verify all [`.env.example`](../../../.env.example) vars are documented
- Verify [`CONTRIBUTING.md`](../../../CONTRIBUTING.md) matches actual workflow

## Acceptance Criteria
- New developer can follow README to get both services running locally
- All env vars in [`.env.example`](../../../.env.example) are referenced in [`README`](../../../README.md) or `config.go`
- CI runs `make lint-spec`, `make test`, `make build` and passes
