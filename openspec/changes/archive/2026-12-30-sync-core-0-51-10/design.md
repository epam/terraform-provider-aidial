# Design

## Context

The contract diff against 0.51.0 touches no schema a resource or data source maps (see proposal.md), so the refresh itself is mechanical. `scripts/update-openapi.sh` already rewrites `openapicore/open_api_core.yaml`, `openapicore/SOURCE.md` and `DEFAULT_CORE_VERSION` in `scripts/core.sh`; CI and the local runners take their Core image tag from that last value. `stub/docker-compose.yml` pins its own image tag and is not touched by the script.

The provider's `interfaces` attribute is built once in `deployment_shared.go` (`interfacesResourceAttribute`) and reused by models, toolsets, interceptors, applications and routers. Its map keys and the translator `in` and `out` values are all checked against one list, `modelInterfaceTypes` in `model_resource.go`, which mirrors the contract's `InterfaceType` enum. `aidial_translator` uses the same list.

Upstream Core 0.51.10 serves three more APIs from the `interfaces` map (an `InterfaceDefinition` in its source, absent from the contract). Probes of a live Core showed:

| Probe | 0.51.10 | 0.51.0 |
|---|---|---|
| PUT a decision key on a model, toolset, application, interceptor or router | 200, read back | model: 200, read back |
| PUT an unknown key (`fooBar`) | 200, read back | 200, read back |
| `mode = translator` on a decision key (model, application, router) | 422 "cannot be served by a translator" | not probed |
| translator `out` or `aidial_translator` `out` = a decision key | 400, not in `InterfaceType` | not probed |
| `override_paths` and `default_headers` on a decision entry | stored and read back | not probed |

## Goals / Non-Goals

**Goals:**
- Move the contract, the test Core and the stub Core to 0.51.10 together, so they never name different releases.
- Let a user declare the three decision keys on every resource that has `interfaces`, with plan-time protection against typos kept.

**Non-Goals:**
- Modeling the new inference, consent or budget-status additions. The provider does not call those APIs.
- Exercising the decision APIs through Core. Only the management API that stores the declaration is tested.
- Validating `override_paths` keys. The provider never did, and Core's own key set changed in 0.51.10.
- Raising the minimum Core version the docs state.

## Decisions

- **Refresh with the existing script, not by hand.** `make openapi TAG=0.51.10` keeps the byte-for-byte copy, the provenance file and the default image tag in step, as `core-openapi-contract` requires.
- **Leave the `info.version` mismatch as upstream wrote it.** The 0.51.10 tag still says `0.51.9`; the file records what the document says, so the explanation goes in the `CHANGELOG.md` entry, as for 0.51.0 and `0.51.0-rc.6`.
- **Move the stub Core in the same change**, so the manual `Stub Core apply` workflow checks the same Core as CI.
- **Extend the key list instead of removing the validator.** Core stores any key (`fooBar` returned 200 on both versions), so the allow-list is the only protection against a typo such as `openaiChatCompletion`. The map-key list becomes seven keys.
- **Keep two lists.** `modelInterfaceTypes` stays the four built-in types and keeps serving translator `in` and `out` and `aidial_translator`, because Core answers 400 for a decision type there. A new list holds the map keys: the four plus the decision keys. One list would let a user write a translator Core rejects.
- **Widen the shared attribute, not only models.** All five resource types accepted the keys in the probes, so a model-only allow-list would need a parameter and would make the same field behave differently by resource for no Core reason. Data sources have no key validator and return what Core stores.
- **Do not add a plan-time check for `mode = translator` on a decision key.** Core's 422 names the interface and the reason, and the provider's convention is to leave Core-owned rules to Core's message. A copy of the rule would have to track Core's list of built-in interfaces.
- **State the version in the attribute description and the changelog, not in validation.** Core 0.51.0 stores the keys and ignores them, so rejecting them on an older Core is impossible for the provider (it does not know the Core version) and not needed.
- **Edit `openspec/model-schema/spec.md` directly** for the key list, because deltas cannot target specs outside `openspec/specs/`. The new keys' behavior is owned by the `deployment-interface-keys` delta.
- **A failure in the 0.51.10 run is fixed here only if it is a provider bug that is small and local.** None occurred.
- **Fix the "defaults to `latest`" wording in the spec and `AGENTS.md`, not the scripts.** The scripts already default to the contract tag. Only plain `docker compose` defaults to `latest`.

## Risks / Trade-offs

- [The contract does not show this kind of change] → The interface keys were found by reading upstream code and probing a live Core. The integration manifests now set a decision key, so CI would catch Core dropping them.
- [Upstream may add more `InterfaceDefinition` keys in later patches] → Each one is another entry in the list; there is no way to read the list from Core. The allow-list trade-off above accepts that.
- [Docs generated from the attribute description change on five resources] → `make docs` regenerates them and CI checks for drift. The tool is not installed on every machine, so the task says when it was run.
- [A decision key on Core 0.51.0 to 0.51.9 does nothing] → The attribute description and the changelog say so; the provider cannot detect the Core version.
- [No Docker daemon in the devcontainer] → Start the Core on the host with `scripts/core.sh up` and let the runner scripts connect to it, as `CONTRIBUTING.md` describes.
