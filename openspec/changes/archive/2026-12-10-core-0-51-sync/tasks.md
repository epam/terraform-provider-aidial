# Tasks

## 1. Contract and images

- [x] 1.1 Run `make openapi TAG=0.51.0`. Verify: `openapicore/SOURCE.md` names 0.51.0 and `scripts/core.sh` defaults to it.
- [x] 1.2 Set the Core image in `stub/docker-compose.yml` to 0.51.0. Verify: `grep ai-dial-core stub/docker-compose.yml`.

## 2. Schemas

- [x] 2.1 Add `analytics_secured` to the client structs, resources and data sources listed in the `core-0-51-fields` spec. Verify: `go build ./...`.
- [x] 2.2 Add `resource_dependencies` to `aidial_application` and its data sources, with `omittedFalse` for `required` and `delegate`. Verify: `go test ./internal/provider -run ResourceDependencies -count=1`.
- [x] 2.3 Add `budget` to `aidial_key`, with required `cost_object` and `policy`.
- [x] 2.4 Allow `router` and `routers/<name>` on `aidial_alias`.
- [x] 2.5 Edit `openspec/model-schema/spec.md` and `openspec/file-model-schema/spec.md` directly, since deltas cannot target them.

## 3. Verification against Core 0.51.0

- [x] 3.1 Probe the JSON keys and defaults of `analytics_secured` on every resource. Result: camelCase for models, interceptors and aliases, snake_case for toolsets and applications; Core omits it when unset; aliases accept it.
- [x] 3.2 Probe `resource_dependencies`. Result: `kind` is required by Core; `required` and `delegate` are omitted when false; `access` order is not kept; delegated links must be read-only, not required, and target `applications/...`.
- [x] 3.3 Probe the key `budget`. Result: both fields are required and the policy must exist.
- [x] 3.4 Add the fields to `tests/integration/` (not the key `budget`, which needs a policy) and run `make test-integration` and `make testacc` against Core 0.51.0. Verify: both exit 0.

## 4. Docs and checks

- [x] 4.1 Run `make docs`, add the `CHANGELOG.md` entry and run `gofmt -l .`, `go vet ./...`, `make lint` and `go test ./... -count=1 -race`. Verify: all clean.
