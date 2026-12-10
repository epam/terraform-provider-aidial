# router-resource Specification

## Purpose

Manage DIAL Core routers (`/v1/routers/{bucket}/{path}`) through the `aidial_router` resource and data source, so they can be created, imported and looked up from Terraform.

## Requirements

### Requirement: Router client methods

`internal/client/router.go` SHALL provide `GetRouter(ctx, bucket, path)`, `SaveRouter(ctx, bucket, path, router)` and `DeleteRouter(ctx, bucket, path)`, following the existing client conventions. The body SHALL use the camelCase keys Core returns for routers (for example `displayName` and `decision.maxDecisions`) and omit unset fields.

#### Scenario: Request conventions
- **WHEN** any router method calls the API
- **THEN** it sends the `Api-Key` header and does not use ETag, `If-Match` or `If-None-Match` headers

#### Scenario: API error
- **WHEN** a request returns a non-2xx status other than the GET/DELETE 404 cases
- **THEN** the error includes the status and response body

#### Scenario: PUT response
- **WHEN** `SaveRouter` receives a successful response
- **THEN** the body is treated as `{"name": ...}` only and the resource re-reads via GET

#### Scenario: Router not found
- **WHEN** `GetRouter` receives `404`
- **THEN** it returns `nil, nil`

#### Scenario: Idempotent delete
- **WHEN** `DeleteRouter` receives `404`
- **THEN** it returns success

### Requirement: aidial_router identity

The provider SHALL expose resource `aidial_router` with `id` (computed, `<bucket>/<path>`), `bucket` (required, only `platform`, replace on change) and `path` (required, non-empty, replace on change). DIAL Core 0.51.0 answers 404 for any other bucket and rejects `/` in the path. See `resource-identity`.

#### Scenario: Unsupported bucket
- **WHEN** `bucket` is not `platform`
- **THEN** validation fails at plan time

#### Scenario: Empty or omitted identity
- **WHEN** `bucket` or `path` is omitted, or `path` is an empty string
- **THEN** validation fails at plan time

#### Scenario: Immutable identity
- **WHEN** `bucket` or `path` changes
- **THEN** Terraform plans replacement

### Requirement: aidial_router attributes

The resource SHALL expose the attributes of `aidial_interceptor` except `endpoint`, with the same types, validators and optional/computed behavior, and add `editor_url`, `application_type_schema_id`, `application_properties` and `resource_dependencies`. A router declares `interfaces`; DIAL Core rejects an `endpoint` with 422 ("A router declares interfaces, not endpoint"), so the resource has none.

#### Scenario: No endpoint
- **WHEN** a configuration sets `endpoint`
- **THEN** validation fails because the attribute does not exist

### Requirement: Router has no application-only attributes

The resource SHALL NOT have `mcp`, `routes`, `external_services`, `allow_user_external_services`, `app_identity`, `function` or `viewer_url`, because Core's `Router` has no such fields.

#### Scenario: Unsupported application attributes
- **WHEN** a configuration sets `mcp`, `routes` or `external_services`
- **THEN** validation fails because the attribute does not exist

### Requirement: Router application type schema

`application_type_schema_id` and `application_properties` SHALL be set together or not at all, because Core rejects one without the other. Core also checks that the schema exists; the provider does not.

#### Scenario: Schema without properties
- **WHEN** only `application_type_schema_id` or only `application_properties` is set
- **THEN** validation fails at plan time

### Requirement: Router resource dependencies

`resource_dependencies` SHALL have the shape it has on `aidial_application`. DIAL Core accepts delegated links only on a router; the provider does not check that.

#### Scenario: Non-delegated link
- **WHEN** a dependency is not delegated
- **THEN** the provider sends it and DIAL Core's 422 reaches the user

### Requirement: Router mode and decision

`mode` SHALL be an optional string accepting `proxy` or `decision`. `decision` SHALL be an optional object with optional `body` (bool), `max_decisions` (number) and `timeout_ms` (number). The provider SHALL NOT check `decision` against `mode`; DIAL Core decides.

#### Scenario: Invalid mode
- **WHEN** `mode` is neither `proxy` nor `decision`
- **THEN** validation fails at plan time

#### Scenario: Decision settings
- **WHEN** `mode` is `decision` and `decision` sets `body`, `max_decisions` and `timeout_ms`
- **THEN** the request body sends `mode` and `decision` with `body`, `max_decisions` and `timeout_ms`, and they read back unchanged

#### Scenario: No coupling
- **WHEN** `decision` is set with `mode = "proxy"`
- **THEN** the provider sends both and returns whatever DIAL Core answers (Core 0.51.0 rejects it with 422 "decision requires mode 'decision'")

#### Scenario: Omitted by Core
- **WHEN** `mode` and `decision` are not set and Core omits them
- **THEN** they read back as null with no plan difference. Core sets no default `mode`.

### Requirement: Router state consistency

Create and update SHALL re-read the router with GET after PUT. A router that is gone on refresh SHALL be removed from state. Null and empty collections SHALL stay distinct, as for applications, and Core-filled values SHALL read back without an error.

#### Scenario: Removed outside Terraform
- **WHEN** refresh gets 404
- **THEN** the resource is removed from state

#### Scenario: No drift after apply
- **WHEN** a router is applied and planned again
- **THEN** the plan is empty

### Requirement: Router import

The resource SHALL support import by `<bucket>/<path>`, splitting at the first `/`.

#### Scenario: Import
- **WHEN** `platform/r` is imported
- **THEN** `bucket` is `platform` and `path` is `r`

#### Scenario: Malformed ID
- **WHEN** the ID has no `/` or an empty part
- **THEN** import fails with an error that names the expected format

### Requirement: aidial_router data source

The data source `aidial_router` SHALL take `bucket` and `path` (required, same validation as the resource) and expose the resource's attributes as computed. A missing router SHALL be an error naming bucket and path.

#### Scenario: Found
- **WHEN** the router exists
- **THEN** its attributes equal those the resource would hold

#### Scenario: Not found
- **WHEN** Core returns 404
- **THEN** the data source fails with an error naming bucket and path

### Requirement: Router API is a preview

The descriptions of `aidial_router`, `aidial_file_router` and their generated docs SHALL say that the DIAL Core router API is a preview and may change.

#### Scenario: Docs note
- **WHEN** `make docs` runs
- **THEN** each router page contains the preview note
