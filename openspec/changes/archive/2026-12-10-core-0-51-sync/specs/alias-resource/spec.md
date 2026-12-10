# Spec Delta

## MODIFIED Requirements

### Requirement: aidial_alias attributes

The resource SHALL expose `present_as` (required, one of `model`, `application`, `toolset`, `router`; `router` is new in DIAL Core 0.51.0), `target_path` (required, `models/<name>`, `applications/<name>`, `toolsets/<name>` or `routers/<name>`) and the optional attributes `analytics_secured` (see `core-0-51-fields`), `user_roles`, `display_name`, `description`, `display_version`, `icon_url`, `intro` and `description_keywords`. `target_path` is sent as `target.path`; Core accepts no other target field, so none is exposed.

#### Scenario: Minimal alias
- **WHEN** a config sets only `bucket`, `path`, `present_as` and `target_path`
- **THEN** the alias is created with just that body, and every other attribute reads back as null

#### Scenario: present_as required
- **WHEN** `present_as` is omitted
- **THEN** validation fails at plan time

#### Scenario: Unknown present_as
- **WHEN** `present_as` is not `model`, `application`, `toolset` or `router`
- **THEN** validation fails at plan time

#### Scenario: target_path required
- **WHEN** `target_path` is omitted
- **THEN** validation fails at plan time

#### Scenario: Malformed target_path
- **WHEN** `target_path` does not start with `models/`, `applications/`, `toolsets/` or `routers/` followed by a non-empty name
- **THEN** validation fails at plan time

#### Scenario: present_as and target kind
- **WHEN** `present_as` is `toolset` and `target_path` is not a `toolsets/` path, or `present_as` is `model` or `application` and `target_path` is a `toolsets/` path
- **THEN** validation fails at plan time, and any other combination is left to Core, whose 400 and `validationWarnings` are shown

#### Scenario: Description keywords
- **WHEN** `description_keywords` is configured
- **THEN** it is sent as `descriptionKeywords` and read back as a set of strings

#### Scenario: Router alias
- **WHEN** `present_as` is `router` and `target_path` is `routers/<name>`
- **THEN** validation passes, and the kind of the target is left to Core

