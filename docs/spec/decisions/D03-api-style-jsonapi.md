# D03 — API style: JSON:API for resources, operational endpoints outside JSON:API

## Context

Need a consistent resource-oriented API with standard error format.

## Decision

JSON:API (`application/vnd.api+json`) for resource endpoints. `/metrics`, `/health`, `/api/v1/events` use their own media types.

## Rationale

JSON:API gives consistent envelope, error objects, links, pagination. Operational endpoints do not benefit from the envelope and are more useful in their native formats (Prometheus text, SSE stream).
