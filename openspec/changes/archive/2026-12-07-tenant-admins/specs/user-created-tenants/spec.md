## ADDED Requirements

### Requirement: CreateTenant makes its caller the tenant admin
Unless the request sets `skip_membership` or the token is for a client (its `client_id` is equal to its `sub`), `CreateTenant` SHALL make the token's user the member and admin of the new tenant. It SHALL refuse a token with no user (`UNAUTHENTICATED`) and a user id that is not a UUID (`INVALID_ARGUMENT`). Otherwise it SHALL create the enabled tenant and the membership in one transaction. Then it SHALL publish `can_view` and `can_delete` for the user and `can_delete` for `role:admin#assignee`.

#### Scenario: A user creates a tenant
- **WHEN** a signed-in user calls `CreateTenant` with a name
- **THEN** the tenant exists, is enabled and has the user as its only member
- **AND** the system publishes `can_view` and `can_delete` for the user, and `can_delete` for `role:admin#assignee`

#### Scenario: A user who has tenants
- **WHEN** the user is a member of other tenants
- **THEN** the system creates the tenant

#### Scenario: A tenant with no member
- **WHEN** the request sets `skip_membership`
- **THEN** the system creates the tenant with no member
- **AND** the system publishes `can_delete` for `role:admin#assignee` only

#### Scenario: A client creates a tenant
- **WHEN** the `client_id` of the token is equal to its `sub`, for example a client-credentials token
- **THEN** the system creates the tenant with no member
- **AND** the system publishes `can_delete` for `role:admin#assignee` only

#### Scenario: A token that a client got for a user
- **WHEN** the token has a `client_id` that is not equal to its `sub`
- **THEN** the user of the token becomes the member and admin of the tenant

#### Scenario: A subject that is not a UUID
- **WHEN** the token is for a user, the request does not set `skip_membership` and the subject is not a UUID
- **THEN** the call fails with `INVALID_ARGUMENT` and the system creates nothing
