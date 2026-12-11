# package-resource Specification

## Purpose

Defines the `aidial_package` resource and data source and the package client methods: a named group of deployments that a policy refers to as `@<package>`, stored in DIAL Core's preview package API.

## Requirements

### Requirement: Package client methods

`internal/client/package.go` SHALL provide `GetPackage(ctx, bucket, path)`, `SavePackage(ctx, bucket, path, pkg)` and `DeletePackage(ctx, bucket, path)`. The body SHALL contain `deployments` and, when set, `description`. It SHALL NOT send `name`.

#### Scenario: PUT response
- **WHEN** `SavePackage` succeeds
- **THEN** the resource re-reads via GET, because PUT returns only `{"name": ...}`

#### Scenario: Package not found
- **WHEN** `GetPackage` receives `404`
- **THEN** it returns `nil, nil`

#### Scenario: Idempotent delete
- **WHEN** `DeletePackage` receives `404`
- **THEN** it returns success

#### Scenario: API error
- **WHEN** a request returns another non-2xx status
- **THEN** the error includes the status and body, so Core's 400, 409 and 422 messages reach the user

### Requirement: aidial_package identity

The provider SHALL expose resource `aidial_package` with `id` (computed, `<bucket>/<path>`), `bucket` (required, only `platform`, replace on change) and `path` (required, non-empty, replace on change). See `resource-identity`.

#### Scenario: Unsupported bucket
- **WHEN** `bucket` is not `platform`
- **THEN** validation fails at plan time

#### Scenario: Immutable identity
- **WHEN** `bucket` or `path` changes
- **THEN** Terraform plans replacement

### Requirement: aidial_package attributes

The resource SHALL have required `deployments` (list of strings, at least one element, order kept), optional `description`, and computed `reference` equal to `@<path>`. It SHALL NOT have `name`.

#### Scenario: Empty deployments
- **WHEN** `deployments` is an empty list
- **THEN** validation fails at plan time

#### Scenario: Order round trip
- **WHEN** `deployments` is `["zeta", "alpha"]`
- **THEN** state keeps that order after apply and refresh

#### Scenario: Reference
- **WHEN** a package has path `team-a`
- **THEN** `reference` is `@team-a`

### Requirement: aidial_package lifecycle

Create and update SHALL PUT then GET and store the result. Read SHALL remove the resource from state on 404. Delete SHALL surface Core's 409 when a policy references the package. Import SHALL accept `<bucket>/<path>`.

#### Scenario: Drift
- **WHEN** the package is deleted outside Terraform
- **THEN** the next refresh removes it from state

#### Scenario: Referenced package
- **WHEN** Core answers 409 to a delete
- **THEN** the error message includes the response body

### Requirement: aidial_package data source

The provider SHALL expose data source `aidial_package` taking `bucket` and `path` and returning `id`, `deployments`, `description` and `reference`. A missing package is an error.

#### Scenario: Package not found
- **WHEN** no package exists at the path
- **THEN** the data source fails with a "not found" error
