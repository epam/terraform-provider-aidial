# Spec Delta

## ADDED Requirements

### Requirement: Package requests follow the shared client conventions

`GetPackage`, `SavePackage` and `DeletePackage` SHALL call `/v1/packages/{bucket}/{path}` with each of `bucket` and `path` escaped as one segment, send the `Api-Key` header, and use no ETag, `If-Match` or `If-None-Match` header.

#### Scenario: Path escaping
- **WHEN** a package path contains a reserved character
- **THEN** it is escaped as a single segment
