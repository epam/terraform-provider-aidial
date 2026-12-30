# deployment-interface-keys Specification

## Purpose

Define which keys the `interfaces` map accepts on the resources that share it, which interface types a translator may name, and which interface rules the provider leaves to DIAL Core.

## Requirements

### Requirement: Interface map keys
The `interfaces` attribute of `aidial_model`, `aidial_toolset`, `aidial_interceptor`, `aidial_application` and `aidial_router` SHALL accept as keys `openaiChatCompletions`, `openaiEmbeddings`, `openaiResponses`, `anthropicMessages`, `openaiDecisions`, `geminiDecisions` and `typesafeSystemOne`. Keys SHALL be sent as written, in Core's camelCase.

#### Scenario: Decision key on a model
- **WHEN** a model sets `interfaces = { openaiDecisions = { base_url = "https://decisions.example" } }`
- **THEN** the PUT body carries `interfaces.openaiDecisions` with that `base_url`, the state keeps the entry, and a re-plan shows no change

#### Scenario: Every shared resource accepts the new keys
- **WHEN** a toolset, interceptor, application or router sets `geminiDecisions` or `typesafeSystemOne` in `interfaces`
- **THEN** validation passes and DIAL Core's stored entry is read back under the same key

#### Scenario: Unknown key
- **WHEN** a configuration uses an `interfaces` key outside the seven above, such as `openaiChatCompletion`
- **THEN** validation fails at plan time and lists the accepted keys

### Requirement: Decision interface entries
An entry under a decision key (`openaiDecisions`, `geminiDecisions`, `typesafeSystemOne`) SHALL support the same attributes as any other entry: `base_url`, `mode`, `translator`, `override_paths` and `default_headers`. The provider SHALL send `override_paths` and `default_headers` as configured and SHALL NOT check `override_paths` keys.

#### Scenario: Headers and paths on a decision entry
- **WHEN** a decision entry sets `default_headers` and `override_paths`
- **THEN** both are sent and read back unchanged

### Requirement: Translator interface types stay built-in
`interfaces.<key>.translator.in` and `.out` and the `in` and `out` of `aidial_translator` SHALL accept only `openaiChatCompletions`, `openaiEmbeddings`, `openaiResponses` and `anthropicMessages`, because DIAL Core answers 400 for any other value.

#### Scenario: Decision type as translator output
- **WHEN** a translator or an interface translator sets `out = "openaiDecisions"`
- **THEN** validation fails at plan time and names the four accepted values

### Requirement: Translator mode on a decision key is left to Core
The provider SHALL NOT reject `mode = "translator"` on a decision key at plan time. It SHALL send the configuration and surface DIAL Core's answer, which is 422 "cannot be served by a translator".

#### Scenario: Translator on a decision key
- **WHEN** a decision entry sets `mode = "translator"` with a valid `translator`
- **THEN** the apply fails with DIAL Core's 422 message and nothing is stored

### Requirement: Decision keys name their Core version
The descriptions of the `interfaces` attribute SHALL state that the three decision keys are served from DIAL Core 0.51.10, and the changelog SHALL say that older versions store them without serving them.

#### Scenario: Generated documentation
- **WHEN** the documentation is generated
- **THEN** the `interfaces` section of each of the five resources lists the seven keys and the version for the decision ones
