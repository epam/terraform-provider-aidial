# file-global-settings-data-source Specification

## Purpose

Read the global settings defined in DIAL Core's static configuration with the `aidial_file_global_settings` data source.

## Requirements

### Requirement: aidial_file_global_settings data source

The data source `aidial_file_global_settings` SHALL take no arguments, read `GET /v1/admin/config/file/settings/global`, and expose the same computed attributes as `aidial_global_settings` minus `bucket`. Its `id` SHALL be `global`. A 404 SHALL be an error.

#### Scenario: Found
- **WHEN** static configuration defines global settings
- **THEN** its attributes are populated

#### Scenario: Missing
- **WHEN** Core returns 404
- **THEN** the data source fails with an error

#### Scenario: No arguments
- **WHEN** the schema is inspected
- **THEN** every attribute is computed
