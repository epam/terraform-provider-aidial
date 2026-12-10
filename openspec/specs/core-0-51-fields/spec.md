# core-0-51-fields Specification

## Purpose

Keeps the schemas of existing resources in step with the fields DIAL Core 0.51.0 adds to them.

## Requirements

### Requirement: analytics_secured

`aidial_model`, `aidial_interceptor`, `aidial_toolset`, `aidial_application` and `aidial_alias` SHALL expose `analytics_secured`, an optional and computed bool that keeps its value across updates and is not sent until known. The aidial_model, aidial_interceptor, aidial_toolset, aidial_application and aidial_alias data sources, and `aidial_file_model`, SHALL expose it as computed. It SHALL be sent as `analyticsSecured` for models, interceptors and aliases, and as `analytics_secured` for toolsets and applications, and omitted when unset.

#### Scenario: Set in configuration
- **WHEN** a model sets `analytics_secured = true`
- **THEN** the PUT body carries `analyticsSecured: true` and state reads back `true`

#### Scenario: Not set
- **WHEN** `analytics_secured` is not configured
- **THEN** it is not sent, and state holds whatever Core returns, or null

### Requirement: Application resource dependencies

`aidial_application` SHALL expose `resource_dependencies`, an optional list of objects sent as `resource_dependencies`. Each entry has required `link_id` (non-empty), required `access` (non-empty set of `READ` and `WRITE`), required `target_url` (non-empty, sent as `target.url`), `kind` (optional and computed, only `dial.resourceLink`, sent as that value when unset) and optional and computed bools `required` and `delegate`, which DIAL Core omits when they are false and which SHALL then read back as `false`. The provider SHALL NOT validate `target_url` beyond non-empty. An empty API list SHALL read back as null, except when the configuration is an empty list, which SHALL be kept. The `aidial_application` and `aidial_file_application` data sources SHALL expose the list as computed.

#### Scenario: Dependency configured
- **WHEN** an application sets a dependency with `link_id`, `access = ["READ"]` and `target_url = "files/public/policies/"`
- **THEN** the body carries `resource_dependencies` with `link_id`, `kind` `dial.resourceLink`, `access` and `target.url`, and `required` and `delegate` are omitted until known

#### Scenario: No dependencies
- **WHEN** `resource_dependencies` is not configured
- **THEN** it is not sent and reads back as null

#### Scenario: Invalid access
- **WHEN** `access` is empty or holds a value other than `READ` or `WRITE`
- **THEN** validation fails at plan time

### Requirement: Key budget

`aidial_key` SHALL expose an optional, non-computed `budget` object with required, non-empty strings `cost_object` and `policy` (DIAL Core rejects a budget that lacks either, and a policy that does not exist), sent as `budget.costObject` and `budget.policy`. When it is not configured it SHALL NOT be sent and SHALL read back as null.

#### Scenario: Budget configured
- **WHEN** a key sets `budget = { cost_object = "team-a", policy = "monthly" }`
- **THEN** the PUT body carries `budget` with `costObject` and `policy`, and the values read back unchanged

#### Scenario: Budget absent
- **WHEN** `budget` is not configured
- **THEN** no `budget` is sent and state holds null
