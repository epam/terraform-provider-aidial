# Proposal

## Why

DIAL Core 0.51 serves a plugin API (`/v1/plugins/{bucket}/{path}`, `x-preview`): a plugin is a named instance of plugin code that Core loads from a jar at start, stored as `{pluginId, settings}`. A model, application or interceptor hands its requests to one with a `dial-plugin://<name>` base URL in an `interfaces` entry. The provider can already set that `base_url` (it is a plain string), but it cannot create, read or look up the plugin it names, so a configuration cannot declare the plugin and the deployment that uses it together, or order them.

The 0.51.0 changelog entry listed plugins among the Core 0.51 features the provider did not manage yet. Routers, packages and policies are done; plugins are next.

## What Changes

- Add resource `aidial_plugin` and data source `aidial_plugin` (by `bucket`/`path`) for `PUT|GET|DELETE /v1/plugins/{bucket}/{path}`.
- Add data source `aidial_file_plugin` (by name) for `GET /v1/admin/config/file/plugins/{name}`, the plugins in Core's static configuration.
- Attributes of `aidial_plugin`: `plugin_id` (required, non-empty; sent as `pluginId`), `settings` (optional free-form JSON object, a Terraform dynamic attribute handled like `defaults`), and computed `url` (`dial-plugin://<path>`), for use in an `interfaces` entry's `base_url`.
- `bucket` is `platform` only and `path` is a single name without `/`, matching Core's `^[A-Za-z0-9._%:@\[\]()-]+$`. Both force replacement. The provider never sends `name` or the deprecated `type` field.
- Core checks `pluginId` and `settings` against the plugin code on every write: an id no loaded code declares, or settings the code rejects, is Core's 422, shown verbatim.
- The descriptions say the plugin API is a preview and may change, and that Core ships no plugin code of its own.
- Make the ephemeral test Core (`tests/core/docker-compose.yml`, shared by CI, `make test-integration` and `make testacc`) accept plugin entities although it loads no plugin code, by enabling Core's `config.write.softValidation`.
- Add examples, unit and acceptance tests, an integration manifest, regenerated `docs/`, and `CHANGELOG.md`, `AGENTS.md` and `CONTRIBUTING.md` entries.

Out of scope, each its own follow-up: a data source for `GET /v1/admin/plugin-providers` (the loaded plugin code, with settings schemas), the plugin metadata listing (`/v1/metadata/plugins/...`), modeling the `dial-plugin://` scheme as a typed attribute of `interfaces`, building or mounting a real plugin jar in the test Core, and the deprecated `type` alias of `pluginId`.

## Capabilities

### New Capabilities

- `plugin-resource`: the `aidial_plugin` resource and data source and the plugin client methods.
- `file-plugin-data-source`: the `aidial_file_plugin` data source and its client method.

### Modified Capabilities

- `core-client-requests`: plugin methods follow the shared request conventions.
- `local-ephemeral-core`: the test Core accepts plugin entities without plugin code.

The older `openspec/resource-identity/spec.md` lives outside `openspec/specs/`, so it is edited directly during apply if it lists resources.

## Impact

- New: `internal/client/plugin.go`, `internal/provider/plugin_resource.go`, `plugin_data_source.go` (with `aidial_file_plugin`), tests, `examples/`, `tests/integration/tf_aidial_integration_plugin.tf`.
- Touched: `internal/provider/provider.go`, `internal/provider/identity_test.go`, `tests/core/docker-compose.yml`, `CHANGELOG.md`, `AGENTS.md`, `CONTRIBUTING.md`, `docs/`.
- Observed on a live Core 0.51.10, not only read from the contract: `bucket` other than `platform` answers 404; a nested path or one with a space answers 400; `pluginId` is required (400 when absent or blank); `settings` must be an object and any other field, `name` included, is a 400; an unknown `pluginId` is a 422 unless `config.write.softValidation` is on, in which case it is stored and reads back with `status: valid`; an omitted `settings` reads back as `{}`; the legacy `type` is accepted and returned as `pluginId`; deleting a plugin that a model still names succeeds (204).
- Risk: `softValidation` is a global setting of the test Core, so it may also relax checks that existing acceptance tests rely on (for example the alias target-kind check). The suites must be run with it on before the change is done; if one breaks, the fallback is a real plugin jar (design.md).
- Compatibility: additive. Needs a DIAL Core that serves the preview plugin API (0.51.0 or newer; probed on 0.51.10 only).
