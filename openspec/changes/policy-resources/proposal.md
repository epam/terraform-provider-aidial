# Proposal

## Why

DIAL Core 0.51.0 serves a policy API (`/v1/policies` and `/v1/policy_assignments`, both `x-preview`) that sets budgets and caps on spend per cost object, but the provider cannot create, read or look up a policy or an assignment. Users have to manage them outside Terraform.

## What Changes

- Add resource `aidial_policy` and data source `aidial_policy` (by `bucket`/`path`). `path` is `<name>` or `<costObject>/<name>`; a policy in a folder is a project policy of that cost object.
- Add resource `aidial_policy_assignment` and data source `aidial_policy_assignment` (by `bucket`/`path`). `path` is `<costObject>/<id>`.
- Typed schema for what the contract shapes: `kind`, `quantity`, `per`, `object` (a set, because Core sorts it), `cost`, `priority`, `subject` rules, and for assignments `policy`, `expires_at`, `attached_to` and the descriptive fields. The provider never sends `id` or `costObject` for a policy, and for an assignment it derives `costObject` from the path folder (Core requires it there).
- Leave out `broker`, `harness`, `packages` (Core answers 422 "not supported yet") and `attachedTo` on policies (422, it belongs to assignments). They can be added when Core enables them.
- Plan-time checks only for cheap, stable rules: `kind`/`per`/`function` enums, `cost` needs `day` or `month`, `priority` required for a budget and forbidden for a cap, path shape, `expires_at` as RFC 3339. Everything else is Core's 409/422 message, shown verbatim.
- Resource and data source descriptions say the Core policy API is a preview and may change.
- Add examples, unit and acceptance tests, an integration manifest with a null-vs-empty drift case, regenerated `docs/` and a `CHANGELOG.md` entry.
- Out of scope: policy packages (`/v1/packages`, a follow-up), `aidial_file_*` data sources (Core has no static-config policy endpoint), and listing/metadata endpoints. Referencing a package with `@<package>` in `object` works only for packages created outside Terraform.

## Capabilities

### New Capabilities
- `policy-resource`: the `aidial_policy` resource, its client methods and the `aidial_policy` data source.
- `policy-assignment-resource`: the `aidial_policy_assignment` resource, its client methods and the `aidial_policy_assignment` data source.

### Modified Capabilities
- `core-client-requests`: policy and assignment paths keep their single `/` folder separator unencoded, like toolsets.

## Impact

- New: `internal/client/policy.go`, `internal/provider/policy_shared.go`, `policy_resource.go`, `policy_data_source.go`, `policy_assignment_resource.go`, `policy_assignment_data_source.go`, tests, `examples/`, `tests/integration/`.
- Touched: `internal/provider/provider.go` (registration), `CHANGELOG.md`, `docs/`, `AGENTS.md` (resource lists and identity conventions).
- Needs a DIAL Core that serves the preview policy API (0.51.0 does). Existing configurations are unaffected.
