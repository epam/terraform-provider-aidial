# Proposal

## Why

DIAL Core 0.50.9 can register an OAuth client for an application's external service itself when `auth_settings.discovery_url` is set and the client fields are left out. `aidial_application` has no `discovery_url`, so this cannot be configured from Terraform, and a service must carry a pre-registered `client_id`, `client_secret` and both endpoints.

## What Changes

- Add optional `auth_settings.discovery_url` to `aidial_application` `external_services`, and expose it as computed on the `aidial_application` and `aidial_file_application` data sources. Plan-time validation checks only that it is an absolute `http` or `https` URL; Core enforces every cross-field rule.
- Make `client_id`, `authorization_endpoint` and `token_endpoint` of an external service optional and computed, so values Core fills in by registration read back without an "inconsistent result" error. The provider sends the known values on every update, because Core 0.50.9 rejects a PUT of an existing OAUTH service that omits them (`Field 'CLIENT_ID' is required`), whether through the application PUT or the external-services PUT. This contradicts the documented "keeps the stored OAuth fields it omits".
- Read an empty `scopes_supported` from Core as null when the configuration leaves it unset (Core returns `[]` after registration).
- Changing `discovery_url` from one value to another replaces the application, because Core 0.50.9 registers a client only on create. Removing `discovery_url` while keeping explicit client fields stays an in-place update.
- Raise the shared HTTP client timeout from 30 s to 60 s; registration took about 35 s against a local stub.
- Add `toolsets.security.allowedRedirectUris` to the ephemeral Core settings in `tests/core/docker-compose.yml`, which Core requires for registration.
- Not modelled: `resource`, `redirect_uri`, `token_endpoint_auth_method`, `code_challenge_method`, `dynamically_registered`, `client_secret_hint`. Toolsets are unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `application-resource`: external services gain `discovery_url`; `client_id`, `authorization_endpoint`, `token_endpoint` become optional and computed; `scopes_supported` null handling; replacement rule; data sources expose `discovery_url`.
- `core-client-requests`: requests time out after 60 s.
- `local-ephemeral-core`: the shared Core definition allows redirect URIs for dynamic client registration.

## Impact

- Code: `internal/client/application.go` (`DiscoveryURL`), `internal/client/client.go` (timeout), `internal/provider/application_nested.go` (schema, mapping, plan modifiers, validator), the application data sources, and unit and acceptance tests.
- Docs: `docs/` regenerated with `make docs`; `CHANGELOG.md` entry under 0.3.7.
- Test Core: `tests/core/docker-compose.yml` (already edited, uncommitted). `tests/integration/` stays on explicit client fields.
- No change for existing configurations: attributes that were set stay as configured; unset ones become known after apply.
