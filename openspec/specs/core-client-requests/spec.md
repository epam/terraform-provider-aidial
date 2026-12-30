# core-client-requests Specification

## Purpose

Defines how the provider's DIAL Core client turns resource addresses (bucket, path, name) into request URLs, so every value reaches Core as the single path parameter the API contract declares.

## Requirements

### Requirement: Path parameters are encoded as single segments
Each path parameter the client places in a request URL (`bucket` and `path` for roles, keys, models, routes, catalog schemas and application type schemas, `bucket` for toolsets, and `name` for file-sourced models, file-sourced application type schemas and file-sourced toolsets) SHALL be percent-encoded as one URL path segment, so reserved characters including `/`, `?`, `#`, `%` and space never change the request's path or query.

#### Scenario: Slash in a path
- **WHEN** a role is read with bucket `platform` and path `team/admin`
- **THEN** the request path is `/v1/roles/platform/team%2Fadmin`

#### Scenario: Query delimiter in a path
- **WHEN** a model is read with path `a?b`
- **THEN** the request path is `/v1/models/platform/a%3Fb` and the request has no query string

#### Scenario: File model name
- **WHEN** a file-sourced model named `a/b` is read
- **THEN** the request path is `/v1/admin/config/file/models/a%2Fb`

#### Scenario: Application type schema path
- **WHEN** an application type schema is read with bucket `platform` and path `apps/quick`
- **THEN** the request path is `/v1/schemas/platform/apps%2Fquick`

#### Scenario: File application type schema name
- **WHEN** a file-sourced application type schema named `a/b` is read
- **THEN** the request path is `/v1/admin/config/file/schemas/a%2Fb`

#### Scenario: File toolset name
- **WHEN** a file-sourced toolset named `a/b` is read
- **THEN** the request path is `/v1/admin/config/file/toolsets/a%2Fb`

#### Scenario: Plain names unchanged
- **WHEN** a parameter contains only letters, digits, `-`, `_`, `.` or `:`
- **THEN** it appears in the URL exactly as given

### Requirement: Toolset paths keep their slashes
A toolset `path` SHALL be sent with its `/` separators intact, with each segment between them percent-encoded on its own, because DIAL Core reads the path as folders and rejects an encoded slash.

#### Scenario: Toolset path
- **WHEN** a toolset is read with bucket `public` and path `team/tool`
- **THEN** the request path is `/v1/toolsets/public/team/tool`

#### Scenario: Reserved characters in a toolset path segment
- **WHEN** a toolset is read with path `a b/c?d`
- **THEN** the request path is `/v1/toolsets/public/a%20b/c%3Fd` and the request has no query string

### Requirement: Interceptor path parameters are encoded as single segments

The client SHALL percent-encode `bucket` and `path` of an interceptor, and `name` of a file-sourced interceptor, as one URL path segment each, like roles and models, so `/` and other reserved characters never change the request path. Core rejects `/` in an interceptor path in either form, so the error surfaces at apply.

#### Scenario: Slash in an interceptor path
- **WHEN** an interceptor is read with bucket `platform` and path `team/filter`
- **THEN** the request path is `/v1/interceptors/platform/team%2Ffilter`

#### Scenario: File interceptor name
- **WHEN** a file-sourced interceptor named `a/b` is read
- **THEN** the request path is `/v1/admin/config/file/interceptors/a%2Fb`

### Requirement: Application path keeps its folder separators

The client SHALL percent-encode each `/`-separated segment of an application `path`, and `bucket`, on its own, keeping the `/` between segments, like toolsets, because Core reads an application path as folders and rejects an encoded slash. The `name` of a file-sourced application SHALL be encoded as one segment.

#### Scenario: Nested application path
- **WHEN** an application is read with bucket `public` and path `team/app`
- **THEN** the request path is `/v1/applications/public/team/app`

#### Scenario: File application name
- **WHEN** a file-sourced application named `a/b` is read
- **THEN** the request path is `/v1/admin/config/file/applications/a%2Fb`

### Requirement: Alias path parameters are encoded as single segments

