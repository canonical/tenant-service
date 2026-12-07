## RENAMED Requirements

- FROM: `### Requirement: Elevated Permissions Are Not Assigned by the Tenant Service`
- TO: `### Requirement: Admin Rights Are Permissions, Not Roles`

## MODIFIED Requirements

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

## ADDED Requirements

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

## REMOVED Requirements

### Requirement: Permission Event Publishing on Self-Registration
**Reason**: Each new tenant now gives platform admins `can_delete`, and `CreateTenant` gives its caller `can_delete`.
**Migration**: See "Permission Event Publishing on Tenant Creation". Run `tenant-service permissions backfill` for the tenants that exist.
