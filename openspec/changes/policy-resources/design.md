# Design

## Context

Probing DIAL Core 0.51.0 (the `tests/core` image) showed:

- **Policies.** `id` is returned as the full path (`proj1/pol1`); a body `id` that differs from the path, or a `costObject` that differs from the folder, gets 422. Core echoes `costObject` only when it was sent. At most one folder level (`a/b/c` is 400). Unknown fields are 400.
- **Ordering.** `object` is returned sorted; `subject` rules and `targets` keep their order. A tie in `priority` between two budgets gave no 409 in a plain test.
- **Required and cross-field rules (422).** `kind`, `per` and `cost` (at least `day` or `month`) are required. Budget and cap both need `quantity = cost`; a budget needs `priority`, a cap must not have one. `per` is one of `[]`, `["subject"]`, `["object"]`, `["subject","object"]`. `subject` may not be an empty list. `attachedTo`, `broker`, `harness` and `packages` are rejected on a policy.
- **`object`.** `"*"` (bare string only; `["*"]` is 400), `"@pkg"` or `["@pkg"]` (the package must exist, else 422), or a non-empty list of deployment names.
- **Assignments.** `policy` is required and must exist. The assignment's `costObject` must be in the body and equal the path folder; `subject` must be pinned by the policy or the assignment. `expiresAt` must be ISO-8601 with an offset. `attachedTo` is `<costObject>/<id>`. A self-applying cap (one that pins its own `subject`) takes no assignment. `id` is the full path.
- **Deletes.** DELETE of a missing entity is 404. Deleting a policy with assignments is 409 naming them. A policy and an assignment PUT return `{"name": "<path>"}`.

## Goals / Non-Goals

**Goals:**
- Match what Core 0.51.0 accepts, as observed, with typed attributes.
- Keep the existing identity, client and state conventions.

**Non-Goals:**
- No packages, no `broker`/`harness`/`packages`, no `aidial_file_*` data sources, no listing.
- No ETag or `If-None-Match`, so a create can overwrite an existing policy of the same path (same as other resources).
- No client-side replication of Core's other 422 rules.

## Decisions

- **Identity.** `bucket` is `platform` only and `path` is non-empty; both force replacement; `id` is `<bucket>/<path>`. Policy path: 1 or 2 non-empty segments. Assignment path: exactly 2. The client keeps the `/` separators (like toolsets).
- **`id` and `costObject` are not attributes.** A policy never sends them. An assignment sends `costObject` from the path folder and exposes it as computed `cost_object`.
- **`object` is a set of strings.** Core returns the names sorted, so a list in config order fails with "inconsistent result after apply" (found against the real Core). On write, a set that is exactly `{"*"}` is sent as the string `"*"`; any other set is sent as a sorted array. On read, a string becomes a one-element set. An empty set is rejected by Core.
- **`per` is a required list of strings** with an `OneOf` validator on the elements and a plan-time check for the four allowed combinations.
- **`cost`** is an object with optional `day` and `month` numbers and a validator that at least one is set.
- **`subject`** keeps Core's order (rules and `targets` come back as sent, checked against Core 0.51.0). It is a list of `{function, source, targets}` (`function` required, enum `TRUE|FALSE|EQUAL|CONTAIN|REGEX`; `targets` a list), shared by policy and assignment in `policy_shared.go`, with one mapping.
- **Budget vs cap.** `kind` enum `budget|cap`; a config validator requires `priority` for a budget and forbids it for a cap. `quantity` is a free enum `cost|tokens|requests`; Core's rule that it must be `cost` stays Core's.
- **`policy` on an assignment** is a string holding the policy's path (`aidial_policy.x.path`), so Terraform orders create and destroy.
- **Null vs empty.** Absent collections read back as null; a configured empty `per = []` stays an empty list (Core returns `[]`). `subject` has no empty form.
- **Preview note** in the resource and data source `MarkdownDescription`; `make docs` carries it.
- **Testing.** Unit tests use a fake Core with the observed behaviour. Acceptance tests and the integration manifest run against the real Core.

## Risks / Trade-offs

- Core's preview API may change; the docs say so, and the omitted fields can be added later.
- The CI Core image (`latest`) might differ from 0.51.0 or not serve the policy API; verify early and tell the user before skipping any test.
- The `{"*"}` to `"*"` mapping hides a Core quirk; if Core later accepts `["*"]` both forms still work.
- Plan-time duplicates of Core rules (`priority`, `cost`, `per`) could go stale; they are limited to rules the contract states.
