## ADDED Requirements

### Requirement: Core accepts plugin entities without plugin code
The throwaway Core defined in `tests/core/docker-compose.yml` SHALL set `config.write.softValidation` to `true`, so that it stores a plugin entity whose `pluginId` no loaded plugin code declares. It SHALL load no plugin code.

#### Scenario: Plugin with an id that has no code
- **WHEN** a plugin is written with `pluginId` set to an id no loaded code declares
- **THEN** Core stores it and returns it with `pluginId` and `settings` unchanged, instead of answering 422

#### Scenario: Shared by every runner
- **WHEN** the integration job, `make test-integration` or `make testacc` starts the Core
- **THEN** the same compose file, and so the same setting, is used

#### Scenario: Other checks still hold
- **WHEN** the integration and acceptance suites run against this Core
- **THEN** every test that expects Core to refuse an invalid write still passes
