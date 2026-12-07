# user-created-tenants Specification

## Purpose

A user creates a tenant for a team and becomes its admin. Before this change, only a platform admin created a tenant, with `CreateTenant`, and the system gave nobody a permission on it.

Key decisions:

- One RPC creates every tenant: `CreateTenant`. We turned down a second RPC for users, because the caller is in the token and the rule of the route decides who can create a tenant: `can_access` on `service:portal`.
- The caller becomes a member and the tenant admin. The system publishes only `can_delete` for the caller: in the model of the Authorization Service, `can_delete` gives `can_edit` and `can_view`. An admin and an owner are the same.
- The caller is the only tenant admin. No operation makes another member an admin or takes the admin rights away. After a removal of the caller, only platform admins manage the tenant. We can add these operations later without a migration.
- A token for a client makes no member: its `client_id` is equal to its `sub`, as in a client-credentials token. The tenant then has no member and no tenant admin, and only platform admins manage it. A user gets the same result with `skip_membership`. The gateway does not read the request body, so any user can set `skip_membership`.
- The system finds a client from the token. We turned down a look-up of the caller in Kratos, because it adds a call to each `CreateTenant`. The subject of a client can be a UUID too, so the UUID check alone does not find a client. The system does not check that the user has an account in Kratos.
- A platform admin who creates a tenant without `skip_membership` becomes its member and admin.
- An account that creates a tenant before its first sign-in gets no personal tenant. `CreatePersonalTenant` refuses an account that is a member of an enabled tenant.

**Non-goals:**

- An operation that makes a member a tenant admin, or that takes the admin rights away.
- A list of the admins of a tenant.
- A limit on the number of tenants that a user creates.

## Requirements

### Requirement: CreateTenant makes its caller the tenant admin
Unless the request sets `skip_membership` or the token is for a client (its `client_id` is equal to its `sub`), `CreateTenant` SHALL make the token's user the member and admin of the new tenant. It SHALL refuse a token with no user (`UNAUTHENTICATED`) and a user id that is not a UUID (`INVALID_ARGUMENT`). Otherwise it SHALL create the enabled tenant and the membership in one transaction. Then it SHALL publish `can_delete` for the user and for `role:admin#assignee`.

#### Scenario: A user creates a tenant
- **WHEN** a signed-in user calls `CreateTenant` with a name
- **THEN** the tenant exists, is enabled and has the user as its only member
- **AND** the system publishes `can_delete` for the user and for `role:admin#assignee`, and no `can_view`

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
