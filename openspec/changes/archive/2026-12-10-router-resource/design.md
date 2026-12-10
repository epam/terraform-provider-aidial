# Design

## Context

Probing DIAL Core 0.51.0 showed that routers behave like interceptors, not like applications: JSON is camelCase, only the `platform` bucket works (`public` answers 404), `/` in the path gives 400, and an `endpoint` is rejected ("A router declares interfaces, not endpoint"). A bare `{"mode":"proxy"}` saves. Core fills in `forwardAuthToken: false`, `maxRetryAttempts: 1` and empty `defaults`, `interceptors`, `dependencies` and `descriptionKeywords`, and returns `mode` and `decision` only when set. `application_type_schema_id` needs `application_properties` and a known schema, and `resourceDependencies` accepts delegated links only. The router endpoints are `x-preview`.

## Goals / Non-Goals

**Goals:**
- Match what Core 0.51.0 accepts, as observed.
- Leave `aidial_application` and `aidial_interceptor` unchanged.

**Non-Goals:**
- No `mode`/`decision` cross-validation, no router-existence check on `aidial_alias`.
- No `endpoint`, `mcp`, `routes` or `external_services`.

## Decisions

- **Model on the interceptor.** `router_resource.go` and the data sources follow `interceptor_resource.go`: own client struct (camelCase, `platform` only, single-segment path), minus `endpoint`, plus the router fields. Nested helpers (features, interfaces, resource dependencies) are reused. The application code is not touched, which replaces the earlier plan to refactor it.
- **Schema and properties.** Plan-time check that they come together; Core checks the rest.
- **No other client-side validation** of what Core already rejects (`mode` vs `decision`, delegated dependencies, schema existence).
- **Preview note.** In the resource and data source `MarkdownDescription`; `make docs` carries it into `docs/`.
- **Testing.** Unit tests use a fake Core that mimics the observed behavior; acceptance tests run against the real Core.

## Risks / Trade-offs

- Core's preview API may change, so the schema could need a later update. The docs say so.
- The CI Core image (`latest`) might not serve routers. Verify early, and tell the user before skipping any test.
