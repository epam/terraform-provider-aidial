# model-schema Specification

## Purpose

Define the Terraform resource shape for `aidial_model`, implemented in `model_resource.go`.

## Requirements

### Requirement: Model Terraform resource

The provider SHALL expose a resource named `<provider>_model` (e.g. `aidial_model`) implemented in `model_resource.go`, matching `role_resource.go` conventions.

The schema SHALL include:

- `id` (computed)
- `bucket` (required, must be `platform`, replace on change; see `resource-identity`)
- `path` (required, non-empty, replace on change; see `resource-identity`)
- `name` (optional, computed; model name sent to the API when configured, otherwise derived by DIAL Core from `path` and read back; see Name handling below)
- `api_name` (computed, canonical name returned by the API)
- `type` (required, one of `CHAT`, `COMPLETION`, `EMBEDDING`, `MODERATION`, `TRANSCRIPTION`, per DIAL Core `ModelType`; the last two are new in 0.51.0 and the provider does not restrict the value)
- `display_name`, `intro` (optional, computed; DIAL Core models these as `LocalizedValue`, i.e. either a plain string or a locale-keyed map of strings)
- `description`, `endpoint` (optional, computed)
- `user_roles` (optional, computed, set of strings)
- `responses_endpoint`, `display_version`, `icon_url`, `reference` (optional, computed)
- `deprecation_date`, `end_of_service` (optional, strings in the format DIAL Core accepts, e.g. an ISO date) and `provider_name` (optional, Core's `provider`; Terraform reserves `provider` as an attribute name), added with DIAL Core 0.50.2; not computed, unset means null in Core
- `forward_auth_token` (optional, computed, bool)
- `analytics_secured` (optional, computed, bool), added with DIAL Core 0.51.0 (`analyticsSecured`)
- `max_retry_attempts` (optional, computed, int)
- `author` (optional, computed)
- `status` (computed, when returned by API)
- `features` (optional, computed, nested object mapping DIAL model feature flags and endpoints)
- `limits` (optional, computed, nested object: `max_prompt_tokens`, `max_completion_tokens`, `max_total_tokens`)
- `pricing` (optional, computed, nested object: `unit` and the rates `prompt`, `completion`, `cache_read`, `cache_write`). Each rate is an optional, computed nested object mapping DIAL Core's `PricingRate`: `rate` (flat price string), or `test` (`field`, `operator` one of `==`, `!=`, `>`, `<`, `>=`, `<=`, `value`, all required) with `if_true` and `if_false`. `if_true`/`if_false` are dynamically typed because Terraform schemas cannot nest recursively: each is a flat price string, or an object with the same attributes as the rate (`rate`, or `test` with `if_true` and `if_false`), to any depth. `rate` conflicts with `test`/`if_true`/`if_false`; `test`, `if_true` and `if_false` require each other, and the shape of nested objects is validated at plan time. State keeps the configured form of a branch (`"1"` versus `{ rate = "1" }`) while it describes the same price as Core's answer; otherwise, and after import, a flat price is a string and a condition an object holding only the attributes that are set. Plain strings are no longer accepted for a rate itself (breaking change; write `prompt = { rate = "0.000002" }`).
- `upstreams` (optional, computed, list of nested objects: `endpoint`, `responses_endpoint`, `id`, `extra_data`, `key`, `secret_extra_data`, `tier`, `weight`, `base_url`, `auth_type` (`API_KEY`, `BEARER` or `CUSTOM_HEADER`), `auth_header_name` (required with `CUSTOM_HEADER`, not allowed otherwise)); `secret_extra_data` is a write-only string per DIAL Core `Upstream`, not a map; `extra_data` is likewise documented as a write-only string in the spec but is modeled here as a map (see Implementation Notes — verified against real API behavior, not just the spec text); per-upstream `interfaces` is a field in DIAL Core's `Upstream` schema and is not implemented (distinct from the model-level `interfaces` below); `key` and `secret_extra_data` are optional, sensitive and not computed: DIAL Core never returns them (`writeOnly`), so state keeps the configured values by list position (an upstream without `key` plans as unset, not "(known after apply)"); after import they are null; `extra_data` is decoded from either an object (DIAL Core 0.48.1) or a string holding a JSON object (newer Core, matching the OpenAPI `string` type); it is always sent as an object, and non-string values are kept as their JSON text.
- `dependencies`, `description_keywords`, `input_attachment_types`, `interceptors`, `fields_hashing_order` (optional, computed, sets of strings)
- `override_name` (optional, computed, string override of the model name presented to clients)
- `base_url` (optional, string; model-level `baseUrl` that completes `interfaces` entries without their own `base_url`)
- `embedding_dimensions` (optional, integer; sent as `embeddingDimensions`): dimensions of the embeddings returned by an embedding model
- `responses_defaults` (optional, free-form object, a Terraform dynamic attribute; sent as `responsesDefaults`): same semantics as `defaults`, applied to Responses API requests
- `created_at`, `updated_at` (optional, not computed, integer Unix epoch in milliseconds, at least 0; sent as `createdAt` / `updatedAt` only when configured). Core stores them verbatim and never sets them, so an omitted value is cleared on the next apply and a value set outside Terraform plans as a change to null. The data sources keep them computed-only. See `openspec/specs/model-timestamps`
- `default_headers` (optional, computed, map of string to string)
- `interfaces` (optional, computed, map keyed by DIAL Core interface type; the keys are validated against the four built-in `InterfaceType` values (`openaiChatCompletions`, `openaiEmbeddings`, `openaiResponses`, `anthropicMessages`) and the three decision interfaces DIAL Core 0.51.10 serves (`openaiDecisions`, `geminiDecisions`, `typesafeSystemOne`; see `openspec/specs/deployment-interface-keys`), and sent as written, in Core's camelCase, while the attributes inside each entry are snake_case; each entry models `base_url`, `mode` (`passthrough` or `translator`), `translator` (optional object `{base_url, in, out}`, sent flat as `{baseUrl, in, out}`; `in` and `out` accept only the four built-in `InterfaceType` values, never a decision key; see Interface translator), `override_paths` (map of string, sent as `overridePaths`) and `default_headers` (map of string, sent as `defaultHeaders`), all optional; DIAL Core's `DeploymentInterface` also allows `defaults` and a nested `features` block per interface, which are not implemented)
- `defaults` (optional, free-form object, a Terraform dynamic attribute): sent to DIAL Core as-is, matching the API's `MapStringObject` (e.g. `max_tokens`, `custom_fields`, `tools`). Keys inside it are not renamed. It must be an object. On read the configured value is kept when the API returns equivalent JSON; otherwise the API value is stored (objects as objects, arrays as tuples). An unset `defaults` stays null when the API returns `{}` or omits it, and a configured `{}` stays `{}`. Schema version 1: state written by schema version 0 (where `defaults` only modeled `tools = [{ type, static_function = { name } }]`) is upgraded automatically to the same JSON
- `tokenizer_model` (optional, computed, string; sent as `tokenizerModel`): model whose tokenizer DIAL Core uses for token counting, e.g. `gpt-4-0314`. Also exposed by the `aidial_file_model` data source
- `max_input_attachments` (optional, computed, integer; sent as `maxInputAttachments`): maximum number of attachments in one request. Also exposed by the `aidial_file_model` data source
- `catalog_schema_id` (optional, string; sent as `catalogSchemaId`): URI of the catalog schema (see `aidial_catalog_schema`) describing `catalog_properties`
- `catalog_properties` (optional, free-form object, a Terraform dynamic attribute; sent as `catalogProperties`): handled like `defaults` (arbitrary JSON values, keys not renamed, must be an object, configured value kept when the API returns equivalent JSON, unset stays null for `{}`/omitted)

`id` SHALL be composed as `<bucket>/<path>`.

#### Scenario: Resource registration
- **WHEN** provider resources are registered
- **THEN** `aidial_model` is included in the resource list

#### Scenario: Immutable identity attributes
- **WHEN** `bucket` or `path` changes
- **THEN** Terraform plans replacement

#### Scenario: Stable resource ID
- **WHEN** model exists remotely
- **THEN** `id` is persisted as `<bucket>/<path>` across refreshes

#### Scenario: Identity attributes required
- **WHEN** `bucket` or `path` is omitted from configuration
- **THEN** validation fails at plan time

Name handling: DIAL Core addresses a model only by `bucket` and `path` and ignores the `name` in the request body, so `name` carries no identity. When `name` is configured the provider sends it and keeps the configured value in state; when omitted the provider sends none, and `name` is taken from the API response on create, then kept stable across plans.

#### Scenario: Name omitted
- **WHEN** a config sets `bucket` and `path` but not `name`
- **THEN** the model is created, no `name` is sent, and `name` in state equals `api_name`

#### Scenario: Name configured
- **WHEN** a config sets `name`
- **THEN** `name` is sent and the configured value is kept in state, whatever the API returns

#### Scenario: Name added or removed later
- **WHEN** `name` is added to, changed in or removed from a config with `bucket` and `path` unchanged
- **THEN** the plan updates in place or shows no change, and never plans replacement

#### Scenario: Flat pricing rate
- **WHEN** a config sets `pricing.prompt = { rate = "0.000002" }`
- **THEN** the rate is sent to DIAL Core as the plain string `"0.000002"` and read back as `rate` with `test`, `if_true` and `if_false` null

#### Scenario: Conditional pricing rate
- **WHEN** a config sets a rate with `test = { field = "promptTokens", operator = ">", value = "100000" }`, `if_true` and `if_false`
- **THEN** DIAL Core receives an object with `test` (a numeric `value` as a JSON number), `ifTrue` and `ifFalse`, and the next plan shows no change

#### Scenario: Invalid pricing rate
- **WHEN** a rate sets `rate` together with `test`, `if_true` or `if_false`, sets `test` without both branches, or sets a branch without `test`, uses an unknown `operator`, or nests an object that is not a valid rate
- **THEN** validation fails at plan time

#### Scenario: Nested pricing condition
- **WHEN** a config sets `if_true` to an object with its own `test`, `if_true` and `if_false`, to any depth
- **THEN** the nested condition is sent to DIAL Core and kept in state as configured, and the next plan shows no change

## Implementation Notes

- Optional-only versus optional+computed attributes follow DIAL Core's defaults; see the "Null and empty values stay distinct" requirement in `model-state-consistency`.

- Nested attributes (`features`, `limits`, `pricing`, `upstreams`) are represented as Terraform object/list types built and unpacked via `types.ObjectValue`/`types.ListValue` helpers to keep plan/state conversions consistent.
- Schema verified against the DIAL Core OpenAPI spec (`openapicore/open_api_core.yaml`, `Models` tag / `Model`, `Features`, `Pricing`, `PricingRate`, `Upstream` schemas). Current known gaps in `model_resource.go` / `client.go` versus that contract:
  - `display_name` and `intro` are modeled as plain strings; the API allows a locale map (`LocalizedValue`) as well.
  - `pricing` rates: a flat rate is written to Core as a plain JSON string (the legacy form); a conditional rate as an object with `test`, `ifTrue`, `ifFalse`, where a branch is a plain string or, for nested conditions, an object; a numeric `test.value` is sent as a JSON number. Core's response may use either form. Verified against Core 0.50.1 by `TestAccModel_conditionalPricing`, including nested conditions.
  - `upstreams[].secret_extra_data` is modeled as a map; the API defines it as a single write-only string.
  - `upstreams[].extra_data` is modeled as a map (`map[string]string`), but the checked-in OpenAPI spec types `Upstream.extraData` as a plain write-only string — this was deliberately changed based on observed real API behavior, the same category of spec/reality drift as `role-client`'s `FlexibleFloat64` cost-limit handling.
  - Per-upstream `interfaces` is not implemented. `upstreams[].base_url`, `upstreams[].auth_type` and `upstreams[].auth_header_name` are implemented.
  - `upstreams[].authType` is an `UpstreamAuthConfig` object in the 0.50.1 contract (`type`: `API_KEY`, `BEARER` or `CUSTOM_HEADER`; `headerName`: required for `CUSTOM_HEADER`, not allowed otherwise). It is modeled as two flat attributes, `auth_type` and `auth_header_name`. The request sends `authType` as the plain enum string, which every Core version accepts, and as a `{"type", "headerName"}` object only when `auth_header_name` is set or `auth_type` is `CUSTOM_HEADER`, so `CUSTOM_HEADER` needs Core 0.50 or newer. Verified against Core 0.50.1: both the string and the object form are accepted, Core always returns the object (`headerName: null` for the other types, and `API_KEY` when none was sent), `CUSTOM_HEADER` without a header name and a header name with another type are rejected with HTTP 400. The schema rejects both combinations at plan time (cross-attribute validators on `auth_type` and `auth_header_name`). A Core older than 0.50 rejects the object form and `CUSTOM_HEADER`.
  - `upstreams[].auth_type` was a string in the earlier OpenAPI contract (`UpstreamAuthType`), but some DIAL Core versions return `authType` as a JSON object (e.g. `{}` when none is configured). `client.ModelUpstream` decodes it tolerantly: a string is used as is, an object is unwrapped through a string `name`, `type` or `value`, and any other object, `null` or an absent field becomes unset (null in state). Same category of spec/reality drift as `extra_data`.
  - Per-interface `defaults` and `features`, the `name` and `inline` forms of `TranslatorRef` (DIAL Core 0.50.9 rejects them and accepts only a flat translator), and per-upstream `interfaces`, are not implemented.
  - `embedding_dimensions`, `responses_defaults`, `created_at`, `updated_at`, `interfaces[].mode`/`override_paths`/`default_headers` and `upstreams[].base_url`/`auth_type` were previously listed here as gaps but are now implemented.
  These are tracked as follow-up work, not yet reflected in `model_resource.go`.
  - `override_name`, model-level `base_url`, model-level `interfaces` (`base_url` only), `default_headers`, `defaults` (`tools`/`static_function` only), `fields_hashing_order`, and `features.skills_supported` were previously listed here as gaps but are now implemented.

### Requirement: Interface translator

Applies to every resource that reuses the `interfaces` schema (`aidial_model`, `aidial_toolset`, `aidial_interceptor`, `aidial_application`) and to the matching data sources.

`interfaces.<type>.translator` SHALL be an optional object with optional strings `base_url`, `in` and `out`. DIAL Core 0.50 (checked against 0.50.2 and 0.50.9) reads and writes it as a flat `{baseUrl, in, out}` and rejects any other key with 400, including the `name` and `inline` of the OpenAPI `TranslatorRef`. Core requires `baseUrl` and `out`; `in` is optional and Core does not default it, so the provider sends only what is configured. `aidial_translator` keeps all three attributes required.

Validation SHALL run at plan time and SHALL skip unknown values: `translator` is allowed only when `mode` is `translator`, and `mode = "translator"` requires `translator.base_url` and `translator.out`.

State SHALL mirror the configuration: an attribute left null in the configured `translator` stays null even if Core returns a value, and an entry configured without `translator` has a null `translator`. Without a prior entry (data sources, import) Core's translator is reported as is. In data sources `translator` is computed-only.

#### Scenario: Translator on an interface
- **WHEN** `mode = "translator"` and `translator = { base_url = "http://t", out = "openaiResponses" }` are set
- **THEN** the request sends `"translator": {"baseUrl": "http://t", "out": "openaiResponses"}` without `in`, and a re-plan shows no change

#### Scenario: Translator mode without a translator
- **WHEN** `mode = "translator"` is set and `translator` is missing, or lacks `base_url` or `out`
- **THEN** validation fails at plan time

#### Scenario: Translator without translator mode
- **WHEN** `translator` is set and `mode` is `passthrough` or unset
- **THEN** validation fails at plan time
