# Tasks

## 1. Client

- [x] 1.1 Add `internal/client/policy.go` with `Policy`, `PolicyAssignment`, the get/save/delete methods for both, camelCase keys, `/`-preserving path encoding, and the `object` `"*"` mapping (the provider models `object` as a set). Verify: `go build ./...`.
- [x] 1.2 Add client tests for request conventions, path encoding, the `costObject` derivation, `object` mapping, 404 handling and error bodies. Verify: `go test ./internal/client -count=1`.

## 2. Provider

- [x] 2.1 Add `policy_shared.go` with the `subject` rule schema and mapping, the `object` list mapping, and the path validators (1 or 2 segments, exactly 2). Verify: `go build ./...`.
- [x] 2.2 Add `aidial_policy` (schema, config validators for `priority`/`per`/`cost`, CRUD, import, preview note) and register it in `provider.go`.
- [x] 2.3 Add `aidial_policy_assignment` (schema, `expires_at` validator, computed `cost_object`, CRUD, import, preview note) and register it.
- [x] 2.4 Add the `aidial_policy` and `aidial_policy_assignment` data sources and register them.
- [x] 2.5 Add unit tests for both resources and data sources with a fake Core: validators, `["*"]` round trip, empty `per`, subject round trip, 409/422 diagnostics, import, and null-vs-empty. Verify: `go test ./internal/provider -run Polic -count=1`.

## 3. Verification against Core

- [x] 3.1 Re-probe the Core at `http://host.docker.internal:8080` (0.51.0) for anything the tests rely on, and check whether `epam/ai-dial-core:latest` serves the policy API. Tell the user if it differs or does not.
- [x] 3.2 Add `TestAcc*` tests in `policy_resource_acc_test.go` and `policy_assignment_resource_acc_test.go` (a root cap, a project budget, an assignment), and `tests/integration/tf_aidial_integration_policy.tf` with a null-vs-empty case for `drift_check_null_vs_empty.sh`. Verify: `make testacc` and `make test-integration`.

## 4. Docs and release notes

- [x] 4.1 Add examples under `examples/resources/` and `examples/data-sources/` for both, then run `make docs`. Verify: `git diff --stat docs/`.
- [x] 4.2 Add the `CHANGELOG.md` Unreleased entry (Added: both resources and data sources, preview note, packages not covered) and update the resource lists and identity conventions in `AGENTS.md`.
- [x] 4.3 Run `gofmt -l .`, `go vet ./...`, `make lint`, `terraform fmt -check -recursive` and `go test ./... -count=1 -race`. Verify: all clean.

## 5. Ship

- [x] 5.1 On branch `feat/policy-resources`, make one `feat:` commit with the Co-Authored-By trailer, push, and open a PR to `main`. Do not merge.
