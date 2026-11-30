## MODIFIED Requirements

### Requirement: Creating a personal tenant
The system SHALL create the personal tenant of an account with `CreatePersonalTenant`. `CreatePersonalTenant` is an RPC of `TenantSignInService`. The system SHALL serve it over gRPC only, with no HTTP route. The login UI calls it with the `identity_id` of an account that signs in and has no tenant. The system SHALL do these steps in this order:

1. Refuse an `identity_id` that is not a UUID with `INVALID_ARGUMENT`.
2. Read the account from Kratos, and answer `NOT_FOUND` if Kratos does not know it.
3. Return the personal tenant of the account if it has one, and write nothing.
4. Refuse with `FAILED_PRECONDITION` and reason `HAS_TENANT` in 2 cases. In the first case, the address of the account has an unexpired invitation to an enabled tenant that still admits it. In the second case, the account is a member of an enabled tenant.
5. Otherwise create the tenant, enabled, named `<address>'s Org` and marked with the id of the account. Make the account its member. Then publish the permission event of the owner, which is a `WRITE` of `can_delete` on the tenant for the account, keyed by the tenant id. Log the admin action `create_personal_tenant` with the account as the actor.

An account has at most one personal tenant, also when 2 calls run at the same time. One call creates the tenant. The other call returns the same tenant and publishes nothing. `CreateTenant` creates no personal tenant. It requires a name, takes no account and publishes no permission event.

#### Scenario: An account with no tenant
- **WHEN** the call names an account with no tenant and no pending invitation
- **THEN** the system creates an enabled tenant named `<address>'s Org`
- **AND** the account is the only member of the tenant
- **AND** the system publishes `can_delete` for the account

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