The client SHALL percent-encode `bucket` and `path` of an alias, and `name` of a file-sourced alias, as one URL path segment each, like roles and models, so `/` and other reserved characters never change the request path.

#### Scenario: Slash in an alias path
- **WHEN** an alias is read with bucket `public` and path `team/fast`
- **THEN** the request path is `/v1/aliases/public/team%2Ffast`

#### Scenario: File alias name
- **WHEN** a file-sourced alias named `a/b` is read
- **THEN** the request path is `/v1/admin/config/file/aliases/a%2Fb`

### Requirement: Translator path parameters are encoded as single segments

The client SHALL percent-encode `bucket` and `path` of a translator, and `name` of a file-sourced translator, as one URL path segment each, like roles and models, so `/` and other reserved characters never change the request path. Core rejects `/` in a translator path in either form, so the error surfaces at apply.

#### Scenario: Slash in a translator path
- **WHEN** a translator is read with bucket `platform` and path `team/openai`
- **THEN** the request path is `/v1/translators/platform/team%2Fopenai`

#### Scenario: File translator name
- **WHEN** a file-sourced translator named `a/b` is read
- **THEN** the request path is `/v1/admin/config/file/translators/a%2Fb`

### Requirement: Router path parameters are encoded as single segments

The client SHALL percent-encode `bucket` and `path` of a router, and `name` of a file-sourced router, as one URL path segment each, like interceptors, so `/` and other reserved characters never change the request path. Core rejects `/` in a router path, so the error surfaces at apply.

#### Scenario: Slash in a router path
- **WHEN** a router is read with bucket `platform` and path `team/r`
- **THEN** the request path is `/v1/routers/platform/team%2Fr`

#### Scenario: File router name
- **WHEN** a file-sourced router named `a/b` is read
- **THEN** the request path is `/v1/admin/config/file/routers/a%2Fb`

### Requirement: Request timeout

The client SHALL give each request to DIAL Core up to 60 seconds, because registering an OAuth client for an external service takes about 35 seconds in the worst observed case. A request that exceeds it SHALL fail with a timeout error.

#### Scenario: Slow registration
- **WHEN** Core answers a PUT after 35 seconds
- **THEN** the call succeeds

#### Scenario: Unresponsive Core
- **WHEN** Core does not answer within 60 seconds
- **THEN** the call fails with a timeout error

### Requirement: Policy and assignment paths keep their folder separator

The client SHALL percent-encode `bucket` of a policy or policy assignment as one URL path segment. It SHALL split `path` on `/` and encode each segment, keeping the separator, like toolsets. Core allows at most one folder level, so a deeper path surfaces Core's 400 at apply.

#### Scenario: Project policy path
- **WHEN** a policy is read with bucket `platform` and path `proj1/pol1`
- **THEN** the request path is `/v1/policies/platform/proj1/pol1`

#### Scenario: Assignment path
- **WHEN** an assignment is read with bucket `platform` and path `proj1/a1`
- **THEN** the request path is `/v1/policy_assignments/platform/proj1/a1`

#### Scenario: Reserved characters in a segment
- **WHEN** a segment contains a space or `?`
- **THEN** it is percent-encoded and does not change the request path structure

### Requirement: Package requests follow the shared client conventions

`GetPackage`, `SavePackage` and `DeletePackage` SHALL call `/v1/packages/{bucket}/{path}` with each of `bucket` and `path` escaped as one segment, send the `Api-Key` header, and use no ETag, `If-Match` or `If-None-Match` header.

#### Scenario: Path escaping
- **WHEN** a package path contains a reserved character
- **THEN** it is escaped as a single segment

### Requirement: Plugin requests follow the shared client conventions
`GetPlugin`, `SavePlugin` and `DeletePlugin` SHALL call `/v1/plugins/{bucket}/{path}` with each of `bucket` and `path` escaped as one segment, send the `Api-Key` header, and use no ETag, `If-Match` or `If-None-Match` header.

#### Scenario: Path escaping
- **WHEN** a plugin path contains a reserved character
- **THEN** it is escaped as a single segment
