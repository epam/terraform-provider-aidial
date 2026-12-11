# Design

## Context

Probing DIAL Core 0.51.0 showed:

- PUT returns `{"name": "<path>"}`; GET returns `name`, `status` (`valid`), `description` and `deployments`. A `name` in the body is accepted and ignored.
- `deployments` is required and must be a non-empty list: absent or `[]` is 400. Core keeps the order sent and keeps duplicates.
- A bucket other than `platform` answers 404 on PUT. A path with `/` (raw or `%2F`) is 400 (`^[A-Za-z0-9._%:@\[\]()-]+$`).
- DELETE of a missing package is 404. DELETE while a policy references it is 409 ("referenced by 1 policy(ies)").
- A policy `object` of `@<package>` requires the package to exist (422 otherwise).

## Decisions

- **Identity.** Same as translators: `bucket` is `platform` only, `path` non-empty, both force replacement, `id` is `<bucket>/<path>`. The client escapes `path` as one segment.
- **`deployments` is a list(string), required, at least one element.** Core preserves order and duplicates, so a list round-trips without churn. No set.
- **`description` is optional**, null when Core omits it.
- **`name` is not an attribute and is never sent.**
- **`reference` is computed** as `@<path>`. It is derived by the provider, not by Core, so a policy can write `object = [aidial_package.x.reference]` and Terraform orders the policy after the package (and the destroy before it, avoiding 409).
- **No ETag, no `If-None-Match`**, like the other resources. PUT is followed by GET.
- **`aidial_policy` is unchanged**, except that its description no longer says packages are unmanaged.

## Non-Goals

- No `aidial_file_package`, no listing, no client-side check that deployments exist.
