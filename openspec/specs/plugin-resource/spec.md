# plugin-resource Specification

## Purpose

Defines the `aidial_plugin` resource and data source and the plugin client methods: a named instance of plugin code with its settings, stored in DIAL Core's preview plugin API and referred to by a `dial-plugin://<name>` base URL.

## Requirements

### Requirement: Plugin client methods
`internal/client/plugin.go` SHALL provide `GetPlugin(ctx, bucket, path)`, `SavePlugin(ctx, bucket, path, plugin)` and `DeletePlugin(ctx, bucket, path)`. The body SHALL carry `pluginId` and, when set, `settings`. It SHALL NOT send `name` or the deprecated `type`.

#### Scenario: PUT response
- **WHEN** `SavePlugin` succeeds
- **THEN** the resource re-reads via GET, because PUT returns only `{"name": ...}`

#### Scenario: Plugin not found
- **WHEN** `GetPlugin` receives `404`
- **THEN** it returns `nil, nil`

#### Scenario: Idempotent delete
- **WHEN** `DeletePlugin` receives `404`
- **THEN** it returns success

#### Scenario: Extra fields on GET
- **WHEN** GET returns `name` and `status` next to `pluginId` and `settings`
- **THEN** the extra fields are ignored

#### Scenario: API error
- **WHEN** a request returns another non-2xx status
- **THEN** the error includes the status and body, so Core's 400 and 422 messages reach the user

### Requirement: aidial_plugin identity
The provider SHALL expose resource `aidial_plugin` with `id` (computed, `<bucket>/<path>`), `bucket` (required, only `platform`, replace on change) and `path` (required, non-empty, replace on change). See `resource-identity`.

#### Scenario: Unsupported bucket
- **WHEN** `bucket` is not `platform`
- **THEN** validation fails at plan time

#### Scenario: Immutable identity
- **WHEN** `bucket` or `path` changes
- **THEN** Terraform plans replacement

### Requirement: aidial_plugin attributes
The resource SHALL have required `plugin_id` (non-empty string, sent as `pluginId`), optional `settings` (a free-form JSON object, a dynamic attribute) and computed `url` equal to `dial-plugin://<path>`. It SHALL NOT have `name` or `type`.

#### Scenario: Empty plugin id
- **WHEN** `plugin_id` is an empty string
- **THEN** validation fails at plan time

#### Scenario: Url
- **WHEN** a plugin has path `router-a`
- **THEN** `url` is `dial-plugin://router-a`, and it can be used as an interface `base_url`

#### Scenario: Settings that are not an object
- **WHEN** `settings` is a list or a scalar
- **THEN** the apply fails with "settings must be an object" before any request is sent, as for `defaults`

### Requirement: Plugin settings state mirrors configuration
`settings` SHALL be sent exactly as configured. An unset `settings` SHALL stay null although DIAL Core returns `{}`, and a configured `{}` SHALL stay `{}`. A returned object equal to the configured one SHALL keep the configured value, so types and formatting survive read-back.

#### Scenario: Unset settings
- **WHEN** `settings` is not configured
- **THEN** no `settings` key is sent and state keeps null after apply and refresh

#### Scenario: Nested settings
- **WHEN** `settings` holds nested objects, lists, numbers and booleans
- **THEN** a re-plan after apply shows no change

#### Scenario: Settings changed outside Terraform
- **WHEN** the stored settings differ from the configured ones
- **THEN** the next plan shows the difference

### Requirement: Plugin checks are left to DIAL Core
The provider SHALL NOT check `plugin_id` against loaded plugin code or `settings` against a plugin's schema, because only DIAL Core knows what is loaded. It SHALL surface Core's 422, for an id no plugin code declares or settings the code rejects, with the response body.

#### Scenario: Unknown plugin id
- **WHEN** Core answers 422 "No plugin provider of id ... is loaded"
- **THEN** the apply fails and the message includes that text

#### Scenario: Preview and plugin code
- **WHEN** the documentation is generated
- **THEN** the resource description says the plugin API is a preview that may change and that DIAL Core ships no plugin code of its own

### Requirement: aidial_plugin lifecycle
Create and update SHALL PUT then GET and store the result. Read SHALL remove the resource from state on 404. Delete SHALL treat 404 as success. Import SHALL accept `<bucket>/<path>`.

#### Scenario: Drift
- **WHEN** the plugin is deleted outside Terraform
- **THEN** the next refresh removes it from state

#### Scenario: Import
- **WHEN** `terraform import aidial_plugin.example platform/router-a` runs
- **THEN** `bucket` and `path` are set and the next refresh fills `plugin_id`, `settings` and `url`

### Requirement: aidial_plugin data source
The provider SHALL expose data source `aidial_plugin` taking `bucket` (only `platform`) and `path` and returning `id`, `plugin_id`, `settings` and `url`. A missing plugin is an error.

#### Scenario: Plugin not found
- **WHEN** no plugin exists at the path
- **THEN** the data source fails with a "not found" error

#### Scenario: Settings in the data source
- **WHEN** the plugin has settings
- **THEN** the data source returns them as the same JSON object
