## Why

The system gives no tenant admin its rights. It publishes `can_view` for a new member and `can_delete` for the owner of a personal tenant, and nothing else. Only platform admins can create a tenant, and the system gives nobody a permission on it. Platform admins cannot manage a tenant through the tenant routes, because these routes ask for a permission on the tenant, and platform admins have none.

## What Changes

- `CreateTenant` makes its caller the member and admin of the new tenant, with `can_delete` only: in the model of the Authorization Service, `can_delete` gives `can_view`. With `skip_membership` or a token for a client (its `client_id` is equal to its `sub`), the tenant has no member, as before. The Authorization Service rule of the route decides who can create a tenant.
- Each new tenant gives `can_delete` to `role:admin#assignee`, which platform admins hold. When the tenant is deleted, the system removes this permission.
- ADR 0002 is amended.

## Non-goals

- An operation that makes a member a tenant admin, or that takes the admin rights away. Thus a tenant has one tenant admin at most: the user who created it.
- A list of the admins of a tenant. The system stores no role, and the Authorization Service has no API that reads relations.
- Owners that are different from admins.
- A repair for permission events that are lost or applied in the wrong order.
- A backfill of the permissions of the tenants that exist. These tenants give platform admins no permission.

## Capabilities

### New Capabilities

- `user-created-tenants`: the caller of `CreateTenant` becomes the tenant admin.

### Modified Capabilities

- `authorization-federation`: the permissions of a new tenant.
- `personal-tenants`: the permission of platform admins on a personal tenant.
- `database-resilience`: `CreateTenant` reports its refusals and failures with a reason.

## Impact

`identity-platform-api` (`skip_membership`), `pkg/authentication`, `pkg/tenant`, `internal/permissions` and `cmd`. `pkg/authentication` gives the handlers the `client_id` of the token. A client does not need `skip_membership`. The Authorization Service needs a new rule for `POST /api/v0/tenants`. No migration.
