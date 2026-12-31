# Documentation

This directory holds project knowledge: business rules, architecture,
decisions, tasks, and operations. It does NOT hold contributor workflow (that's
`CONTRIBUTING.md`), agent behavior (that's `AGENTS.md`), or API contract
(that's `api/openapi.yaml`).

## Documentation Map

Every fact has exactly one home. If you are unsure where new content
belongs, use the decision tree below.

| Doc type | Home | Purpose | Contains | Does NOT contain |
| :--- | :--- | :--- | :--- | :--- |
| Project entry point | `README.md` (root) | What the project is, quickstart | Overview, quickstart, features, config summary, troubleshooting | Architecture detail, full API reference, R# rules, rationale |
| Contributor workflow | `CONTRIBUTING.md` | How to contribute | Setup, dev workflow, test commands, commit/PR conventions, dependency policy | Business rules, architecture, API schema |
| Agent behavior | `AGENTS.md` | How agents must work | Non-negotiables, navigation map, commands, verification checklist, ambiguity protocol | Project knowledge, workflows, rule details |
| Business rules | `docs/spec/business-rules/` | What the system must do | Actors, R1–R18, enums, defaults, flows | Rationale, module structure |
| Architecture | `docs/spec/architecture/` | How the system is built | Layout, module map, boundaries, async model, SSE, deploy, DB, tests | Business rules, rationale |
| Decisions | `docs/spec/decisions/` | Why things are the way they are | ADR: context, options, decision, rationale (D1–D16) | "What" — that's architecture |
| Tasks | `docs/spec/tasks/` | Executable work items | Dependencies, deliverables, acceptance criteria | How to execute (link to AGENTS) |
| Operations | `docs/operations/` | How to verify and operate a deployment | Verification procedures, prerequisites, checklists | Business rules, API contract, rationale |
| API contract | `api/openapi.yaml` | API surface | Endpoints, schemas, error shapes, event payloads | Business narrative, rationale |
| Config reference | `.env.example` | Runtime config | Every env var with default + comment | Business rules, architecture |

## Decision Tree — where does new content go?
```markdown
New content?
├─ Behavioral constraint agents must not violate?
│  └─ AGENTS.md → Non-negotiables
├─ Contributor workflow (setup, commit, PR, dependency policy)?
│  └─ CONTRIBUTING.md
├─ Business rule (what the system must do, R#)?
│  └─ docs/spec/business-rules/<topic>.md
├─ Technical structure (how it's built, module, boundary)?
│  └─ docs/spec/architecture/<topic>.md
├─ Rationale for a past decision?
│  └─ docs/spec/decisions/D##-slug.md
├─ Work item (task, deliverable, acceptance)?
│  └─ docs/spec/tasks/task-XX-slug.md
├─ Verification or operations procedure (how to check a deployment)?
│  └─ docs/operations/<topic>.md
├─ API surface (endpoint, schema, event)?
│  └─ api/openapi.yaml
├─ Runtime config (env var)?
│  └─ .env.example
├─ User-facing overview, quickstart, features?
│  └─ README.md (root)
└─ None of the above?
   └─ STOP. Report. Do not create a new doc type without updating this table first.
```

## Single Source of Truth — declared facts

Each fact lives in exactly one place. If another file needs it, it
**references**, not copies.

| Fact | Home | Referenced from |
| :--- | :--- | :--- |
| Business rule R1–R18 | `business-rules/` | `architecture/`, `tasks/`, `AGENTS.md` (by R#) |
| Burn reason enum | `business-rules/reason-enum.md` | `api/openapi.yaml` (schema), `architecture/` |
| TTL defaults | `business-rules/ttl-defaults.md` | `.env.example`, `architecture/database.md` |
| Module list & boundaries | `architecture/module-map.md` | `AGENTS.md`, `architecture/dependency-direction.md` |
| Decision rationale (why) | `decisions/D##-slug.md` | `architecture/` (by D#) |
| Task deliverables | `tasks/task-XX-slug.md` | `architecture/`, `README.md` |
| API surface | `api/openapi.yaml` | `README.md` (link), `architecture/` |
| Env var names + defaults | `.env.example` | `README.md` (summary table), `architecture/deployment.md` |
| Commit convention | `CONTRIBUTING.md` | `AGENTS.md` (link only) |

## Update Triggers

| When this changes | Update these |
| :--- | :--- |
| Business rule R# | `business-rules/`, affected `tasks/` acceptance criteria, `api/openapi.yaml` if schema affected, `AGENTS.md` if rule becomes non-negotiable |
| Architecture decision | `architecture/`, new `decisions/D##-*.md`, superseded old D# (mark, do not delete) |
| New task | `tasks/task-XX-*.md`, `tasks/README.md` index |
| API endpoint | `api/openapi.yaml`, `architecture/` (if structure changes), `README.md` API table |
| Env var | `.env.example`, `README.md` config summary, `architecture/deployment.md` |
| Commit convention | `CONTRIBUTING.md`, `AGENTS.md` (link only — no copy) |
| Non-negotiable agent rule | `AGENTS.md`, `decisions/` if it stems from a decision |

## Naming Conventions

- ADR: `D##-slug.md`, zero-padded, slug ≤5 words, lowercase, hyphenated
- Task: `task-XX-slug.md`, zero-padded
- Business rule topic: `<topic>.md`, lowercase, hyphenated
- Directory README: `README.md` (case-sensitive)
- No timestamps, no version numbers in filenames (except ADR D#)

## Conflict Resolution

If two documents disagree, the **more specific** document wins:

1. `api/openapi.yaml` (API surface — most specific)
2. `business-rules/` (domain rules)
3. `architecture/` (technical structure)
4. `decisions/` (rationale — oldest, supersede instead of edit)
5. `README.md` (summary — must defer to all above)

When conflict is found: fix the **less specific** doc, not the specific one,
and open an issue if the conflict reveals a missing decision.

## PR Checklist for Documentation Changes

- New content is in exactly one home (decision tree above)
- No copy-paste of a fact that already lives elsewhere
- Cross-references point to the canonical home, not a sibling copy
- Internal links resolve
- If a rule changed: update trigger table applied
- If a decision changed: old D# marked superseded, not deleted
- No file exceeds limits in [Size Limits](#size-limits)

## Size Limits

Hard limits, CI-enforced by `make check-docs`. Exceeding any limit fails the check. `make check-docs` also requires every key in `.env.example` to be documented in `README.md`.

| File | Hard limit |
| :--- | :--- |
| `AGENTS.md` | 80 lines |
| `README.md` (root) | 200 lines |
| `CONTRIBUTING.md` | 150 lines |
| Any `docs/**/*.md` | 300 lines |

The line count is `wc -l` output. Blank lines and code fences count.

## Index

See subdirectories:

- [spec/](./spec/README.md) — business rules, architecture, decisions, tasks
- [operations/e2e-verification.md](./operations/e2e-verification.md) — end-to-end verification procedure
