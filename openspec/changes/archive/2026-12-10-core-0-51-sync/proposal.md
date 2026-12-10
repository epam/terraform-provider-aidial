# Proposal

## Why

DIAL Core 0.51.0 is released. Comparing its OpenAPI document with the checked-in 0.50.9 one shows additions to resources the provider already manages: `analyticsSecured` on models, interceptors, toolsets, applications and aliases, `resource_dependencies` on applications, `budget` on keys, `router` as an alias presentation and the `MODERATION` and `TRANSCRIPTION` model types.

## What Changes

- Refresh `openapicore/` to tag 0.51.0 and the default Core image in `scripts/core.sh`; move `stub/docker-compose.yml` from 0.48.1 to 0.51.0.
- Add optional, computed `analytics_secured` to `aidial_model`, `aidial_interceptor`, `aidial_toolset`, `aidial_application`, `aidial_alias` and their data sources (and `aidial_file_model`).
- Add `resource_dependencies` to `aidial_application` and its data sources, and `budget` (`cost_object`, `policy`) to `aidial_key`.
- Accept `present_as = "router"` and `routers/<name>` targets on `aidial_alias`, with the kind check left loose.
- Mention `MODERATION` and `TRANSCRIPTION` in the `aidial_model.type` description; `type` was never validated.

Out of scope, each its own follow-up change: routers, plugins, packages, policies and budgets as resources.

## Capabilities

### New Capabilities

- `core-0-51-fields`: the 0.51.0 additions above, except the alias presentation.

### Modified Capabilities

- `alias-resource`: `present_as` and `target_path` accept routers.

The older specs `openspec/model-schema` and `openspec/file-model-schema` live outside `openspec/specs/`, so they are edited directly during apply.

## Impact

- Code: `internal/client/*.go`, `internal/provider/*` (resources, data sources, `application_nested.go`, `key_resource.go`), tests, `tests/integration/`, docs and `CHANGELOG.md`.
- Risk: no live Core 0.51.0 was available when this was written, so the JSON key casing of `analytics_secured` on toolsets and applications, whether Core echoes a default, and whether Core accepts `analyticsSecured` on a stored alias are unverified (tasks 3.x).
