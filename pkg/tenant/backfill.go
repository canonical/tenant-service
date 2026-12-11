// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package tenant

import (
	"context"
	"fmt"

	v1 "github.com/canonical/authorization-service/api/v1"
	"github.com/canonical/tenant-service/internal/permissions"
	"github.com/canonical/tenant-service/internal/types"
)

// BackfillPermissions sends again, tenant by tenant, the permissions that the database
// gives, and stops at the first error. It cannot restore the can_delete of the user who
// created a tenant: the creator is not stored.
func BackfillPermissions(ctx context.Context, st StorageInterface, sender permissions.Sender) (tenants, ops int, err error) {
	pageToken := ""
	for {
		page, next, err := st.ListTenants(ctx, types.WithPageToken(pageToken))
		if err != nil {
			return tenants, ops, fmt.Errorf("failed to list tenants: %w", err)
		}
		for _, t := range page {
			tenantOps, err := tenantPermissionOps(ctx, st, t)
			if err != nil {
				return tenants, ops, err
			}
			if err := sender.Send(ctx, tenantOps...); err != nil {
				return tenants, ops, fmt.Errorf("failed to send the permissions of tenant %s: %w", t.ID, err)
			}
			tenants++
			ops += len(tenantOps)
		}
		if next == "" {
			return tenants, ops, nil
		}
		pageToken = next
	}
}

func tenantPermissionOps(ctx context.Context, st StorageInterface, t *types.Tenant) ([]*v1.PermissionOperation, error) {
	write := v1.PermissionOp_PERMISSION_OP_WRITE
	ops := []*v1.PermissionOperation{permissions.PlatformAdminPermissionOp(write, t.ID)}
	if t.IsPersonal() {
		ops = append(ops, permissions.TenantPermissionOp(write, *t.PersonalIdentityID, permissions.RelationCanDelete, t.ID))
	}

	pageToken := ""
	for {
		members, next, err := st.ListMembersByTenantID(ctx, t.ID, types.WithPageToken(pageToken))
		if err != nil {
			return nil, fmt.Errorf("failed to list the members of tenant %s: %w", t.ID, err)
		}
		for _, m := range members {
			ops = append(ops, permissions.TenantPermissionOp(write, m.KratosIdentityID, permissions.RelationCanView, t.ID))
		}
		if next == "" {
			return ops, nil
		}
		pageToken = next
	}
}
