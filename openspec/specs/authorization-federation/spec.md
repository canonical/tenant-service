# authorization-federation Specification

## Purpose

Defines the contract for federating `tenant-service` with the Canonical Identity Platform Authorization Service, delegating access checks to upstream gateway infrastructure and publishing permission lifecycle events via configurable `noop`, `platform` (Kafka), and `standalone` (Authorization Service gRPC ingestion with OAuth2 client-credentials authentication) modes.

### Tokens of two issuers

Behind the gateway, the Authorization Service exchanges the credential of the caller at STS and forwards the STS token to the HTTP API. Other services call the gRPC API directly with a client-credentials token of the OAuth2 server. `AUTHENTICATION_HTTP_JWKS_URL` gives the HTTP API its own key set. When it is the key set of STS, each API has one issuer: the HTTP API accepts the tokens of STS, and the gRPC API accepts the tokens of `AUTHENTICATION_ISSUER`.

- The system does not check the issuer of a token of the HTTP key set: the platform publishes only the STS key set, and only STS signs with these keys.
- The allowed subjects and the required scope do not apply to a token of the HTTP key set. The gateway authorized the request, and the STS token of a user has no scope.
- The gRPC API does not accept STS tokens. The gateway routes HTTP only, and the RPCs with no HTTP route keep the checks of `AUTHENTICATION_ISSUER`.
- The system does not authorize: the Authorization Service does, at the gateway. Only the gateway must send API requests to the HTTP port. The same port also gets the webhooks of Kratos and Hydra.
- Every authenticated HTTP route needs an STS token, `GET /api/v0/me/tenants` included. The gateway sends each of these routes through the Authorization Service, which has a rule for each.
- Alternatives not taken: the HTTP API accepts the tokens of the two issuers (each API with one issuer is simpler); the callers of the gRPC API exchange their token at STS (this adds a dependency on STS to each caller).

## Requirements

### Requirement: Ingress Authorization Delegation
The system SHALL execute incoming tenant and member operations without executing in-process OpenFGA authorization checks, relying on upstream API Gateway and Authorization Service enforcement.

#### Scenario: Authorized request execution
- **WHEN** a valid authenticated request reaches the service handler
- **THEN** the system executes the requested operation directly against storage without performing in-process authorization queries

### Requirement: Permission Event Publishing on Member Provisioning and Invites
The system SHALL asynchronously publish a `PermissionUpdateEnvelope` event containing a `WRITE` operation with relation `can_view` on the tenant resource via the configured permission publisher whenever it creates a membership (via provisioning, direct invitation, or accepting a pending invitation). Invitations that create no membership SHALL publish nothing.

#### Scenario: Provisioning user into tenant publishes view permission
- **WHEN** a caller provisions a user into a tenant
- **THEN** the system creates the membership record in storage and asynchronously publishes an envelope with op `WRITE`, subject `user:<user_id>`, relation `can_view`, and object `tenant:<tenant_id>` via the configured permission publisher

#### Scenario: Inviting a new address publishes view permission
- **WHEN** a caller invites an address with no account to a tenant that does not require company sign-in
- **THEN** the system creates the account and the membership and returns an invitation link
- **AND** the system publishes an envelope with op `WRITE` and relation `can_view` for that account

#### Scenario: A pending invitation publishes when it is accepted
- **WHEN** a caller invites an address whose account is not a member of the tenant, or a new address to a tenant that requires company sign-in
- **THEN** the system stores a pending invitation, returns no invitation link and publishes nothing
- **AND** when the user signs in to the tenant and `JoinTenant` creates the membership, the system publishes an envelope
- **AND** that envelope has op `WRITE` and relation `can_view` for that user

#### Scenario: Inviting an existing member is idempotent
- **WHEN** a caller invites a user who is already a member of the tenant
- **THEN** the system keeps the existing membership, publishes nothing and returns no invitation link

