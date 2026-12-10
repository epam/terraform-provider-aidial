# Tasks

## 1. Client

- [x] 1.1 Add `internal/client/router.go` with `Router`, `GetRouter`, `SaveRouter`, `DeleteRouter` and file-router get, with camelCase keys and single-segment encoding. Verify: `go test ./internal/client -count=1`.
- [x] 1.2 Add client tests for request conventions, snake_case body, nested path, file name encoding, 404 handling. Verify: same command.

## 2. Provider

- [x] 2.1 Add the `aidial_router` schema from the interceptor one: no `endpoint`, plus `editor_url`, `application_type_schema_id`/`application_properties` (checked together), `resource_dependencies`, `mode` and `decision`. Verify: `go build ./...`.
- [x] 2.2 Add CRUD, import and the preview note in `router_resource.go` and register it in `provider.go`.
- [x] 2.3 Add `router_data_source.go` with `aidial_router` and `aidial_file_router`, and register them.
- [x] 2.4 Add unit tests for the resource and data sources, including one-of validation, `mode` validation, no-coupling and null-vs-empty. Verify: `go test ./internal/provider -run Router -count=1`.

## 3. Verification against Core

- [x] 3.1 Start the Core with `scripts/core.sh up`; probe `/v1/routers` (done: 0.51.0 serves it, `platform` only, camelCase, no `endpoint`). Tell the user if `latest` differs.
- [x] 3.2 Add `TestAcc*` tests in `router_resource_acc_test.go` and a manifest in `tests/integration/` with one `proxy` and one `decision` router. Verify: `make testacc` and `make test-integration`.

## 4. Docs and release notes

- [x] 4.1 Add examples under `examples/resources/aidial_router/` and `examples/data-sources/`, then run `make docs`. Verify: `git diff --stat docs/`.
- [x] 4.2 Add the `CHANGELOG.md` Unreleased entry from the `v0.3.8..HEAD` diff.
- [x] 4.3 Run `gofmt -l .`, `go vet ./...`, `make lint`, `terraform fmt -check -recursive` and `go test ./... -count=1 -race`. Verify: all clean.

## 5. Ship

- [x] 5.1 On branch `feat/router-resource`, make one `feat:` commit with the Co-Authored-By trailer, push, and open a PR to `main`. Do not merge.
