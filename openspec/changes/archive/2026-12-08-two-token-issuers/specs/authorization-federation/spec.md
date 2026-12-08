## RENAMED Requirements

- FROM: `### Requirement: Gateway Bypass and Direct JWT Authentication for Self-Inspection`
- TO: `### Requirement: Self-Inspection Through the Gateway`

## MODIFIED Requirements

### Requirement: STS Bearer Token Verification
The system SHALL verify incoming bearer JWT tokens issued by STS using keys from the configured JWKS endpoint, supporting both RS256 and ES256 signing algorithms. When authentication is enabled and `AUTHENTICATION_HTTP_JWKS_URL` is set, the HTTP API SHALL accept only the tokens that the keys at this URL signed, and SHALL NOT check the issuer, the allowed subjects or the required scope of these tokens. The gRPC API SHALL accept only the tokens of `AUTHENTICATION_ISSUER`.

#### Scenario: Valid STS token with ES256 signature is accepted
- **WHEN** an authenticated request arrives with a valid STS token signed with ES256
- **THEN** the system verifies the token signature against the JWKS endpoint and attaches the `sub` claim to the request context

#### Scenario: Token verification without static allowed subjects or scopes
- **WHEN** an authenticated request arrives with a validly signed token but no `AUTHENTICATION_ALLOWED_SUBJECTS` or `AUTHENTICATION_REQUIRED_SCOPE` is configured
- **THEN** the system accepts the token and extracts the `sub` identity without rejecting the request

#### Scenario: Token with mismatched issuer is rejected
- **WHEN** `AUTHENTICATION_HTTP_JWKS_URL` is not set and an authenticated request arrives with a token whose `iss` claim does not match the configured issuer
- **THEN** the system rejects the token verification with an error

#### Scenario: Token of the HTTP key set on the HTTP API
- **WHEN** `AUTHENTICATION_HTTP_JWKS_URL` is set, `AUTHENTICATION_REQUIRED_SCOPE` is configured, and an HTTP request arrives with a valid token that the keys at this URL signed and that has no scope
- **THEN** the system verifies the token with these keys and attaches the `sub` and `client_id` claims to the request context

#### Scenario: Token of another key set on the HTTP API
- **WHEN** `AUTHENTICATION_HTTP_JWKS_URL` is set and an HTTP request arrives with a token that the keys at this URL did not sign
- **THEN** the system rejects the token

#### Scenario: Key set URL that is not valid
- **WHEN** authentication is enabled and `AUTHENTICATION_HTTP_JWKS_URL` is set to a value that is not an `http` or `https` URL with a host and without credentials
- **THEN** the system does not start

#### Scenario: Token on the gRPC API
- **WHEN** `AUTHENTICATION_HTTP_JWKS_URL` is set and a gRPC request arrives
- **THEN** the system accepts only a token of `AUTHENTICATION_ISSUER`, with the allowed subjects and the required scope

### Requirement: Self-Inspection Through the Gateway
The system SHALL configure Istio Gateway rules to send `GET /api/v0/me/tenants` through external authorization, as the other authenticated routes of the service. The system SHALL take the caller from the `sub` claim of the bearer token that it verified.

#### Scenario: Self-inspection endpoint validates caller JWT directly
- **WHEN** a request for `GET /api/v0/me/tenants` passes external authorization at the Istio Gateway
- **THEN** the system validates the forwarded bearer token, extracts the user ID from the `sub` claim, and returns tenants associated with that user ID
