# Contributing

## Prerequisites

- Go 1.22+
- Node.js 20+ and npm
- `warp-cli` (for WARP egress source; optional if using manual proxy list)
- `make`
- Spectral or Redocly CLI (for spec linting)

## Setup

```bash
git clone <repo>
cd oc-proxwitch
cp .env.example .env
make install        # go mod download + npm install
```

## Development

```bash
make dev-backend    # :8787
make dev-frontend   # :5173, proxies /api to :8787
```

Or with Docker:

```bash
cd docker && docker compose up
```

## Spec-first workflow

**Every API change starts with [`api/openapi.yaml`](api/openapi.yaml).**

1. Edit [`api/openapi.yaml`](api/openapi.yaml) first.
2. Run `make lint-spec` — must pass.
3. Regenerate types: `make generate` (backend types + frontend `schema.d.ts`).
4. Update handler (hand-written) to match the new spec.
5. Add or update contract tests.
6. Commit spec + code together.

**Do not** edit handlers first and update the spec later. CI will fail the
contract test if they diverge.

## SRP boundaries

Module map and dependency direction are in [`docs/spec/architecture/module-map.md`](docs/spec/architecture/module-map.md).
Boundaries are enforced by `depguard` (golangci-lint). Forbidden imports fail
CI.

If you genuinely need a new module, update [`architecture/README.md`](docs/spec/architecture/README.md) first in a
separate commit, then add the module.

## Tests

```bash
make test           # all
go test ./...       # backend only
cd frontend && npm test  # frontend only
```

Test naming convention: reference the business rule when applicable, e.g.,
`TestSearchContinuesOnBurnedCandidate_R13`.

## Branch conventions

Delete branch after merge. Rebase on `main` before opening PR; do not merge `main` into the branch.
Format: `<type>/<scope>-<short-slug>`

- `type`: `feat`, `fix`, `docs`, `test`, `refactor`, `chore`, `spec`
- `scope`: module or area (e.g., `pool`, `rotation`, `api`, `sse`, `docs`)
- `short-slug`: 2–5 lowercase words, hyphenated

Examples:
- `fix/rotation-min-interval-r12`
- `spec/burned-ips-add-manual-reason`

## Commit conventions

Format: `<type>(<scope>): <subject>`
Types: `feat`, `fix`, `docs`, `test`, `refactor`, `chore`, `spec`.
Examples:
- `spec(burned-ips): add manual reason to filter enum`
- `feat(pool): add TTL-based auto-purge (R9)`

One commit = one logical change. Each commit must pass `make test`.

## Pull requests

- Ensure CI passes: `lint-spec`, `test`, `build`.
- Title: `<type>(<scope>): <short-slug>` (same as commit)
- Description: Use this template. Keep it short; fill every section or write "n/a".

```markdown
## What

One-paragraph summary of the change.

## Why

Link to the task ([`docs/spec/tasks/README.md`](docs/spec/tasks/README.md)), [business rules](docs/spec/business-rules/README.md) (R#), or [decisions](docs/spec/decisions/README.md) (D#). One or two sentences.

## How

Bullet list of notable implementation choices, if any. Skip trivial
changes.

## Breaking changes

List any breaking API or behavior changes.
```
  
## Verification

All passes: `make test`, `make lint-spec`, `make check-docs` (if docs changed), Negative tests run for CI checks (if CI changed)

## Adding dependencies

- Justify in the commit message why the dependency is needed.
- Prefer stdlib when possible.
- For Go: run `go mod tidy` and commit `go.sum`.
- For frontend: document the reason in the PR.

## Code style

- Go: `gofmt` + `golangci-lint` (config in `.golangci.yml`).
- Frontend: ESLint + Prettier (config in `frontend/.eslintrc`).
- Run `make lint` before committing.

## Reporting issues

Open an issue with:
- What you expected
- What happened
- Relevant logs or error messages
- The business rule or decision that seems violated (if applicable)

## Documentation changes

Documentation governance and the documentation PR checklist live in [`docs/README.md`](docs/README.md). Follow the [documentation PR checklist](docs/README.md#pr-checklist-for-documentation-changes) before changing documentation.

## License

[MIT](LICENSE)
