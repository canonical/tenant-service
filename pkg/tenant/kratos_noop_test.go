// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package tenant

import (
	"context"
	"testing"
	"time"

	v0 "github.com/canonical/identity-platform-api/v0/tenant"
	"github.com/canonical/tenant-service/internal/kratos"
	"github.com/canonical/tenant-service/internal/permissions"
	"github.com/canonical/tenant-service/internal/types"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Without Kratos, every call that needs an identity fails with Unimplemented,
// through the real service and handlers, and writes nothing: the storage mock
// fails the test on any call it does not expect.
func TestKratosDisabled(t *testing.T) {
	ctrl := gomock.NewController(t)
	st := NewMockStorageInterface(ctrl)
	tracer := NewMockTracingInterface(ctrl)
	tracer.EXPECT().Start(gomock.Any(), gomock.Any()).DoAndReturn(
		func(c context.Context, _ string, _ ...trace.SpanStartOption) (context.Context, trace.Span) {
			return c, trace.SpanFromContext(c)
		}).AnyTimes()
	logger := NewMockLoggerInterface(ctrl)
	setupLoggerMock(ctrl, logger)
	monitor := NewMockMonitorInterface(ctrl)

	svc := NewService(st, permissions.NewNoopPublisher(), kratos.NewDisabledClient(), time.Hour, tracer, monitor, logger)
	h := NewHandler(svc, testValidator, tracer, monitor, logger)
	sh := NewSignInHandler(svc, testValidator, tracer, monitor, logger)
	ctx := context.Background()
	const email = "bob@initech.example"

	calls := map[string]func() error{
		"InviteMember": func() error {
			_, err := h.InviteMember(ctx, &v0.InviteMemberRequest{TenantId: tTenant, Email: email})
			return err
		},
		"ProvisionUser": func() error {
			_, err := h.ProvisionUser(ctx, &v0.ProvisionUserRequest{TenantId: tTenant, Email: email})
			return err
		},
		"ListTenantUsers by email": func() error {
			_, err := h.ListTenantUsers(ctx, &v0.ListTenantUsersRequest{TenantId: tTenant, Email: ptr(email)})
			return err
		},
		"ListTenantUsers with emails": func() error {
			st.EXPECT().ListMembersByTenantID(gomock.Any(), tTenant, gomock.Any()).
				Return([]*types.Membership{{TenantID: tTenant, KratosIdentityID: tIdentity}}, "", nil)
			_, err := h.ListTenantUsers(ctx, &v0.ListTenantUsersRequest{TenantId: tTenant, IncludeEmails: true})
			return err
		},
		"LookupTenants by email": func() error {
			_, err := h.LookupTenants(ctx, &v0.LookupTenantsRequest{Email: email})
			return err
		},
		"ListSignInTenants": func() error {
			_, err := sh.ListSignInTenants(ctx, &v0.ListSignInTenantsRequest{Email: email})
			return err
		},
		"GetSignInContext": func() error {
			st.EXPECT().GetTenantByID(gomock.Any(), tTenant).Return(orgTenant(), nil)
			_, err := sh.GetSignInContext(ctx, &v0.GetSignInContextRequest{TenantId: tTenant, Email: email})
			return err
		},
		"JoinTenant": func() error {
			_, err := sh.JoinTenant(ctx, &v0.JoinTenantRequest{TenantId: tTenant, IdentityId: tIdentity})
			return err
		},
		"CreatePersonalTenant": func() error {
			_, err := sh.CreatePersonalTenant(ctx, &v0.CreatePersonalTenantRequest{IdentityId: tIdentity})
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if err := call(); status.Code(err) != codes.Unimplemented {
				t.Errorf("got %v, want Unimplemented", err)
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }
