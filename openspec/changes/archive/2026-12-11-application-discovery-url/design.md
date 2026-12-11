# Design

## Context

See proposal.md for motivation. The external service model lives in `internal/provider/application_nested.go` (`appAuthModel`, `externalServicesToAPI`, `externalServicesToMap`) and `internal/client/application.go` (`ApplicationExternalServiceAuth`). `external_services` is an optional map of nested objects; `auth_settings` fields are plain optional strings today, `client_secret` and `code_verifier` come from the prior state because Core never returns them. The application is written with one PUT of the whole document and re-read with GET.

Verified against Core 0.50.9 (ephemeral Core, stub discovery server, `toolsets.security.allowedRedirectUris` set):

- Create with `authentication_type OAUTH` and `discovery_url` only registers a client. GET returns `client_id`, `authorization_endpoint`, `token_endpoint`, `resource`, `redirect_uri`, `scopes_supported: []`, `token_endpoint_auth_method`, `code_challenge`, `code_challenge_method`, `dynamically_registered: true`, `client_secret_hint` and echoes `discovery_url`. The call took about 35 s.
- Re-PUT of the same body, through the application PUT and through `PUT /v1/applications/{id}/external-services/{id}`, fails: `Field 'CLIENT_ID' is required for OAUTH authentication`. The `putExternalService` description says the stored fields are kept; 0.50.9 does not.
- A PUT with `client_id`, `authorization_endpoint` and `token_endpoint` and no `client_secret` is accepted and does not register again. `client_id` plus `discovery_url` alone fails with `TOKEN_ENDPOINT` required.
- `discovery_url` with explicit client fields and a `client_secret` of 8 or more characters is accepted without registration (`dynamically_registered: false`).
- Switching to `API_KEY` drops every OAuth field and `discovery_url`.
- Unreachable `discovery_url`: 400 `Connection failed ... invalid or unreachable`. No `discovery_url` and no client fields: 400 `requires discovery_url`. Without `allowedRedirectUris` the registration fails with 400.

## Goals / Non-Goals

**Goals:**
- A configuration with only `discovery_url` creates, re-plans cleanly and updates repeatedly.
- No behavior change for configurations that set the client fields explicitly.

**Non-Goals:**
- Toolsets (`ToolSetAuthSettings`), the external-services endpoints, and modelling server-set fields.
- Client-side cross-field validation of `auth_settings`.
- Re-registering a client on `discovery_url` change without replacing the application.
- Automated CI coverage of a successful registration (needs a live discovery and registration server).

## Decisions

**1. Optional + computed for `client_id`, `authorization_endpoint`, `token_endpoint`, with a custom plan modifier.** State must hold what Core returns, and the plan must carry it so the next PUT can send it. Plain `UseStateForUnknown` is not enough: on a switch from `OAUTH` to `API_KEY` it would carry the old values into a PUT that Core would reject or that would keep a stale client. A small plan modifier reads the sibling `authentication_type` from plan and state and reuses the prior value only when both are `OAUTH`; otherwise the value is unknown and becomes null after apply. Alternatives: mirror configured fields only (rejected: the second apply fails, see Context); private state to hold the registered client (rejected: extra mechanism, invisible to users and data sources).

**2. `discovery_url` is optional, not computed.** Core echoes what was sent, so state mirrors the configuration. A change from one value to another uses a custom replace modifier (not `RequiresReplace`) that fires only when both state and plan are non-null and differ. Plain `RequiresReplace` would also replace on null to value, which is an in-place update for a new service or an explicit-field service. Removing it while explicit fields are configured stays in place, since Core accepts the explicit fields without registering.

**3. Empty scopes become null.** In `externalServicesToMap`, an empty `scopes_supported` from Core maps to null when the prior or planned value is null, and mirrors the configuration otherwise. This keeps the null-versus-empty rule without making the set computed.

**4. `client_secret` and `code_verifier` unchanged.** The provider sends the secret only when configured or kept in state, and never invents one. A registered service has no secret in state; the PUT sends the registered `client_id` and endpoints, which Core accepts.

**5. URL validation only.** A string validator checks `url.Parse` gives an absolute `http` or `https` URL with a host. Core's other rules (`requires discovery_url`, redirect URIs, secret length 8) surface as Core errors.

**6. Timeout.** `http.Client.Timeout` goes from 30 s to 60 s for all requests. It is one shared client, and a timeout mid-registration would leave an orphaned client at the authorization server and a failed apply.

**7. Test Core.** `toolsets.security.allowedRedirectUris` with a placeholder URI is added to the inline settings of `tests/core/docker-compose.yml`. It is shared by CI and local runs, relaxes only the registration check, and the existing integration manifests are rerun to confirm nothing else changes.

**8. Test split.** Unit tests (`httptest`) cover the client body and read-back and the provider mapping, plan modifiers and validator. One acceptance test (`TestAcc*`, skipped without `TF_ACC`) uses `ExpectError` for an unreachable `discovery_url`. `tests/integration/` keeps the explicit-field path. The successful registration was verified manually (Context) and is not automated.

## Risks / Trade-offs

- [Core fixes the keep-omitted-fields behavior] → Sending the known values stays valid; the docs note says the behavior was observed on 0.50.9 and can be revisited. Report it upstream to ai-dial-core.
- [Computed values carried in the plan hide an out-of-band change of the registered client] → Refresh reads them from Core, so a drift shows as a diff against state; users who want a new client change `discovery_url` (replacement) or recreate the application.
- [Replacement destroys and recreates the application, and the old client stays registered at the authorization server] → Documented; the provider cannot delete the client.
- [Computed attributes inside a map of objects with a custom modifier add plan complexity] → Cover with unit tests for create, update, switch to API_KEY, import and new map key.
- [Import] → `client_secret` is null as before; `client_id` and endpoints read back as returned, so the next plan shows no diff for a registered service.
- [60 s timeout slows failure reports for an unresponsive Core] → Accepted.

## Open Questions

None.
