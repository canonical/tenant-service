# tenant-invitations Specification

## Purpose

Before this change, an invitation made the invitee a member at once and returned a Kratos recovery link, whoever the invitee was. That does not fit a tenant that requires company sign-in. The members of such a tenant come in through the identity provider of the company, and a new user needs no password to do so. It was also unsafe for an existing account. A recovery link takes over the account, and the service returned the link to the admin who sent the invitation.

An invitation is now a **pending invitation**. The one exception is an invitation for a new address at a tenant that does not require company sign-in. A pending invitation is a row that says "this address can join this tenant until this time". The row becomes a membership when the user signs in to the tenant.

Key decisions:

- One way accepts an invitation: `JoinTenant`. The login UI calls it when it accepts a sign-in to the tenant. We turned down these other ways:
  - The membership at once for an existing account. The account is then a member who never signed in to the tenant.
  - A recovery link for an existing account. The reason is above.
  - Acceptance at registration. This is a second way in, and it has conditions of its own.
- `JoinTenant` also serves auto-join. Both ask the same question, "does this tenant admit this address", and make the same write.
- An invitation is for an address, not for an account. The address can have no account until its first company sign-in creates one.
- The service ignores expired invitations wherever it reads them, and it does not delete them. We did not build a clean-up job, because there is at most one row for each tenant and address.

**Non-goals:**

- Deleting expired invitations.
- Listing or revoking pending invitations.
- Sending the invitation email.
- A check that the user who joins has proved the address. The caller accepted the sign-in.
- A record that a user was removed, so that auto-join does not admit the user again.

## Requirements
### Requirement: The outcome of InviteMember depends on the invitee and the tenant
The system SHALL handle `InviteMember` (`POST /api/v0/tenants/{tenant_id}/invites`) by validating inputs, checking Kratos, verifying the tenant (`NOT_FOUND`/`PERSONAL_TENANT`), and checking domains when `required` (`DOMAIN_NOT_ALLOWED`). It SHALL no-op (`invited`) for members, store a pending invitation (`invite_member_pending`) for non-member accounts or new addresses on `required` tenants, and otherwise provision account, link, membership, `can_view`, and `invite_member` log.

#### Scenario: An existing account
- **WHEN** a tenant admin invites an address whose account is not a member, at a tenant with any enforcement
- **THEN** the system stores a pending invitation
- **AND** the response is `pending` with no link or code
- **AND** no membership exists and the system publishes nothing

#### Scenario: A new address at a tenant that requires company sign-in
- **WHEN** the address has no account and the effective enforcement of the tenant is `required`
- **THEN** the system stores a pending invitation and creates no account in Kratos

#### Scenario: A new address at any other tenant
- **WHEN** the address has no account and the effective enforcement of the tenant is `off` or `optional`
- **THEN** the system creates the account
- **AND** the response is `invited` with a recovery link and code
- **AND** the account is a member and the system publishes `can_view`

#### Scenario: A member is invited again
- **WHEN** the address belongs to a member of the tenant
- **THEN** the response is `invited` with no link or code
- **AND** the system writes nothing, publishes nothing and logs no admin action

#### Scenario: An address outside the domains of a required tenant
- **WHEN** the tenant's effective enforcement is `required`, the tenant lists domains, and the address's domain is not one of them
- **THEN** the call fails with `INVALID_ARGUMENT` and reason `DOMAIN_NOT_ALLOWED`
- **AND** this is true if the address has an account and if it has no account

### Requirement: Pending invitations expire and can be renewed
The system SHALL store at most one lower-case invitation per tenant and address, valid for `INVITATION_LIFETIME` (default `24h`, must be positive at startup) by database clock and renewed on re-invite. Readers ignore expired invitations without deleting them; invitations are deleted when the address joins or the tenant is deleted.

#### Scenario: An invitation expires
- **WHEN** `INVITATION_LIFETIME` has passed since an address was invited
- **THEN** `ListSignInTenants` no longer lists the tenant for the address
- **AND** `GetSignInContext` answers `invitation_admits` false
- **AND** `JoinTenant` answers `NOT_ADMITTED`
- **AND** the system still stores the row

#### Scenario: Invited again
- **WHEN** a tenant admin invites an address that has a pending or an expired invitation
- **THEN** there is still one invitation
- **AND** it expires `INVITATION_LIFETIME` from now

### Requirement: What admits an address to a tenant
The system SHALL consider a non-member address admitted to a tenant when the tenant is enabled, not personal, and either (a) has a pending invitation whose domain is allowed under `required` enforcement, or (b) has `required` enforcement with auto-join on and lists the address's domain. `GetSignInContext` reports both flags; `JoinTenant` enforces them without verifying sign-in proof.

#### Scenario: Auto-join
- **WHEN** a tenant is `required` with an active binding, has auto-join on and lists `hooli.example`
- **THEN** the tenant admits `hank@hooli.example`
- **AND** the tenant does not admit `hank@elsewhere.example`

#### Scenario: A disabled tenant
- **WHEN** the tenant is disabled
- **THEN** it admits nobody, also if an address has a pending invitation

#### Scenario: The tenant got its domains after the invitation
- **WHEN** `iris@elsewhere.example` has a pending invitation to a `required` tenant, and the domains of the tenant are then set to `initech.example`
- **THEN** the invitation no longer admits her
- **AND** `GetSignInContext` reports `invitation_admits` false
- **AND** `JoinTenant` answers `NOT_ADMITTED`
- **AND** `ListSignInTenants` does not list the tenant for her address
- **AND** when `elsewhere.example` is added to the domains, the same invitation admits her again

### Requirement: JoinTenant is the one way an invitation is accepted
The system SHALL serve `JoinTenant` over gRPC only (on `TenantSignInService`). It SHALL validate `tenant_id` and `identity_id` as UUIDs (`INVALID_ARGUMENT`), look up the account in Kratos and tenant in storage (`NOT_FOUND` if missing), succeed as a no-op if already a member, refuse with `FAILED_PRECONDITION` (`NOT_ADMITTED`) if neither invited nor auto-joined, and otherwise add the member and delete the invitation in one transaction, publish `can_view`, and log `join_tenant`.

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

