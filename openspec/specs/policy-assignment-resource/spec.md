# policy-assignment-resource Specification

## Purpose

Defines the `aidial_policy_assignment` resource and data source and the assignment client methods: applying a policy to a cost object, stored in DIAL Core's preview policy API.

## Requirements

### Requirement: Policy assignment client methods

`internal/client/policy.go` SHALL provide `GetPolicyAssignment`, `SavePolicyAssignment` and `DeletePolicyAssignment` with the same conventions as the policy methods (no ETag headers, 404 on GET is `nil, nil`, 404 on DELETE is success, `{"name": ...}` PUT response, non-2xx errors carry status and body). The body SHALL send `costObject`, which the client derives from the first segment of `path`, and SHALL NOT send `id`.

#### Scenario: Cost object from path
- **WHEN** an assignment at `proj1/a1` is saved
- **THEN** the request body contains `"costObject": "proj1"`

#### Scenario: Assignment not found
- **WHEN** `GetPolicyAssignment` receives `404`
- **THEN** it returns `nil, nil`

### Requirement: aidial_policy_assignment identity

The provider SHALL expose resource `aidial_policy_assignment` with `id` (computed, `<bucket>/<path>`), `bucket` (required, only `platform`, replace on change) and `path` (required, replace on change). `path` SHALL be exactly `<costObject>/<id>` with two non-empty segments.

#### Scenario: Unsupported bucket
- **WHEN** `bucket` is not `platform`
- **THEN** validation fails at plan time

#### Scenario: Malformed path
- **WHEN** `path` has no `/`, an empty segment, or more than two segments
- **THEN** validation fails at plan time

#### Scenario: Immutable identity
- **WHEN** `bucket` or `path` changes
- **THEN** Terraform plans replacement

### Requirement: aidial_policy_assignment attributes

The resource SHALL have required `policy` (string, the path of the policy), optional `subject` (the rule list shared with `aidial_policy`), `description`, `ticket`, `source`, `display_name`, `expires_at` and `attached_to` (strings), and computed `cost_object` (the first segment of `path`). `expires_at` SHALL be validated as RFC 3339 with an offset.

#### Scenario: Budget assignment round trip
- **WHEN** an assignment sets `policy`, `subject`, `description`, `ticket`, `source`, `display_name` and `expires_at`
- **THEN** the request body sends them and they read back unchanged, and `cost_object` equals the path folder

#### Scenario: Invalid expiry
- **WHEN** `expires_at = "tomorrow"`
- **THEN** validation fails at plan time

#### Scenario: Subject pinned by the policy
- **WHEN** the policy pins a subject and `subject` is omitted
- **THEN** the provider sends no `subject` and Core's answer reaches the user

#### Scenario: Subject missing everywhere
- **WHEN** neither the policy nor the assignment pins a subject
- **THEN** the provider sends the request and Core's 422 ("subject is pinned by neither the policy nor the assignment") reaches the user

### Requirement: Policy reference and delete ordering

`policy` SHALL be the path of an existing policy so that a reference such as `aidial_policy.x.path` gives Terraform the dependency. The provider SHALL NOT check that the policy exists. Core's 409 on deleting a referenced policy and 422 on an assignment that breaks a rule SHALL reach the user with Core's message.

#### Scenario: Reference creates a dependency
- **WHEN** `policy = aidial_policy.budget.path`
- **THEN** Terraform destroys the assignment before the policy

#### Scenario: Unknown policy
- **WHEN** the policy does not exist
- **THEN** Core's 422 ("Policy 'x' does not exist") reaches the user

### Requirement: Assignment state consistency

Create and update SHALL re-read the assignment with GET after PUT. An assignment that is gone on refresh SHALL be removed from state. Absent fields SHALL read back as null, and Core's `id` SHALL be ignored.

#### Scenario: Removed outside Terraform
- **WHEN** refresh gets 404
- **THEN** the resource is removed from state

#### Scenario: No drift after apply
- **WHEN** an assignment is applied and planned again
- **THEN** the plan is empty

### Requirement: Assignment import

The resource SHALL support import by `<bucket>/<path>`, splitting at the first `/`, and SHALL set `cost_object` from the imported path.

#### Scenario: Import
- **WHEN** `platform/proj1/a1` is imported
- **THEN** `bucket` is `platform`, `path` is `proj1/a1` and `cost_object` is `proj1`

#### Scenario: Malformed ID
- **WHEN** the ID has no `/` or an empty part
- **THEN** import fails with an error that names the expected format

### Requirement: aidial_policy_assignment data source

The data source `aidial_policy_assignment` SHALL take `bucket` and `path` (required, same validation as the resource) and expose the resource's attributes as computed. A missing assignment SHALL be an error naming bucket and path.

#### Scenario: Found
- **WHEN** the assignment exists
- **THEN** its attributes equal those the resource would hold

#### Scenario: Not found
- **WHEN** Core returns 404
- **THEN** the data source fails with an error naming bucket and path

### Requirement: Policy assignment API is a preview

The descriptions of `aidial_policy_assignment` and its generated docs SHALL say that the DIAL Core policy API is a preview and may change.

#### Scenario: Docs note
- **WHEN** `make docs` runs
- **THEN** the assignment resource and data source pages contain the preview note
