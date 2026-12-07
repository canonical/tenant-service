## 1. Permissions

- [x] 1.1 Add the operation for the permission of platform admins in `internal/permissions/factory.go`.
- [x] 1.2 Publish it when a tenant is created, and delete it when a tenant is deleted, in `pkg/tenant/service.go`.

## 2. API

- [x] 2.1 Make the caller of `CreateTenant` the member and admin of the tenant, unless `skip_membership` is set, in `pkg/tenant/handlers.go` and `pkg/tenant/service.go`.
- [x] 2.2 Add `--skip-membership` to `tenant create` in `cmd`.
- [x] 2.3 Put the `client_id` of the token in the request context, in `pkg/authentication`.

## 3. Backfill

- [x] 3.1 Add `tenant-service permissions backfill` in `cmd`.

## 4. Tests and documents

- [x] 4.1 Test the changes in `pkg/tenant` and `internal/permissions`, and set `skip_membership` in the e2e tests.
- [x] 4.2 Amend ADR 0002, and update `README.md` and `docs/SEQUENCE_DIAGRAMS.md`.
