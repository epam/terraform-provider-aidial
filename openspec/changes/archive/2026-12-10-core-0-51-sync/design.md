# Design

## Decisions

- **`analytics_secured` is optional and computed with `UseStateForUnknown`.** Whether Core fills in a default is unknown, and this shape is correct either way: a value Core returns reads back without an "inconsistent result" error, and an omitted one resolves to null.
- **Casing follows each resource.** Models, interceptors and aliases use `analyticsSecured`; toolsets and applications use `analytics_secured`, like their other keys (see `application-resource`, `toolset-resource`). This is a guess from the 0.50.1 behavior until probed (task 3.1).
- **`resource_dependencies` is a list of objects with a flat `target_url`** for `target.url`. `access` is a required non-empty set of `READ`/`WRITE`. `kind` defaults to `dial.resourceLink` when unset. `required` and `delegate` are optional and computed. The URL is only checked for non-empty, because a dependency is a request and Core checks it per request.
- **`budget` on keys is optional, not computed**, so an unset budget is not sent and reads back as null. Its `cost_object` and `policy` are required, because Core answers 400 for either missing and 422 for a policy that does not exist. The integration manifests do not set it, since there is no policy resource to create one.
- **Aliases keep the loose kind check for routers.** There is no router resource yet.
- **`analytics_secured` on aliases is kept only if Core accepts and echoes it on a stored alias** (task 3.2); otherwise it is removed from the alias resource and data sources.
