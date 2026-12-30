# Design

## Context

`aidial_package` is the closest precedent: a preview, platform-only, single-name entity with a computed string that other resources refer to. `aidial_translator` and `aidial_file_translator` are the precedent for a file-config data source that sits in the same Go file as the API data source. `defaults` and the other free-form attributes already have conversion helpers (`freeFormObjectFromPlan`, `freeFormObjectToState` in `model_defaults.go`) that keep the configured value when Core returns equal JSON.

The plugin entity is small: `{pluginId, settings}`. What makes it different from the other resources is that it is validated against plugin code Core loads from jars at start (`plugins.dir`), and the provider can neither see nor load that code. Probes of a live Core 0.51.10 (see proposal.md, Impact) showed identity and body rules like packages, `settings` returned as `{}` when omitted, and a 422 for an unknown `pluginId` unless `config.write.softValidation` is on. The ephemeral test Core loads no plugin code.

## Goals / Non-Goals

**Goals:**
- Manage a plugin entity and read one, from the API and from static configuration.
- Let a configuration name a plugin from a model's, application's or interceptor's `base_url` and have Terraform order the two.
- Cover create, update, read, drift, import and delete against a real Core in the integration and acceptance runs.

**Non-Goals:**
- Listing the loaded plugin code (`/v1/admin/plugin-providers`) or the plugin metadata endpoint.
- A typed `dial-plugin://` attribute on `interfaces`, or plan-time checks of `base_url`.
- Loading real plugin code, or checking `settings` against a plugin's settings schema.
- The deprecated `type` alias of `pluginId`.

## Decisions

- **Copy the package shape for identity, lifecycle and import.** `bucket` is `platform` only, `path` is non-empty, both force replacement, `id` is `<bucket>/<path>`, create and update PUT then GET, 404 on read removes the resource, delete treats 404 as success. The path rule (no `/`) is Core's and is only stated in the description, as for packages, because Core's own 400 names the pattern.
- **`settings` is a dynamic attribute using the existing free-form helpers.** Its shape is defined by plugin code the provider cannot see, so a typed schema is impossible. Alternatives: a JSON string with `jsonencode` (unlike every other free-form attribute here, and prone to drift on key order), or `map(string)` (loses numbers, nesting and booleans, which plugin settings use). Optional and not computed: Core returns `{}` for an omitted value, and the helper keeps null when null was configured. A non-object fails when the request is built, as for `defaults`; no plan-time validator is added, to keep one behavior across attributes.
- **`url` is computed as `dial-plugin://<path>`**, not `reference`. It is the exact string a `base_url` takes, and naming it for what it is avoids a second convention next to the package's `@<path>`. Core does not guard deleting a plugin a deployment still names (204), so the dependency exists only for creation order and a tidy destroy order, and the description says a deployment whose plugin is gone fails at request time.
- **Send `pluginId` only.** Core still reads the deprecated `type` but never returns it, and rejects a body with both. The provider has nothing to gain from it.
- **Leave `pluginId` and `settings` checks to Core.** Whether an id is loaded and what a plugin accepts depend on the jars of that Core, and a provider-side copy would be wrong on any Core with different plugins. Core's 422 names the field (`pluginId`, `settings.<path>`) and is shown verbatim.
- **Both data sources live in `plugin_data_source.go`**, the same split as translators: `aidial_plugin` by `bucket`/`path`, `aidial_file_plugin` by `name`. The file data source computes `url` from the name.
- **Make the shared test Core accept unknown plugin ids with `config.write.softValidation: true`.** The ephemeral Core loads no plugin code and building a jar is out of scope. Alternatives considered:
  - *Build the upstream `plugin-samples` jar and mount it.* Gives a real id and settings check, but needs a Gradle build of the Core repository, and a plugin jar is built for one Core version, so every contract refresh would rebuild it.
  - *A second Core with soft validation only for plugin tests.* Keeps other tests strict, but the runners (`scripts/core.sh`, CI) start one Core, so it would need a second stack and port.
  - *Unit tests with a fake server only.* Leaves create, drift and import unproven against Core, which is the kind of gap that hid the interface keys.
  A fake server in unit tests still covers the 422 paths that soft validation turns off.
- **No `aidial_plugin_providers` data source now.** It is a different shape (a list, admin-only, no identity) with no precedent here, so it gets its own change if wanted.

## Risks / Trade-offs

- [`softValidation` is global to the test Core and may also relax checks other tests rely on, such as the alias target-kind check] → Run `make test-integration` and `make testacc` with it on and compare with the previous run (48 resources, 48 tests). If a test breaks, stop and take the jar or second-Core fallback before going on, because the setting must not weaken the existing suites.
- [Soft validation hides the real id and settings checks] → The unit tests drive the 422 responses through a fake server; the acceptance tests state in a comment that they run with soft validation.
- [The plugin API is a preview and may change] → The descriptions and changelog say so, as for packages and policies.
- [Behavior was probed on Core 0.51.10 only, though the endpoints exist in the 0.51.0 contract] → The changelog says "0.51.0 or newer" for the API and the tests run on the contract tag; an older Core is not tested.
- [A `dial-plugin://` base URL can name a plugin that does not exist: Core stored a model for `dial-plugin://ghost`] → Out of scope; the provider does not check `base_url`.
