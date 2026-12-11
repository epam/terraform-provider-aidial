# Spec Delta

## ADDED Requirements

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