### Requirement: Admin Rights Are Permissions, Not Roles
The system SHALL store no role, and SHALL NOT take a permission level in an invitation or a provisioning. A tenant admin is a user with a direct `can_delete` on the tenant. Only `CreateTenant`, `CreatePersonalTenant` and the backfill SHALL publish `can_delete` for a user. `RemoveTenantUser` and the deletion of the tenant SHALL delete it. The system SHALL NOT expose an operation that changes the permissions of a member. A lost event can leave a wrong permission.

#### Scenario: Invite and provision requests carry no role
- **WHEN** a caller invites or provisions a user into a tenant
- **THEN** the request contains only the tenant ID and email, and the only permission published is `can_view`

### Requirement: Permission Event Publishing on Tenant Deletion
The system SHALL publish `DELETE` operations when it deletes a tenant: `can_view`, `can_edit` and `can_delete` for every member, and `can_delete` for `role:admin#assignee`. The system SHALL include all members regardless of page size and SHALL split operations into envelopes of at most 100 operations.

#### Scenario: Tenant deletion emits delete permission ops for members
- **WHEN** a tenant is deleted
- **THEN** the system lists every membership (across all pages) before removing the tenant and memberships from storage
- **AND** the system publishes `DELETE` operations for `can_view`, `can_edit`, and `can_delete` for each member, and for `can_delete` of `role:admin#assignee`

#### Scenario: Large tenant deletion is split into multiple envelopes
- **WHEN** a tenant is deleted and the revocation requires more than 100 operations
- **THEN** the system publishes multiple envelopes, each containing at most 100 operations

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

### Requirement: Ids in Permission Events
The system SHALL write the ids of a permission event in lower case. This applies to the subject, the object and the key of the event. It applies whatever the case of the ids in the request. The database compares ids whatever their case, and the consumers of the event compare them as text.

#### Scenario: A request with an id in upper case
- **WHEN** a request that publishes a permission event names a tenant or an account with an id in upper case
- **THEN** the event names the tenant and the account with their ids in lower case
- **AND** the key of the event is the id of the tenant in lower case

### Requirement: Permission Publishing Mode Configuration
The system SHALL support configuring the permission event publishing mode via `PERMISSIONS_PUBLISHING_MODE` with values `noop` (default), `platform`, and `standalone`, and SHALL fail to start if an unrecognized mode or incomplete mode-specific configuration is provided.

#### Scenario: Default noop mode requires no external broker or listener
- **WHEN** the service starts with `PERMISSIONS_PUBLISHING_MODE` unset or set to `noop`
- **THEN** the system initializes a no-op permission publisher without requiring Kafka or Authorization Service gRPC configuration

#### Scenario: Platform mode publishes permission updates to Kafka
- **WHEN** the service starts with `PERMISSIONS_PUBLISHING_MODE=platform` and valid `KAFKA_BROKERS` and `KAFKA_PERMISSIONS_TOPIC`
- **THEN** the system initializes the Kafka permission publisher and dispatches `PermissionUpdateEnvelope` events keyed by tenant ID to the configured Kafka topic

#### Scenario: Standalone mode publishes permission updates over gRPC
- **WHEN** the service starts with `PERMISSIONS_PUBLISHING_MODE=standalone` and valid `AUTHORIZATION_SERVICE_GRPC_ADDRESS`, `SERVICE_TOKEN_URL`, `SERVICE_CLIENT_ID`, and `SERVICE_CLIENT_SECRET`
- **THEN** the system initializes the gRPC permission publisher without requiring Kafka configuration and dispatches `PermissionUpdateEnvelope` events to `PermissionIngestionService/IngestPermissionUpdate`

#### Scenario: Invalid mode or missing standalone configuration rejects startup
- **WHEN** the service starts with an unrecognized `PERMISSIONS_PUBLISHING_MODE` or with `PERMISSIONS_PUBLISHING_MODE=standalone` missing required gRPC address or OAuth2 client-credentials configuration
- **THEN** the system fails startup with a configuration error

