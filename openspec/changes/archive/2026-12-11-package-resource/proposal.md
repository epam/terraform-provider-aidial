# Proposal

## Why

DIAL Core 0.51.0 serves a package API (`/v1/packages/{bucket}/{path}`, `x-preview`): a named group of deployments that a policy can reference as `@<package>` in its `object`. The provider cannot create, read or look up a package, so a policy that names one needs a package created outside Terraform (the `policy-resources` change left this out).

## What Changes

- Add resource `aidial_package` and data source `aidial_package` (by `bucket`/`path`).
- Attributes: `deployments` (required list of deployment names), `description` (optional), and computed `reference` (`@<path>`), for use in `aidial_policy.object`.
- `bucket` is `platform` only and `path` is a single name without `/` (Core: `^[A-Za-z0-9._%:@\[\]()-]+$`). Both force replacement.
- The provider never sends `name`; Core derives it from the path.
- A delete while a policy references the package is Core's 409, shown verbatim.
- The description says the Core package API is a preview and may change.
- Add examples, unit and acceptance tests, an integration manifest, regenerated `docs/` and a `CHANGELOG.md` entry.
- Out of scope: an `aidial_file_package` data source (Core has no static-configuration endpoint), listing/metadata endpoints, and changes to `aidial_policy`.

## Capabilities

### New Capabilities
- `package-resource`: the `aidial_package` resource, its client methods and the `aidial_package` data source.

### Modified Capabilities
- `core-client-requests`: package methods follow the shared request conventions.

## Impact

- New: `internal/client/package.go`, `internal/provider/package_resource.go`, `package_data_source.go`, tests, `examples/`, `tests/integration/`.
- Touched: `internal/provider/provider.go`, `internal/provider/identity_test.go`, `CHANGELOG.md`, `docs/`, `AGENTS.md`, and the "packages" notes in the `aidial_policy` description and `CHANGELOG.md`.
- Needs a DIAL Core that serves the preview package API (0.51.0 does).
