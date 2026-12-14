## MODIFIED Requirements

### Requirement: Creating a personal tenant
The system SHALL serve `CreatePersonalTenant` over gRPC only (`TenantSignInService`). It SHALL validate `identity_id` as a UUID, check Kratos (`NOT_FOUND` if missing), return any existing personal tenant without writing, refuse with `FAILED_PRECONDITION` (`HAS_TENANT`) if already in or invited to an enabled tenant, and otherwise create an enabled `<address>'s Org` tenant, add the member, publish `can_delete` for the account and for `role:admin#assignee`, and log `create_personal_tenant`.

#### Scenario: An account with no tenant
- **WHEN** the call names an account with no tenant and no pending invitation
- **THEN** the system creates an enabled tenant named `<address>'s Org`
- **AND** the account is the only member of the tenant
- **AND** the system publishes `can_delete` for the account and for `role:admin#assignee`

#### Scenario: A repeat
- **WHEN** the call is repeated for an account that has its personal tenant
- **THEN** the call returns that tenant and the system writes and publishes nothing

#### Scenario: An account that is a member of a tenant
- **WHEN** the account is a member of an enabled tenant and has no personal tenant
- **THEN** the call fails with `FAILED_PRECONDITION` and reason `HAS_TENANT`
- **AND** the system creates nothing

#### Scenario: An account with a pending invitation
- **WHEN** the address of the account has an unexpired invitation to an enabled tenant
- **THEN** the call fails with `HAS_TENANT`
- **AND** the invitation stays pending

#### Scenario: Only disabled tenants
- **WHEN** every tenant that the account is a member of is disabled
- **THEN** the system creates the personal tenant

#### Scenario: Two calls at once
- **WHEN** two calls for the same account run concurrently
- **THEN** one tenant exists afterwards and both calls return it
- **AND** the system published `can_delete` once

