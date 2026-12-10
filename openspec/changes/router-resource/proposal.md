# Proposal

## Why

DIAL Core 0.51.0 adds routers (`/v1/routers/{bucket}/{path}`), and `aidial_alias` can already point at `routers/<name>`, but the provider cannot create, read or look up a router. Users have to manage routers outside Terraform.

## What Changes

- Add resource `aidial_router`, modelled on `aidial_interceptor` because Core's router API behaves like it (checked against Core 0.51.0): camelCase JSON, `bucket` is `platform` only, `path` is a single segment. A router declares `interfaces`, not an `endpoint` (Core answers 422 to an `endpoint`), so there is no `endpoint` attribute.
- Add `application_type_schema_id` and `application_properties` (set together), `resource_dependencies` and `editor_url`, which Core's `Router` has, and the new `mode` (`proxy` or `decision`) and `decision` (`body`, `max_decisions`, `timeout_ms`).
- Add data sources `aidial_router` (by `bucket`/`path`) and `aidial_file_router` (by name, from `/v1/admin/config/file/routers/{name}`).
- Resource and data source descriptions say the Core router API is a preview (`x-preview`) and may change.
- Add examples, unit and acceptance tests, an integration manifest (one `proxy` router, one `decision` router), regenerated `docs/` and a `CHANGELOG.md` entry.
- Not changed: `aidial_alias` keeps its loose `routers/<name>` check and gets no existence validation.

## Capabilities

### New Capabilities
- `router-resource`: the `aidial_router` resource, its client methods and the `aidial_router` data source.
- `file-router-data-source`: the `aidial_file_router` data source for static-config routers.

### Modified Capabilities
- `core-client-requests`: router path parameters are encoded as single segments, like interceptors.

## Impact

- New: `internal/client/router.go`, `internal/provider/router_resource.go`, `router_data_source.go`, tests, `examples/`, `tests/integration/`.
- Touched: `internal/provider/provider.go` (registration), `CHANGELOG.md`, `docs/`. The application code is not changed.
- Needs a DIAL Core that serves routers (0.51.0 or newer). Existing configurations are unaffected.
