## ADDED Requirements

### Requirement: Plugin requests follow the shared client conventions
`GetPlugin`, `SavePlugin` and `DeletePlugin` SHALL call `/v1/plugins/{bucket}/{path}` with each of `bucket` and `path` escaped as one segment, send the `Api-Key` header, and use no ETag, `If-Match` or `If-None-Match` header.

#### Scenario: Path escaping
- **WHEN** a plugin path contains a reserved character
- **THEN** it is escaped as a single segment
