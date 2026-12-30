# Proposal

## Why

DIAL Core 0.51.10 is released. The checked-in contract is still the 0.51.0 one, and the integration and acceptance tests run against a 0.51.0 image, so the provider is checked against a Core that is ten patch releases old. The 0.51.10 OpenAPI document changes no schema the provider manages: the differences are three new inference endpoints, consent-status and user-budget response fields, one deprecated response field and a longer 403 description on about 49 operations.

The contract hides one change that matters to the provider. Core 0.51.10 serves three new APIs from a deployment's `interfaces` map, under the keys `openaiDecisions`, `geminiDecisions` and `typesafeSystemOne` (upstream `InterfaceDefinition`, not in the contract's `InterfaceType` enum). The provider allows only the four keys of that enum, so a model that declares one of them fails at plan time, although Core accepts, stores and returns it.

## What Changes

- Refresh `openapicore/` to tag 0.51.10 with `make openapi TAG=0.51.10`. This also moves the default Core image in `scripts/core.sh` to 0.51.10.
- Move the image in `stub/docker-compose.yml` from 0.51.0 to 0.51.10.
- Run `make test-integration` and `make testacc` against Core 0.51.10 (both passed).
- Allow `openaiDecisions`, `geminiDecisions` and `typesafeSystemOne` as keys of `interfaces` on `aidial_model`. The attribute is shared, so `aidial_toolset`, `aidial_interceptor`, `aidial_application` and `aidial_router` accept them too; probes of a live Core 0.51.10 showed each of those accepts and returns the keys. The data sources return whatever Core stores.
- Leave the translator `in` and `out` values, and `aidial_translator`, at the four built-in types: Core 0.51.10 answers 400 for a decision key there. Setting `mode = translator` on a decision key stays Core's 422, which names the problem.
- Correct the `local-ephemeral-core` requirement that says the Core image tag defaults to `latest`: the scripts that CI and `make test-integration` use default to the contract tag, and only plain `docker compose` defaults to `latest`. Correct the same statement in `AGENTS.md`.
- Add `CHANGELOG.md` entries. They note that upstream still says `0.51.9` in `info.version` for the 0.51.10 tag, as it did with `0.51.0-rc.6` for 0.51.0.

Not changing: no new resource or data source, no other attribute, and the 0.51.0 minimum Core version. A decision key set against Core 0.51.0 is stored and read back, but 0.51.0 does not serve the API, so it has no effect before 0.51.10. The new inference endpoints, the consent-status schemas and the `GET /v1/user/budgets` fields are not part of the management API the provider calls.

## Capabilities

### New Capabilities

- `deployment-interface-keys`: which keys the `interfaces` map accepts on the resources that share it, which of them a translator may name, and what the provider leaves to Core.

### Modified Capabilities

- `local-ephemeral-core`: the "Core version is selectable" requirement states the real default (the contract tag through the scripts, `latest` only for plain compose).

`core-openapi-contract` and `ci-integration-core` already describe a refresh by tag and a CI Core pinned to the contract tag, so they do not change. `translator-resource` already limits `in` and `out` to the four built-in types, which stays true, so it does not change. The older `openspec/model-schema/spec.md` lives outside `openspec/specs/`, so it is edited directly during apply (its `interfaces` line lists the allowed keys).

## Impact

- Files: `openapicore/open_api_core.yaml`, `openapicore/SOURCE.md`, `scripts/core.sh`, `stub/docker-compose.yml`, `AGENTS.md`, `CHANGELOG.md`, `openspec/model-schema/spec.md`, the two spec deltas, `internal/provider/model_resource.go` and `deployment_shared.go`, their tests, `tests/integration/`, and the generated `docs/` pages of the five resources that share `interfaces`.
- Risk: the decision APIs themselves (a request through Core to an upstream) are not exercised, only the management API that stores the declaration. The `override_paths` keys Core accepts for a decision entry are not modelled or validated.
- Compatibility: existing configurations are unaffected. The new keys are additive and take effect from Core 0.51.10; the provider's minimum Core version stays 0.51.0.
