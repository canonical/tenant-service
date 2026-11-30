## Why

A request can spell an id in upper case. The database accepts it, and the permission events carried the spelling of the request. The consumers compare ids as text. Also, the audit records of `join_tenant` and `create_personal_tenant` had no actor, because their RPCs take no token.

## What Changes

- The ids of a permission event are in lower case.
- The actor of these 2 audit records is the account.

## Non-goals

- A change to the ids that the responses and the other logs contain.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authorization-federation`: the ids of a permission event.
- `tenant-invitations`, `personal-tenants`: the actor of the audit record.

## Impact

`internal/permissions` and `pkg/tenant`. No API change and no migration.
