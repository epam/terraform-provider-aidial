# policy-resource Specification

## Purpose

Defines the `aidial_policy` resource and data source and the policy client methods: a budget or a cap on the spend of a cost object, stored in DIAL Core's preview policy API.

## Requirements

### Requirement: Policy client methods

`internal/client/policy.go` SHALL provide `GetPolicy(ctx, bucket, path)`, `SavePolicy(ctx, bucket, path, policy)` and `DeletePolicy(ctx, bucket, path)`, following the existing client conventions. The body SHALL use the camelCase keys Core uses (`displayName`) and omit unset fields. It SHALL NOT send `id` or `costObject`.

#### Scenario: Request conventions
- **WHEN** any policy method calls the API
- **THEN** it sends the `Api-Key` header and does not use ETag, `If-Match` or `If-None-Match` headers

#### Scenario: API error
- **WHEN** a request returns a non-2xx status other than the GET/DELETE 404 cases
- **THEN** the error includes the status and the response body, so Core's 409 and 422 messages reach the user

#### Scenario: PUT response
- **WHEN** `SavePolicy` receives a successful response
- **THEN** the body is treated as `{"name": ...}` only and the resource re-reads via GET

#### Scenario: Policy not found
- **WHEN** `GetPolicy` receives `404`
- **THEN** it returns `nil, nil`

#### Scenario: Idempotent delete
- **WHEN** `DeletePolicy` receives `404`
- **THEN** it returns success

### Requirement: aidial_policy identity

The provider SHALL expose resource `aidial_policy` with `id` (computed, `<bucket>/<path>`), `bucket` (required, only `platform`, replace on change) and `path` (required, replace on change). `path` SHALL be `<name>` or `<costObject>/<name>` with non-empty segments; a path with a folder is a project policy of that cost object. See `resource-identity`.

#### Scenario: Unsupported bucket
- **WHEN** `bucket` is not `platform`
- **THEN** validation fails at plan time

#### Scenario: Malformed path
- **WHEN** `path` is empty, has an empty segment, or has more than two segments
- **THEN** validation fails at plan time

#### Scenario: Immutable identity
- **WHEN** `bucket` or `path` changes
- **THEN** Terraform plans replacement

### Requirement: aidial_policy attributes

The resource SHALL have required `kind` (`budget` or `cap`), `quantity` (`cost`, `tokens` or `requests`), `per` (list of strings) and `cost` (object with optional numbers `day` and `month`), and `object` (set of strings, because Core returns it sorted). It SHALL have optional `priority` (number), `display_name` and `subject` (list of rules). It SHALL NOT have `id`, `cost_object`, `broker`, `harness`, `packages` or `attached_to`, because Core rejects them on a policy.

#### Scenario: Invalid enum
- **WHEN** `kind` or `quantity` is outside its values
- **THEN** validation fails at plan time

#### Scenario: Unsupported attribute
- **WHEN** a configuration sets `packages` or `attached_to`
- **THEN** validation fails because the attribute does not exist

### Requirement: Policy per and cost validation

`per` SHALL be one of `[]`, `["subject"]`, `["object"]` or `["subject","object"]`, in that order, and `cost` SHALL set at least one of `day` and `month`.

#### Scenario: Unsupported per
- **WHEN** `per = ["project"]` or `["object","subject"]`
- **THEN** validation fails at plan time

#### Scenario: Empty cost
- **WHEN** `cost` sets neither `day` nor `month`
- **THEN** validation fails at plan time

### Requirement: Policy priority by kind

`priority` SHALL be required when `kind` is `budget` and SHALL NOT be set when `kind` is `cap`. When `kind` is unknown at plan time the check SHALL be skipped. The provider SHALL NOT check `quantity` against `kind`; Core answers 422.

#### Scenario: Budget without priority
- **WHEN** `kind = "budget"` and `priority` is not set
- **THEN** validation fails at plan time

