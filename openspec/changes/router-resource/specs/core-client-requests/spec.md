# Spec Delta

## ADDED Requirements

### Requirement: Router path parameters are encoded as single segments

The client SHALL percent-encode `bucket` and `path` of a router, and `name` of a file-sourced router, as one URL path segment each, like interceptors, so `/` and other reserved characters never change the request path. Core rejects `/` in a router path, so the error surfaces at apply.

#### Scenario: Slash in a router path
- **WHEN** a router is read with bucket `platform` and path `team/r`
- **THEN** the request path is `/v1/routers/platform/team%2Fr`

#### Scenario: File router name
- **WHEN** a file-sourced router named `a/b` is read
- **THEN** the request path is `/v1/admin/config/file/routers/a%2Fb`
