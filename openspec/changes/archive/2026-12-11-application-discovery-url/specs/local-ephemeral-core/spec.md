## ADDED Requirements

### Requirement: Core allows redirect URIs for client registration

The shared Core definition SHALL set `toolsets.security.allowedRedirectUris` to at least one placeholder URI, because Core registers an OAuth client for an application external service only with redirect URIs from that list and otherwise rejects the request with `Dynamic client registration requires toolsets.security.allowedRedirectUris to be configured`.

#### Scenario: Registration reaches the discovery fetch
- **WHEN** an application with an OAUTH external service and an unreachable `discovery_url` is applied to the ephemeral Core
- **THEN** Core fails at the discovery fetch (`Connection failed`), not at the redirect URI check