#### Scenario: Cap with priority
- **WHEN** `kind = "cap"` and `priority` is set
- **THEN** validation fails at plan time

#### Scenario: Quantity not checked
- **WHEN** `kind = "cap"` and `quantity = "requests"`
- **THEN** the provider sends it and Core's 422 ("a cap must have quantity 'cost'") reaches the user

### Requirement: Policy object set

`object` SHALL be a non-empty set of strings: deployment names, `@<package>` references, or the single element `*`. The provider SHALL send a set that is exactly `{"*"}` as the JSON string `"*"` and every other set as a sorted array, and SHALL read a JSON string back as a one-element set. Core decides whether package references exist and whether `*` is mixed with names.

#### Scenario: All deployments
- **WHEN** `object = ["*"]`
- **THEN** the request body has `"object": "*"` and state reads back `["*"]` with no plan difference

#### Scenario: Named deployments
- **WHEN** `object = ["gpt", "claude"]`
- **THEN** the request body has `"object": ["claude", "gpt"]` and state reads back the same set, whatever order Core returns

#### Scenario: Empty set
- **WHEN** `object = []`
- **THEN** validation fails at plan time (Core rejects it)

### Requirement: Policy subject rules

`subject` SHALL be an optional list of rules, each with required `function` (`TRUE`, `FALSE`, `EQUAL`, `CONTAIN` or `REGEX`), optional `source` and optional `targets` (list of strings, order kept). The schema and mapping SHALL be shared with `aidial_policy_assignment`. An explicitly empty `subject` list SHALL fail validation, because Core rejects it.

#### Scenario: Rule round trip
- **WHEN** `subject = [{ function = "EQUAL", source = "roles", targets = ["admin"] }]`
- **THEN** the request body sends `function`, `source` and `targets`, and they read back unchanged

#### Scenario: Invalid function
- **WHEN** `function` is outside the enum
- **THEN** validation fails at plan time

### Requirement: Policy state consistency

Create and update SHALL re-read the policy with GET after PUT. A policy that is gone on refresh SHALL be removed from state. Absent collections SHALL read back as null, a configured `per = []` SHALL stay an empty list, and Core-filled values SHALL read back without an error. Core's `id` and echoed `costObject` SHALL be ignored.

#### Scenario: Removed outside Terraform
- **WHEN** refresh gets 404
- **THEN** the resource is removed from state

#### Scenario: No drift after apply
- **WHEN** a budget and a cap are applied and planned again
- **THEN** the plan is empty

#### Scenario: Referenced policy delete
- **WHEN** Core answers 409 to deleting a policy that assignments reference
- **THEN** the resource returns an error that carries Core's message and keeps the policy in state

### Requirement: Policy import

The resource SHALL support import by `<bucket>/<path>`, splitting at the first `/`, so `platform/proj1/pol1` gives bucket `platform` and path `proj1/pol1`.

#### Scenario: Import with folder
- **WHEN** `platform/proj1/pol1` is imported
- **THEN** `bucket` is `platform` and `path` is `proj1/pol1`

#### Scenario: Malformed ID
- **WHEN** the ID has no `/` or an empty part
- **THEN** import fails with an error that names the expected format

### Requirement: aidial_policy data source

The data source `aidial_policy` SHALL take `bucket` and `path` (required, same validation as the resource) and expose the resource's attributes as computed. A missing policy SHALL be an error naming bucket and path.

#### Scenario: Found
- **WHEN** the policy exists
- **THEN** its attributes equal those the resource would hold

#### Scenario: Not found
- **WHEN** Core returns 404
- **THEN** the data source fails with an error naming bucket and path

### Requirement: Policy API is a preview

The descriptions of `aidial_policy` and its generated docs SHALL say that the DIAL Core policy API is a preview and may change, and that `@<package>` references need a package created outside Terraform.

#### Scenario: Docs note
- **WHEN** `make docs` runs
- **THEN** the policy resource and data source pages contain the preview note
