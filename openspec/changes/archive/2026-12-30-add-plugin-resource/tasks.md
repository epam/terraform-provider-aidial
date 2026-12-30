# Tasks

## 1. Test Core accepts plugins

- [x] 1.1 Record the baseline: run `make test-integration` and `make testacc` on the current compose file. Verify: both exit 0, with 48 resources applied and 48 `TestAcc*` passing (the numbers of the last run; note any difference).
- [x] 1.2 Add `"write":{"softValidation":true}` to the `config` object of `core_settings` in `tests/core/docker-compose.yml`, with a comment saying why (the Core loads no plugin code, so a plugin write would be a 422) and that it is shared by CI and the local runners. Verify: `docker compose -f tests/core/docker-compose.yml config` parses, and after `scripts/core.sh up` a `PUT /v1/plugins/platform/probe` with an unknown `pluginId` answers 200.
- [x] 1.3 Rerun both suites against the changed Core. Verify: both exit 0 with the same counts as 1.1. If any test now fails, stop and ask which fallback to take (design.md, Decisions) instead of weakening or deleting the test.

## 2. Client (`internal/client/plugin.go`)

- [x] 2.1 Add the `Plugin` type (`pluginId`, optional `settings` as raw JSON), the URL helper and `GetPlugin`, with tests in `plugin_test.go`: a 200 decodes `pluginId` and `settings`, the extra `name` and `status` are ignored, a 404 returns `nil, nil`, `bucket` and `path` are escaped as single segments, `Api-Key` is sent and no ETag header is. Verify: `go test ./internal/client -run Plugin -count=1` passes.
- [x] 2.2 Add `SavePlugin`, with tests: the PUT body has `pluginId` and no `name` or `type`, `settings` is omitted when unset and sent when set (including `{}`), and a 400 or 422 error carries the status and Core's body. Verify: `go test ./internal/client -run Plugin -count=1` passes.
- [x] 2.3 Add `DeletePlugin`, with tests: a 204 succeeds, a 404 is success, another status is an error with the body. Verify: `go test ./internal/client -run Plugin -count=1` passes.
- [x] 2.4 Add `GetFilePlugin` against `/v1/admin/config/file/plugins/{name}`, with tests: a 200 decodes the plugin and ignores the metadata, a 404 returns `nil, nil`, `name` is escaped as one segment. There is no save or delete. Verify: `go test ./internal/client -run Plugin -count=1` passes.

## 3. Resource `aidial_plugin` (`internal/provider/plugin_resource.go`)

- [x] 3.1 Schema: add the resource with `id`, `bucket` (required, `platform` only, replace), `path` (required, non-empty, replace), `plugin_id` (required, non-empty), `settings` (optional dynamic) and `url` (computed), with the preview note, the note that Core ships no plugin code and the note that Core does not guard deleting a plugin a deployment still names. Register it in `provider.go` and add it to `identity_test.go`. Tests in `plugin_resource_test.go`: the attribute set has no `name` or `type`, a `bucket` other than `platform` and an empty `plugin_id` or `path` are rejected, a `bucket` or `path` change plans replacement. Verify: `go test ./internal/provider -run 'Plugin|Identity' -count=1` passes.
- [x] 3.2 State consistency: add the conversion between plan, API and state, using `freeFormObjectFromPlan` and `freeFormObjectToState`, and set `id` and `url` (`dial-plugin://<path>`). Tests: an unset `settings` is not sent and stays null when Core returns `{}`, a configured `{}` stays `{}`, nested objects, lists, numbers and booleans re-plan empty, a differing stored value shows as a change, and a non-object `settings` fails before any request. Verify: `go test ./internal/provider -run Plugin -count=1` passes.
- [x] 3.3 Create: PUT, then GET, then store the read-back state. Tests with a fake Core: the request body is `pluginId` and `settings` only, the state comes from the GET, a 422 body reaches the diagnostic, and a missing plugin right after the PUT is reported. Verify: `go test ./internal/provider -run Plugin -count=1` passes.
- [x] 3.4 Read: GET and refresh state, and remove the resource on 404. Tests: a changed `plugin_id` or `settings` on Core shows up in state, and a 404 removes the resource (drift). Verify: `go test ./internal/provider -run Plugin -count=1` passes.
- [x] 3.5 Update: PUT, then GET, in place for `plugin_id` and `settings`. Tests: changing `settings` or `plugin_id` sends a new PUT and stores the read-back, and Core's 422 on the new value is surfaced. Verify: `go test ./internal/provider -run Plugin -count=1` passes.
- [x] 3.6 Delete: DELETE the plugin, and treat 404 as success. Tests: the right path is called, a 404 succeeds, another error is surfaced. Verify: `go test ./internal/provider -run Plugin -count=1` passes.
- [x] 3.7 Import: accept `<bucket>/<path>`. Tests: a valid id sets `id`, `bucket` and `path`, and ids with no `/` or an empty part are rejected with the usage message. Like the other resources, import does not check the bucket: Core answers 404 for any other bucket, so the import then fails as a non-existent object. Verify: `go test ./internal/provider -run Plugin -count=1` passes.
- [x] 3.8 Add `examples/resources/aidial_plugin/` (`resource.tf` with a model that uses `url` as an interface `base_url`, `import.sh`, `import-by-string-id.tf`). Verify: `terraform fmt -check -recursive examples` is clean.

