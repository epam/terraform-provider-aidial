## ADDED Requirements

### Requirement: Request timeout

The client SHALL give each request to DIAL Core up to 60 seconds, because registering an OAuth client for an external service takes about 35 seconds in the worst observed case. A request that exceeds it SHALL fail with a timeout error.

#### Scenario: Slow registration
- **WHEN** Core answers a PUT after 35 seconds
- **THEN** the call succeeds

#### Scenario: Unresponsive Core
- **WHEN** Core does not answer within 60 seconds
- **THEN** the call fails with a timeout error
