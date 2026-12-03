## MODIFIED Requirements

### Requirement: Application external_services attribute

`external_services` SHALL be an optional map from service name to `display_name`, `description` and `auth_settings`. `auth_settings` SHALL hold `authentication_type`, `discovery_url`, `client_id`, `client_secret`, `authorization_endpoint`, `token_endpoint`, `scopes_supported`, `api_key_header` and `code_verifier`. Runtime and server-set fields Core returns (`client_secret_hint`, `user_level_auth_status`, `app_level_auth_status`, `resource`, `redirect_uri`, `token_endpoint_auth_method`, `code_challenge_method`, `code_challenge`, `dynamically_registered`) SHALL NOT be exposed.

#### Scenario: Runtime fields hidden
- **WHEN** Core returns `client_secret_hint`, the auth status fields, `resource`, `redirect_uri`, `token_endpoint_auth_method`, `code_challenge_method` and `dynamically_registered`
- **THEN** they are ignored and cause no plan diff

### Requirement: Application data source external services

The `aidial_application` and `aidial_file_application` data sources SHALL expose `mcp`, `routes`, `external_services` and the new simple attributes as computed. `auth_settings` SHALL include `discovery_url` when Core returns it. Because Core never returns them, `client_secret` and `code_verifier` SHALL be null on the data sources.

#### Scenario: Data source with external service
- **WHEN** the data source reads an application with an external service
- **THEN** the service's `display_name`, `description` and non-secret `auth_settings` are populated and `client_secret` is null

#### Scenario: Data source with registered client
- **WHEN** the data source reads an application whose OAUTH service Core registered through `discovery_url`
- **THEN** `discovery_url`, `client_id`, `authorization_endpoint` and `token_endpoint` hold the values Core returns

## ADDED Requirements

### Requirement: External service discovery_url

`auth_settings.discovery_url` SHALL be an optional string. When set it SHALL be an absolute `http` or `https` URL, checked at plan time. The provider SHALL NOT check other combinations of `auth_settings` fields: DIAL Core decides which are required and the provider reports Core's 4xx. The provider SHALL send `discovery_url` as configured and SHALL keep the value Core echoes in state.

#### Scenario: Valid URL
- **WHEN** `discovery_url` is `https://mcp.example.com/path`
- **THEN** validation passes and the PUT carries `auth_settings.discovery_url`

#### Scenario: Invalid URL
- **WHEN** `discovery_url` is `not-a-url`, `ftp://host` or a relative path
- **THEN** validation fails at plan time

#### Scenario: Cross-field rules left to Core
- **WHEN** `authentication_type` is `OAUTH` with neither `discovery_url` nor client fields
- **THEN** the plan succeeds and apply reports Core's 400 (`requires discovery_url`)

#### Scenario: Unreachable discovery URL
- **WHEN** `discovery_url` points to a host Core cannot reach
- **THEN** apply fails with Core's 400 `Connection failed` message and no application is created

### Requirement: Dynamically registered client fields

`client_id`, `authorization_endpoint` and `token_endpoint` of an external service SHALL be optional and computed. When the configuration leaves one unset, state SHALL hold the value Core returns, which is known after apply, and later plans SHALL keep it while the service's `authentication_type` is `OAUTH` in both state and plan. The provider SHALL send these known values in every PUT, because Core 0.50.9 rejects a PUT of an existing OAUTH service that omits them with `Field 'CLIENT_ID' is required for OAUTH authentication`. When `authentication_type` changes away from `OAUTH`, they SHALL be unknown in the plan and null after apply, and the provider SHALL NOT send them. A value set in the configuration SHALL be sent and kept as configured. `client_secret` SHALL stay optional and sensitive, with the prior state value kept, and the provider SHALL NOT send a secret it does not hold.

#### Scenario: Registration on create
- **WHEN** a service is created with `authentication_type` `OAUTH` and `discovery_url` only, and Core registers a client
- **THEN** state holds the `client_id`, `authorization_endpoint` and `token_endpoint` Core returned, and the next plan shows no changes

#### Scenario: Second apply
- **WHEN** an unrelated attribute of the application changes after such a service was created
- **THEN** the PUT carries `discovery_url`, `client_id`, `authorization_endpoint` and `token_endpoint` from state, Core accepts it, and the service is not registered again

#### Scenario: Explicit client fields
- **WHEN** a service sets `discovery_url`, `client_id`, `client_secret`, `authorization_endpoint` and `token_endpoint`
- **THEN** the PUT carries all of them and state keeps the configured values

#### Scenario: Switch to API key
- **WHEN** a service changes from `OAUTH` to `API_KEY` with `api_key_header`
- **THEN** the PUT carries no `client_id`, endpoints or `discovery_url`, and after apply those attributes are null

### Requirement: Discovery URL change replaces the application

Changing `discovery_url` of an existing external service from one non-null value to another SHALL force replacement of the application, because Core 0.50.9 registers a client only on create. Adding `discovery_url` to a service, adding a new service, and removing `discovery_url` while the configuration sets the explicit client fields SHALL be in-place updates.

#### Scenario: URL changed
- **WHEN** `discovery_url` of a service changes from `https://a.example` to `https://b.example`
- **THEN** the plan shows the application will be replaced

#### Scenario: URL removed with explicit fields
- **WHEN** `discovery_url` is removed and `client_id`, `client_secret`, `authorization_endpoint` and `token_endpoint` are configured
- **THEN** the plan shows an in-place update

#### Scenario: New service
- **WHEN** a new service with `discovery_url` is added to an existing application
- **THEN** the plan shows an in-place update

### Requirement: Empty scopes read as null

When the configuration leaves `scopes_supported` unset and Core returns an empty list, state SHALL hold null. When the configuration sets it, state SHALL mirror the configuration as before. `scopes_supported` SHALL stay optional and not computed.

#### Scenario: Registered client with empty scopes
- **WHEN** Core returns `scopes_supported: []` for a registered service and the configuration omits it
- **THEN** state holds null and the next plan shows no changes

#### Scenario: Configured empty scopes
- **WHEN** the configuration sets `scopes_supported = []`
- **THEN** state holds the empty set
