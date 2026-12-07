// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package tenant

import (
	"context"
	"errors"
	"testing"

	v1 "github.com/canonical/authorization-service/api/v1"
	"github.com/canonical/tenant-service/internal/permissions"
	"github.com/canonical/tenant-service/internal/types"
	"go.uber.org/mock/gomock"
)

func TestBackfillPermissions(t *testing.T) {
	const org, personal, owner, member = "org", "personal", "owner", "member"
	write := v1.PermissionOp_PERMISSION_OP_WRITE
	pageToken := func(token string) gomock.Matcher {
		return optionsMatcher{check: func(o types.ListOptions) bool { return o.PageToken == token }}
	}
	ownerID := owner

	t.Run("every tenant and member, page by page", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		st := NewMockStorageInterface(ctrl)
		sender := permissions.NewMockSender(ctrl)

		gomock.InOrder(
			st.EXPECT().ListTenants(gomock.Any(), pageToken("")).Return([]*types.Tenant{{ID: personal, PersonalIdentityID: &ownerID}}, "next", nil),
			st.EXPECT().ListMembersByTenantID(gomock.Any(), personal, pageToken("")).Return([]*types.Membership{{KratosIdentityID: owner}}, "", nil),
			sender.EXPECT().Send(gomock.Any(),
				permissions.PlatformAdminPermissionOp(write, personal),
				permissions.TenantPermissionOp(write, owner, permissions.RelationCanDelete, personal),
				permissions.TenantPermissionOp(write, owner, permissions.RelationCanView, personal),
			),
			st.EXPECT().ListTenants(gomock.Any(), pageToken("next")).Return([]*types.Tenant{{ID: org}}, "", nil),
			st.EXPECT().ListMembersByTenantID(gomock.Any(), org, pageToken("")).Return(nil, "more", nil),
			st.EXPECT().ListMembersByTenantID(gomock.Any(), org, pageToken("more")).Return([]*types.Membership{{KratosIdentityID: member}}, "", nil),
			sender.EXPECT().Send(gomock.Any(),
				permissions.PlatformAdminPermissionOp(write, org),
				permissions.TenantPermissionOp(write, member, permissions.RelationCanView, org),
			),
		)

		tenants, ops, err := BackfillPermissions(context.Background(), st, sender)
		if err != nil || tenants != 2 || ops != 5 {
			t.Fatalf("got %d tenants, %d operations, %v", tenants, ops, err)
		}
	})

	t.Run("a failed send stops the backfill", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		st := NewMockStorageInterface(ctrl)
		sender := permissions.NewMockSender(ctrl)

		st.EXPECT().ListTenants(gomock.Any(), gomock.Any()).Return([]*types.Tenant{{ID: org}, {ID: personal}}, "", nil)
		st.EXPECT().ListMembersByTenantID(gomock.Any(), org, gomock.Any()).Return(nil, "", nil)
		sender.EXPECT().Send(gomock.Any(), gomock.Any()).Return(errors.New("denied"))

		if tenants, _, err := BackfillPermissions(context.Background(), st, sender); err == nil || tenants != 0 {
			t.Fatalf("got %d tenants, %v", tenants, err)
		}
	})
}
