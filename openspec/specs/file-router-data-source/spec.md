# file-router-data-source Specification

## Purpose

Look up routers defined in DIAL Core's static configuration by name, with the `aidial_file_router` data source.

## Requirements

### Requirement: aidial_file_router data source

The data source `aidial_file_router` SHALL take a required, non-empty `name`, read `GET /v1/admin/config/file/routers/{name}`, and expose the same computed attributes as `aidial_router` minus `bucket`, `path` and `id`. `name` SHALL be percent-encoded as one path segment. A 404 SHALL be an error naming the router.

#### Scenario: Found
- **WHEN** a static router with the given name exists
- **THEN** its attributes are populated

#### Scenario: Missing
- **WHEN** Core returns 404
- **THEN** the data source fails with an error naming `name`

#### Scenario: Empty name
- **WHEN** `name` is empty
- **THEN** validation fails at plan time
