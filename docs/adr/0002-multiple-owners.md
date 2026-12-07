# 2. Support Multiple Owners per Tenant

Date: 2026-02-18

## Status

Accepted. Amended on 2026-12-07: the system stores no owners. A tenant admin is a user with a
direct `can_delete` on the tenant in the Authorization Service, and an admin and an owner are the same.
The caller of `CreateTenant` is its admin, unless the request sets `skip_membership` or the caller
is a client. No operation makes a second user an admin yet, so a tenant has one admin at most.
Platform admins have `can_delete` on every tenant created since this amendment.

## Context

Tenants often need shared administrative responsibilities. Creating a single owner account encourages credential sharing, which is a security risk.

## Decision

We will support multiple owners per tenant. The creation and update operations will allow specifying a list of owner IDs. Updates to the owner list will be treated as a synchronization operation (replacing the existing set).

## Consequences

### Positive
- Removes the need for account sharing.
- Better auditability of administrative actions.

### Negative
- Increases complexity in the update logic (need to handle diffs or full replace).
- Requires careful authorization checks to prevent the last owner from being removed (if that's a requirement).
