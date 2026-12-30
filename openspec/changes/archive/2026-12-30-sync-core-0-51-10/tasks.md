# Tasks

## 1. Contract and images

- [x] 1.1 Run `make openapi TAG=0.51.10`. Verify: `openapicore/SOURCE.md` names tag 0.51.10 (with `info.version` 0.51.9), `grep DEFAULT_CORE_VERSION scripts/core.sh` shows 0.51.10, and `git diff --stat openapicore/open_api_core.yaml` shows about +346/-46 lines.
- [x] 1.2 Set the image in `stub/docker-compose.yml` to `epam/ai-dial-core:0.51.10`. Verify: `grep ai-dial-core stub/docker-compose.yml` and `grep DEFAULT_CORE_VERSION scripts/core.sh` name the same tag.

## 2. Behavior against Core 0.51.10

- [x] 2.1 Start Core 0.51.10 (`scripts/core.sh up` on the host, or `make core-up`) and run `make test-integration`. Verify: it exits 0, including the `drift_check_null_vs_empty.sh` step.
- [x] 2.2 Run `make testacc` against the same Core. Verify: it exits 0.
- [x] 2.3 If 2.1 or 2.2 fails, rerun the failing case on Core 0.51.0 (`CORE_VERSION=0.51.0`) to separate a 0.51.10 change from a flaky test. Fix a small, local provider bug in this change with a test. Move anything that needs a schema or requirement change to a new change and note it under this task. Verify: both runs in 2.1 and 2.2 pass, or each remaining failure is recorded here with its follow-up.
  - Result: 2.1 and 2.2 both passed on 0.51.10 (48 resources applied and destroyed; 48 `TestAcc*` passed), so no rerun on 0.51.0 was needed.
  - Not a test failure, found by reading the upstream diff and confirmed with PUTs to a live Core 0.51.10: Core accepts the `interfaces` keys `openaiDecisions`, `geminiDecisions` and `typesafeSystemOne` on a model, toolset, application, interceptor and router, and reads them back, while the provider allowed only four keys. It needed a schema and requirement change, and it was added to this change on request instead of a separate one (group 3, spec `deployment-interface-keys`).
- [x] 2.4 Search the specs and docs for "DIAL Core 0.51.0 answers" and "Core 0.51.0 rejects" (`grep -rn "0\.51\.0" openspec/specs CONTRIBUTING.md`). Edit a statement only if the runs above contradict it. Verify: the list of statements checked is noted here, with any edit named.
  - Checked, none edited: `router-resource` (bucket 404 and `/` in path, line 35; 422 "decision requires mode 'decision'", line 95), `alias-resource` (router target, line 67), `global-settings-resource` (defaults, line 43), `core-0-51-fields` (purpose), `CONTRIBUTING.md` (router API, line 45).
  - The router and global-settings resources applied, read back and destroyed cleanly on 0.51.10. No test aliases a router (the suites use `model`, `application` and `toolset` targets), and the 404 and 422 wordings are not asserted by any test, so those statements are not re-verified.

## 3. Decision interface keys

- [x] 3.1 In `internal/provider/model_resource.go` add a list of the seven map keys (the four of `modelInterfaceTypes` plus `openaiDecisions`, `geminiDecisions`, `typesafeSystemOne`) with a comment saying why `modelInterfaceTypes` stays at four. In `deployment_shared.go` use the new list for the `KeysAre` validator and the `interfaces` description (the description names the three decision keys as served from DIAL Core 0.51.10), and keep `modelInterfaceTypes` for translator `in` and `out`. Verify: `go build ./...` and `grep -n "modelInterfaceTypes" internal/provider/*.go` shows it only on the translator attributes and in `translator_resource.go`.
- [x] 3.2 Add unit tests: extend `TestModelInterfacesKeysAreValidated` to accept all seven keys and reject near misses (`openaiDecision`, `typesafe_system_one`); check that the toolset, interceptor, application and router schemas accept the three decision keys; check that translator `in`/`out` (interface translator and `aidial_translator`) still reject a decision key; and round-trip a decision entry with `base_url`, `override_paths` and `default_headers` through `interfacesFromMap` and `interfacesToMap`. Verify: `go test ./internal/provider -run 'Interface' -count=1` passes, and the new rejection cases fail if the seven-key list is replaced by the four-key one.
- [x] 3.3 Add decision keys to the integration manifests: `openaiDecisions` (with `default_headers`) and `geminiDecisions` on the model in `tests/integration/tf_aidial_integration_model_openapi_sync.tf`, and `typesafeSystemOne` on the router in `tf_aidial_integration_router.tf`. Verify: `terraform fmt -check -recursive tests` is clean, and task 3.7 applies them.
- [x] 3.4 Edit `openspec/model-schema/spec.md`: the `interfaces` line lists the seven keys and says translator `in` and `out` accept only the four built-in types. Verify: `grep -n "typesafeSystemOne" openspec/model-schema/spec.md` finds it and the line still says `in` and `out` accept only the four.
- [x] 3.5 Regenerate the docs with `make docs`. Verify: the `interfaces` section of `docs/resources/` for `aidial_model`, `aidial_toolset`, `aidial_interceptor`, `aidial_application` and `aidial_router` lists the seven keys and no other file under `docs/` changes.
- [x] 3.6 Run `go test ./... -count=1 -race`. Verify: all packages pass.
- [x] 3.7 Run `make test-integration` and `make testacc` against Core 0.51.10 again with the new code and manifests. Verify: both exit 0, and the integration log shows the model and the router applied with the decision keys and the drift check passing.

## 4. Docs, changelog and final checks

- [x] 4.1 Correct `AGENTS.md`: the integration-job bullet no longer says `epam/ai-dial-core:latest`, and the `tests/core` bullet says the scripts default to the contract tag in `openapicore/SOURCE.md` while plain compose defaults to `latest`. Verify: `grep -n "latest" AGENTS.md` shows no remaining claim that CI or the scripts default to it.
- [x] 4.2 Write the `CHANGELOG.md` entries under `## Unreleased`: under `### Added`, the three decision keys on `interfaces` for `aidial_model`, `aidial_toolset`, `aidial_interceptor`, `aidial_application` and `aidial_router` (served from Core 0.51.10, stored but not served by older versions, translators still limited to the four built-in types, `mode = translator` on them is Core's 422); under `### Changed`, the contract, the default test Core and the stub Core are now 0.51.10, upstream still says `0.51.9` in `info.version`, and the minimum Core version is still 0.51.0. Verify: `make lint-md` passes.
- [x] 4.3 Run `test -z "$(gofmt -l .)"`, `go vet ./...`, `make lint` and `terraform fmt -check -recursive`, and confirm `make docs` leaves no further change under `docs/`. Verify: all clean.
- [x] 4.4 Run `openspec validate sync-core-0-51-10 --strict`. Verify: it reports the change valid.

## Workflow follow-up

- Archive the change after review, which merges the `local-ephemeral-core` and `deployment-interface-keys` deltas into `openspec/specs/`.