## 4. Data sources (`internal/provider/plugin_data_source.go`)

- [x] 4.1 Add `aidial_plugin` (by `bucket` and `path`, returning `id`, `plugin_id`, `settings` and `url`) and register it. Tests: the values come from a fake Core, a 404 is a not-found error naming the plugin, `bucket` must be `platform`, `path` must be non-empty. Add it to `identity_test.go`. Verify: `go test ./internal/provider -run 'Plugin|Identity' -count=1` passes.
- [x] 4.2 Add `aidial_file_plugin` (by `name`, returning `plugin_id`, `settings` and `url`) and register it. Tests: the values come from a fake Core, a 404 is a not-found error naming the plugin, an empty `name` is rejected. Verify: `go test ./internal/provider -run Plugin -count=1` passes.
- [x] 4.3 Add `examples/data-sources/aidial_plugin/` and `aidial_file_plugin/`. Verify: `terraform fmt -check -recursive examples` is clean.

## 5. Against a real Core

- [x] 5.1 Add `tests/integration/tf_aidial_integration_plugin.tf`: a plugin with nested `settings`, a model whose `interfaces.openaiChatCompletions.base_url` is the plugin's `url` (so creation and destroy order are checked), and a data source for the plugin. Verify: `terraform fmt -check -recursive tests` is clean and `make test-integration` exits 0 with the drift check passing.
- [x] 5.2 Add `internal/provider/plugin_resource_acc_test.go` with `TestAccPlugin_*` for create, update of `settings` and `plugin_id`, and import by id (`ImportStateVerify`), with a comment that the Core runs with soft validation, so the id and settings checks are covered by the unit tests. Verify: `make testacc` exits 0 and these tests run, not skipped.
- [x] 5.3 Add acceptance tests for drift (the plugin deleted outside Terraform is planned again), for the `aidial_plugin` data source, and for `aidial_file_plugin` with a name that does not exist. Verify: `make testacc` exits 0 and these tests run, not skipped.
- [x] 5.4 Rerun `make test-integration` and `make testacc`. Verify: both exit 0, and the counts equal the baseline of 1.1 plus the new resources and tests.

## 6. Docs, changelog and final checks

- [x] 6.1 Run `make docs`. Verify: `docs/resources/plugin.md`, `docs/data-sources/plugin.md` and `docs/data-sources/file_plugin.md` exist, and no other file under `docs/` changes.
- [x] 6.2 Add the `CHANGELOG.md` entry under `## Unreleased` / `### Added`: the resource, both data sources, `url`, free-form `settings`, the preview API, that Core ships no plugin code, DIAL Core 0.51.0 or newer, and `config.write.softValidation` in the test Core. Verify: `make lint-md` passes.
- [x] 6.3 Update `AGENTS.md` (the resource and data source lists, the "fifteen resources" count, a **Plugins** convention bullet) and `CONTRIBUTING.md` (the plugin endpoints). Verify: `grep -n "aidial_plugin" AGENTS.md CONTRIBUTING.md` finds both.
- [x] 6.4 Run `test -z "$(gofmt -l .)"`, `go vet ./...`, `make lint`, `terraform fmt -check -recursive`, and `go test ./... -count=1 -race`. Verify: all clean.
- [x] 6.5 Run `openspec validate add-plugin-resource --strict`. Verify: it reports the change valid.

## Workflow follow-up

- Archive the change after review, which creates the `plugin-resource` and `file-plugin-data-source` specs and merges the `core-client-requests` and `local-ephemeral-core` deltas into `openspec/specs/`.
