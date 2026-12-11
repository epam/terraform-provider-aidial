# Tasks

## 1. Test Core

- [x] 1.1 Keep `toolsets.security.allowedRedirectUris` in `tests/core/docker-compose.yml`; verify with `scripts/core.sh down && scripts/core.sh up` and `make test-integration` that existing manifests still apply.

## 2. Client

- [x] 2.1 Add `DiscoveryURL *string` (`discovery_url,omitempty`) to `ApplicationExternalServiceAuth` in `internal/client/application.go`; verify with an `httptest` test that the PUT body carries it and GET read-back returns it.
- [x] 2.2 Raise the shared `http.Client` timeout to 60 s in `internal/client/client.go`; verify with a unit test asserting the client's `httpClient.Timeout` is 60 s, and `go test ./internal/client -count=1 -race`.

## 3. Resource schema and mapping

- [x] 3.1 Add the `discovery_url` attribute with the absolute `http`/`https` URL validator to the `auth_settings` schema in `internal/provider/application_nested.go`; verify with a validator unit test for valid, relative, `ftp://` and empty-host values.
- [x] 3.2 Make `client_id`, `authorization_endpoint` and `token_endpoint` optional and computed with the plan modifier that keeps the prior value only while `authentication_type` is `OAUTH` in plan and state; verify with plan-modifier unit tests (create, unrelated update, switch to `API_KEY`, new map key, import).
- [x] 3.3 Add the replace modifier on `discovery_url` that fires only when state and plan are both non-null and differ; verify with unit tests for changed, added, removed with explicit fields, and new service.
- [x] 3.4 Map `discovery_url` in `externalServicesToAPI` and `externalServicesToMap` (and `appAuthAttrTypes`), send known `client_id` and endpoints on every PUT, never send unknown values, and read an empty `scopes_supported` as null when unset; verify with mapping unit tests including a registered-client read-back.

## 4. Data sources

- [x] 4.1 Expose computed `discovery_url` in `applicationNestedDataSourceAttributes` for `aidial_application` and `aidial_file_application`; verify with data source unit tests that a registered service returns `discovery_url`, `client_id` and endpoints and a null `client_secret`.

## 5. Acceptance test

- [x] 5.1 Add a `TestAcc*` case in `internal/provider/application_resource_acc_test.go` with an unreachable `discovery_url` and `ExpectError` matching `Connection failed`; verify with `make testacc` against the local Core and that it is skipped without `TF_ACC`.

## 6. Docs and spec

- [x] 6.1 Add `discovery_url`, computed-field and replacement notes (including the Core 0.50.9 keep-omitted-fields behavior and the `allowedRedirectUris` requirement) to the schema descriptions and `examples/`; run `make docs` and verify `git diff docs/` is limited to application pages and `terraform fmt -check -recursive` passes.
- [x] 6.2 Add a `## 0.3.7` entry to `CHANGELOG.md`; verify with `markdownlint-cli2`.
- [x] 6.3 Update `openspec/specs/application-resource`, `core-client-requests` and `local-ephemeral-core` from the deltas; verify with `openspec validate application-discovery-url`.

## 7. Checks

- [x] 7.1 Run `test -z "$(gofmt -l .)"`, `go vet ./...`, `make lint` and `go test ./... -count=1 -race`; verify all pass.
- [x] 7.2 Record the manual probe (create registers, re-PUT of identical body fails with `CLIENT_ID` required, PUT with `client_id` and endpoints is accepted) in the PR description as verified Core 0.50.9 behavior.
