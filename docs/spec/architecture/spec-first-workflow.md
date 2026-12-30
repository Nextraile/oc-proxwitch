# Spec-first Workflow

```mermaid
flowchart LR
    S[api/openapi.yaml] --> L[CI: Spectral lint]
    L --> BE[oapi-codegen: types + validator middleware]
    L --> FE[openapi-typescript: schema.d.ts]
    BE --> H[hand-written handler]
    H --> CT[contract test vs spec]
    FE --> UI[Svelte components]
    UI --> E2E[Playwright smoke test]
```

**Enforced rules:**

1. Every API change starts with [`api/openapi.yaml`](../../../api/openapi.yaml) — the first PR is the spec change, not the handler.
2. CI runs lint (Spectral or Redocly) — spec must be valid and consistent with JSON:API conventions.
3. Codegen is limited:
   - Backend: `oapi-codegen` generates Go types + validator middleware. **Handlers are hand-written**, not generated.
   - Frontend: `openapi-typescript` generates `schema.d.ts` only. Wrapper is thin and hand-written.
4. Contract test: each handler is tested against [`openapi.yaml`](../../../api/openapi.yaml) — request and response must match schema.
5. SSE is not codegen — `text/event-stream` has limited OpenAPI codegen support. Spec documents event types, handler is hand-written.