### Requirement: Standalone gRPC Permission Publishing with OAuth2 Bearer Authentication
In `standalone` mode, the system SHALL asynchronously send `PermissionUpdateEnvelope` messages to the Authorization Service `PermissionIngestionService/IngestPermissionUpdate` gRPC endpoint, authenticating every request with an OAuth2 client-credentials bearer token in the `authorization` metadata header and automatically refreshing tokens before expiry.

#### Scenario: Outgoing gRPC permission update includes valid Bearer JWT
- **WHEN** a permission update envelope is dispatched in `standalone` mode
- **THEN** the system obtains a bearer access token via the OAuth2 client-credentials flow, attaches it to the outgoing gRPC `authorization` request metadata, and invokes `IngestPermissionUpdate`

#### Scenario: Valid OAuth2 access token is reused across gRPC calls and refreshed when expired
- **WHEN** multiple permission update envelopes are dispatched in `standalone` mode while the cached access token remains valid
- **THEN** the system reuses the cached token without querying the token endpoint again, and fetches a fresh token automatically once the cached token expires

#### Scenario: Pending gRPC permission updates are flushed on shutdown
- **WHEN** the permission publisher is closed during service shutdown in `standalone` mode
- **THEN** the system drains and sends any queued permission update envelopes up to a bounded drain deadline before cancelling remaining RPCs and closing the underlying gRPC connection

### Requirement: Permission Event Publishing on Tenant Creation
The system SHALL publish one envelope when it creates a tenant. The envelope SHALL contain a `WRITE` of `can_delete` on the tenant for the subject `role:admin#assignee`, so that platform admins manage the tenant. For a personal tenant, the envelope SHALL also contain `can_delete` for its owner. For `CreateTenant` that makes its caller the admin, it SHALL also contain `can_view` and `can_delete` for the caller.

#### Scenario: Self-registration creates tenant and publishes owner permission
- **WHEN** a user completes self-registration triggering tenant creation
- **THEN** the system saves the tenant and membership to storage
- **AND** the system publishes one envelope with op `WRITE` and object `tenant:<tenant_id>`, for relation `can_delete` and subject `user:<identity_id>`, and for relation `can_delete` and subject `role:admin#assignee`

#### Scenario: A user creates a tenant
- **WHEN** a user creates a tenant with `CreateTenant`
- **THEN** the system publishes one envelope with `can_view` and `can_delete` for the user, and `can_delete` for `role:admin#assignee`

#### Scenario: A tenant with no member
- **WHEN** a caller creates a tenant with `CreateTenant` and `skip_membership`, or with a token for a client
- **THEN** the system publishes `can_delete` for `role:admin#assignee` and for no user

### Requirement: Permission Backfill
The system SHALL provide the command `tenant-service permissions backfill`. The command SHALL read the database and send a `WRITE` of each permission that the data gives: `can_delete` for `role:admin#assignee` on each tenant, `can_view` for each member, and `can_delete` for the owner of each personal tenant. It SHALL wait for each envelope and fail at the first error. It SHALL refuse a mode other than `standalone`. It cannot restore the `can_delete` of the user who created a tenant.

#### Scenario: A backfill
- **WHEN** an operator runs the command in `standalone` mode
- **THEN** the system sends the permissions of every tenant, in envelopes of at most 100 operations, and prints the number of tenants and operations

#### Scenario: A failed envelope
- **WHEN** the Authorization Service refuses an envelope
- **THEN** the command stops and exits with a non-zero status

#### Scenario: Another mode
- **WHEN** the mode is `noop` or `platform`
- **THEN** the command fails and sends nothing

#### Scenario: A tenant that a user created
- **WHEN** the command sends the permissions of a tenant that a user created with `CreateTenant`
- **THEN** the command sends `can_view` for the user and no `can_delete` for the user, because the system does not record which member created the tenant

#### Scenario: A membership that ends during the backfill
- **WHEN** a membership ends after the command read it and before the command sent it
- **THEN** the removed user can keep `can_view`, because the command writes it after the deletion
