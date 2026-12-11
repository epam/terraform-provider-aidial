# Tasks

## 1. Client
- [x] 1.1 Add `internal/client/package.go` (`Package`, get/save/delete) and `package_test.go`. Verify: `go test ./internal/client -count=1`.

## 2. Provider
- [x] 2.1 Add `package_resource.go` (schema, CRUD, import, `reference`) and register it.
- [x] 2.2 Add `package_data_source.go` and register it.
- [x] 2.3 Add unit tests with a fake Core and add both to `identity_test.go`. Verify: `go test ./internal/provider -run Package -count=1`.

## 3. Verification against Core
- [x] 3.1 Probe Core 0.51.0 (done: see design). Add `TestAccPackage_*` and `tests/integration/tf_aidial_integration_package.tf`. Verify: `make testacc`, `make test-integration`.

## 4. Docs
- [x] 4.1 Add examples, run `make docs`, add the CHANGELOG entry, update `AGENTS.md` and the packages notes in `aidial_policy`.
- [x] 4.2 Run gofmt, vet, `make lint`, `terraform fmt -check -recursive`, `go test ./... -race`.
