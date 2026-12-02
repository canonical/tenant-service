## MODIFIED Requirements

### Requirement: JoinTenant is the one way an invitation is accepted
The system SHALL make an account a member of a tenant with `JoinTenant`. `JoinTenant` is an RPC of `TenantSignInService`. The login UI calls it with the id of the tenant and the id of the account when it accepts a sign-in to the tenant. The system serves it over gRPC only, with no HTTP route, so that only the internal network reaches it. This is because the RPC creates a membership on the caller's word that the user signed in.

The system SHALL do these steps in this order:

1. Refuse a `tenant_id` or an `identity_id` that is not a UUID with `INVALID_ARGUMENT`.
2. Read the account from Kratos, and answer `NOT_FOUND` if Kratos does not know it. The system checks the admission for the address of the account. `JoinTenant` takes no address and creates no account.
3. Answer `NOT_FOUND` for an unknown tenant.
4. Succeed without a write when the account is a member already.
5. Answer `FAILED_PRECONDITION` with reason `NOT_ADMITTED` when neither a pending invitation nor auto-join admits the address.
6. Otherwise create the membership and delete the invitation of the address to the tenant. Then publish `can_view` for the account, and log the admin action `join_tenant` with the account as the actor and the resource `<tenant id>:<address>`.

The membership and the deletion of the invitation are one transaction. The call takes no lock on the tenant, so it decides on the policy as it read it. No other RPC and no webhook turns an invitation into a membership. `ProvisionUser` makes an address a member directly and deletes its invitation.

#### Scenario: A pending invitation is accepted
- **WHEN** the login UI calls `JoinTenant` for an account whose address has a pending invitation to the tenant
- **THEN** the account is a member
- **AND** the invitation is gone
- **AND** the system publishes `can_view`

#### Scenario: A member already
- **WHEN** the account is a member of the tenant, or a concurrent `JoinTenant` made it a member first
- **THEN** the call succeeds and the system publishes nothing

#### Scenario: Not admitted
- **WHEN** the account is not a member, the address has no pending invitation, and auto-join does not admit the address
- **THEN** the call fails with `FAILED_PRECONDITION` and reason `NOT_ADMITTED`

#### Scenario: Unknown account
- **WHEN** Kratos has no identity with the `identity_id`
- **THEN** the call fails with `NOT_FOUND` and the system writes nothing

#### Scenario: A user registers while invited
- **WHEN** a user whose address has a pending invitation registers an account without a sign-in to the tenant
- **THEN** the account is not a member and has no personal tenant
- **AND** the account becomes a member when `JoinTenant` is called for it while the invitation is pending
