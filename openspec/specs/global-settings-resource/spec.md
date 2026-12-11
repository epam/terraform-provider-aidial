# global-settings-resource Specification

## Purpose

Manage the DIAL Core global settings (`/v1/settings/{bucket}/global`, a preview API) through the `aidial_global_settings` resource and data source.

## Requirements

### Requirement: Global settings client methods

`internal/client/global_settings.go` SHALL provide `GetGlobalSettings(ctx, bucket)`, `SaveGlobalSettings(ctx, bucket, settings)` and `DeleteGlobalSettings(ctx, bucket)`, following the existing client conventions. The path segment after the bucket is always `global`. The body SHALL use the camelCase keys of the `GlobalSettings` schema and omit unset fields.

#### Scenario: Request conventions
- **WHEN** any global settings method calls the API
- **THEN** it sends the `Api-Key` header and does not use ETag, `If-Match` or `If-None-Match` headers

#### Scenario: Not found
- **WHEN** `GetGlobalSettings` receives `404`
- **THEN** it returns `nil, nil`

#### Scenario: Idempotent delete
- **WHEN** `DeleteGlobalSettings` receives `404`
- **THEN** it returns success

### Requirement: aidial_global_settings identity

The resource SHALL expose `id` (computed, `<bucket>/global`) and `bucket` (required, only `platform`, replace on change). It SHALL NOT have a `path` attribute: the settings are a singleton and Core accepts only the path `global`. Import SHALL take the bucket name (`terraform import aidial_global_settings.x platform`) and reject any other ID.

#### Scenario: Unsupported bucket
- **WHEN** `bucket` is not `platform`
- **THEN** validation fails at plan time

#### Scenario: Import
- **WHEN** the import ID is `platform`
- **THEN** `id` is `platform/global` and the next read fills the state

#### Scenario: Import with a path
- **WHEN** the import ID is `platform/global`
- **THEN** the import fails and names the expected ID

### Requirement: aidial_global_settings attributes

All attributes except `id` and `bucket` SHALL be optional and computed, because DIAL Core 0.51.0 fills in a default for everything it is not sent (empty lists, schedule `00:00` `UTC` `Mon`, spending mode `off` with cost object `ORG`, `auto_budget_selection` true and `budget_mandatory` false). The nested attributes of `rate_limit_schedule` and `spending_limits` are optional and computed too. Planned values use `UseStateForUnknown`.
- `global_interceptors`: list of strings (order kept).
- `retriable_error_codes`: set of integers.
- `rate_limit_schedule`: object of `reset_time`, `timezone` (an IANA id) and `week_start_day` (`Mon`..`Sun`).
- `spending_limits`: object of `default_cost_object`, `mode` (`off`, `shadow`, `enforce`), `auto_budget_selection` and `budget_mandatory`.
- `analytics`: object with `secured_subject`, a list of rules. `function` (`TRUE`, `FALSE`, `EQUAL`, `CONTAIN`, `REGEX`) and `source` are required, `targets` (list of strings) is optional. DIAL Core answers 400 to a rule without a function or source, and to `EQUAL`, `CONTAIN` or `REGEX` without targets; the provider does not check targets.

#### Scenario: Invalid enum
- **WHEN** `week_start_day`, `mode` or `function` is not one of the listed values
- **THEN** validation fails at plan time

#### Scenario: Nothing configured
- **WHEN** only `bucket` is configured
- **THEN** the state holds the defaults DIAL Core returns and a re-plan shows no change

### Requirement: Null versus empty

A field the API returns SHALL be stored as returned. A field the API omits SHALL be null. The exception is a rule's `targets`: a configured empty list stays as configured when the API omits it. An empty list the API returns SHALL be an empty list.

#### Scenario: Configured empty list
- **WHEN** `retriable_error_codes = []` is configured
- **THEN** state holds an empty set and a re-plan shows no change

### Requirement: Create, update and delete

Create and update SHALL PUT the document and re-read it with GET, and fail if the read returns 404. A read that returns 404 SHALL remove the resource from state. Delete SHALL call `DELETE` and treat 404 as success. The PUT replaces the whole document, so settings the provider does not model are dropped.

#### Scenario: Drift
- **WHEN** the document is deleted out of band
- **THEN** the next refresh removes the resource from state

### Requirement: aidial_global_settings data source

The data source SHALL take a required `bucket` (only `platform`) and expose the settings attributes as computed, plus `id`. A 404 SHALL be an error.

#### Scenario: Missing
- **WHEN** Core returns 404
- **THEN** the data source fails with an error
