# Agents

Behavioral rules for AI agents working in this repository. For project knowledge, use the navigation table below or check the documentation.

## Non-negotiables

Violating any of these is a bug, even if tests pass. If a task seems to
require violating one, STOP and report the conflict — do not proceed.

1. **Spec-first.** Edit `api/openapi.yaml` BEFORE code. Types and validator
   middleware are generated; handlers are hand-written — never generate
   handlers from the spec.

2. **No probe requests to verify IP.** An IP is validated only by
   retrying a real user request. Never send a standalone probe to OpenCode.

3. **No periodic rotation.** An IP stays active until burned. Do not
   add a background rotation timer.

4. **No account-level fallback.** Free-tier limits are per-IP.
   Repeated failures after rotate + retry go to the client.

5. **SRP boundaries.** Do not merge modules or add cross-module shortcuts.
   Forbidden imports fail CI (depguard). If a new module is genuinely
   needed, update `docs/spec/architecture/` first in a separate commit.

6. **Separate deployment.** No `embed.FS` for frontend assets.

7. **Scope discipline.** Do not add features not in `docs/spec/tasks/`
   without updating the task list first. Do not modify `api/openapi.yaml`
   without a corresponding task. Do not "fix" a business rule because it
   seems wrong — report it instead.
- **R14 exceptions**: probe-first large bodies (R20) and opt-in rotation-time Cloudflare trace (`WARP_VERIFY_TRACE`, Task 34) are allowed; standalone health checks and OpenCode probes remain prohibited. Do not flag these as R14 violations.

## Where to find things

Read before acting. Do not rely on memory of previous sessions.

| Need | Go here |
| :--- | :--- |
| Project overview, quickstart | [`README.md`](README.md) |
| Business rules (R#) | [`docs/spec/business-rules/README.md`](docs/spec/business-rules/README.md) |
| Module map & boundaries | [`docs/spec/architecture/README.md`](docs/spec/architecture/README.md) |
| Decisions & rationale (D#) | [`docs/spec/decisions/README.md`](docs/spec/decisions/README.md) |
| Task being executed | [`docs/spec/tasks/README.md`](docs/spec/tasks/README.md) |
| Documentation governance & index | [`docs/README.md`](docs/README.md) |
| Contribution workflow | [`CONTRIBUTING.md`](CONTRIBUTING.md) |
| API contract | [`api/openapi.yaml`](api/openapi.yaml) |
| Env vars | [` .env.example`](.env.example) |

## Commands

- `make test` — backend + frontend + contract tests
- `make lint-spec` — validate `api/openapi.yaml`
- `make build` — build both
- `make dev-backend` — backend on `:8787`
- `make dev-frontend` — frontend on `:5173`

## Finishing a task

- All acceptance criteria pass
- `make test` passes
- `make lint-spec` passes
- No new modules outside `docs/spec/architecture/`
- No forbidden imports (depguard)
- Tests reference business rules when applicable (e.g., `_R13`)

## When ambiguous

Re-read the relevant business rule and decision first. If still ambiguous:
STOP and report. A wrong guess that passes tests is worse than a stopped task.

## Documentation

- Check file first; never/avoid restating information already documented. Do not duplicate content unnecessarily.

## If you're main agent

- Review completed tasks to ensure compliance with business rules, decisions, and architectural boundaries.

