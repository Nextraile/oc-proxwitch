# Task 24 — Client version and default model

**Depends on:** nothing
**References:** D2, D5, R20

## Deliverables

- Add `OPENCODE_CLIENT_VERSION` (default `2.6.7`) and `OPENCODE_DEFAULT_MODEL` (default `big-pickle`) to `backend/internal/config/config.go`, `config_test.go`, and `.env.example`.
- Wire `OPENCODE_CLIENT_VERSION` into `UpstreamOptions.ClientVersion` in `backend/cmd/rotator/main.go`; the environment value wins over `x-opencode-version`, `User-Agent`, and internal fallback in `selectVersion`.
- Wire `OPENCODE_DEFAULT_MODEL` as the probe fallback model only; client request bodies are not rewritten.
- Add/adjust tests in `backend/internal/gateway/`:
  - `TestLoadClientVersionDefaultAndOverride`
  - `TestLoadDefaultModelDefaultAndOverride`
  - `TestSelectVersionEnvOverridesRequestHeader`
  - `TestProbeUsesConfiguredDefaultModel_R20`
- Update gateway headers/probe tests and config/env documentation as needed.

## Acceptance Criteria

- Config defaults are `OPENCODE_CLIENT_VERSION=2.6.7` and `OPENCODE_DEFAULT_MODEL=big-pickle` (D2, D5).
- A request carrying `x-opencode-version: 2.0.0` receives the configured environment client version, not the header value (D2).
- Large-body probes use the configured default model fallback while the client request model is preserved (D5, R20).
- `make test` passes and the new tests pass.
- No changes to `api/openapi.yaml` or management API behavior.
