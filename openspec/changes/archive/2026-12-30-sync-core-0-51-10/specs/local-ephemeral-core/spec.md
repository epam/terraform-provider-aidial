## MODIFIED Requirements

### Requirement: Core version is selectable
The Core image tag SHALL be taken from the `CORE_VERSION` environment variable. When the start command is `scripts/core.sh` (and so `make core-up`, `make test-integration`, `make testacc` and the CI integration job), it SHALL default to the release tag recorded in `openapicore/SOURCE.md`; when the compose file is started directly, it SHALL default to `latest`.

#### Scenario: Pinned version
- **WHEN** a contributor runs the start command with `CORE_VERSION=0.48.1`
- **THEN** the `epam/ai-dial-core:0.48.1` image is started

#### Scenario: Default through the scripts
- **WHEN** a contributor runs `scripts/core.sh up` with `CORE_VERSION` unset
- **THEN** the image tag is the one `scripts/core.sh` records as `DEFAULT_CORE_VERSION`, which `make openapi TAG=<tag>` keeps equal to the tag of `openapicore/SOURCE.md`

#### Scenario: Default through plain compose
- **WHEN** `docker compose -f tests/core/docker-compose.yml up` is run with `CORE_VERSION` unset
- **THEN** the `epam/ai-dial-core:latest` image is started

#### Scenario: Unknown version
- **WHEN** `CORE_VERSION` names a tag that cannot be pulled
- **THEN** the start command fails with the pull error and leaves no containers running
