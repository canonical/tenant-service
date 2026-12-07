## RENAMED Requirements

- FROM: `### Requirement: Elevated Permissions Are Not Assigned by the Tenant Service`
- TO: `### Requirement: Admin Rights Are Permissions, Not Roles`

## MODIFIED Requirements

### Requirement: Admin Rights Are Permissions, Not Roles
The system SHALL store no role, and SHALL NOT take a permission level in an invitation or a provisioning. A tenant admin is a user with a direct `can_delete` on the tenant. Only `CreateTenant` and `CreatePersonalTenant` SHALL publish `can_delete` for a user. `RemoveTenantUser` and the deletion of the tenant SHALL delete it. The system SHALL NOT expose an operation that changes the permissions of a member. A lost event can leave a wrong permission.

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
The system SHALL publish one envelope when it creates a tenant. The envelope SHALL contain a `WRITE` of `can_delete` on the tenant for the subject `role:admin#assignee`, so that platform admins manage the tenant. For a personal tenant, the envelope SHALL also contain `can_delete` for its owner. For `CreateTenant` that makes its caller the admin, it SHALL also contain `can_delete` for the caller, and no `can_view`: in the model of the Authorization Service, `can_delete` gives `can_view`.

#### Scenario: Self-registration creates tenant and publishes owner permission
- **WHEN** a user completes self-registration triggering tenant creation
- **THEN** the system saves the tenant and membership to storage
- **AND** the system publishes one envelope with op `WRITE` and object `tenant:<tenant_id>`, for relation `can_delete` and subject `user:<identity_id>`, and for relation `can_delete` and subject `role:admin#assignee`

#### Scenario: A user creates a tenant
- **WHEN** a user creates a tenant with `CreateTenant`
- **THEN** the system publishes one envelope with `can_delete` for the user and for `role:admin#assignee`, and no `can_view`

#### Scenario: A tenant with no member
- **WHEN** a caller creates a tenant with `CreateTenant` and `skip_membership`, or with a token for a client
- **THEN** the system publishes `can_delete` for `role:admin#assignee` and for no user

## REMOVED Requirements

### Requirement: Permission Event Publishing on Self-Registration
**Reason**: Each new tenant now gives platform admins `can_delete`, and `CreateTenant` gives its caller `can_delete`.
**Migration**: See "Permission Event Publishing on Tenant Creation". The tenants that exist before this change give platform admins no permission.
