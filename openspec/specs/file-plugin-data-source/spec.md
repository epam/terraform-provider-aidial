# file-plugin-data-source Specification

## Purpose

Let Terraform configurations read a plugin defined in DIAL Core's static configuration, which has no bucket or path and cannot be managed through the API.

## Requirements

### Requirement: File plugin client method
`internal/client/plugin.go` SHALL provide `GetFilePlugin(ctx, name)` against `GET /v1/admin/config/file/plugins/{name}`. It SHALL return the plugin, or `nil` when it does not exist (404). There is no save or delete method, because the endpoint is read-only.

#### Scenario: Plugin found
- **WHEN** GET returns a plugin body with `pluginId`, `settings` and metadata
- **THEN** the method returns the plugin decoded and ignores the metadata

#### Scenario: Plugin not found
- **WHEN** the API returns 404
- **THEN** the method returns nil without an error

#### Scenario: Request conventions
- **WHEN** the method calls the API
- **THEN** it sends the `Api-Key` header and percent-encodes `name` as one path segment

### Requirement: aidial_file_plugin data source
The provider SHALL expose data source `aidial_file_plugin` with `name` (required, non-empty) and the computed attributes `plugin_id`, `settings` and `url` (`dial-plugin://<name>`). A missing plugin SHALL produce an error diagnostic naming it.

#### Scenario: Data source registration
- **WHEN** provider data sources are registered
- **THEN** `aidial_file_plugin` is included alongside `aidial_plugin`

#### Scenario: Existing plugin
- **WHEN** the static-config plugin exists
- **THEN** `plugin_id`, `settings` and `url` are populated

#### Scenario: Missing plugin
- **WHEN** the API returns 404
- **THEN** the data source fails with a not-found diagnostic

#### Scenario: Name required
- **WHEN** `name` is omitted or empty
- **THEN** validation fails at plan time
