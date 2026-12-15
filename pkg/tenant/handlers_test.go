// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package tenant

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"buf.build/go/protovalidate"
	v0 "github.com/canonical/identity-platform-api/v0/tenant"
	"github.com/canonical/tenant-service/internal/types"
	"github.com/canonical/tenant-service/pkg/authentication"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

var testValidator = func() protovalidate.Validator {
	v, err := protovalidate.New()
	if err != nil {
		panic(err)
	}
	return v
}()

// optionsMatcher is a gomock.Matcher that materialises a variadic []types.ListOption
// slice and asserts the resulting ListOptions satisfy a predicate.
type optionsMatcher struct {
	check func(types.ListOptions) bool
}

func (m optionsMatcher) Matches(x interface{}) bool {
	opts, ok := x.([]types.ListOption)
	if !ok {
		return false
	}
	return m.check(types.ApplyOptions(opts...))
}

func (m optionsMatcher) String() string {
	return "matches list options"
}

//go:generate mockgen -build_flags=--mod=mod -package tenant -destination ./mock_tenant.go -source=./interfaces.go
//go:generate mockgen -build_flags=--mod=mod -package tenant -destination ./mock_logger.go -source=../../internal/logging/interfaces.go
//go:generate mockgen -build_flags=--mod=mod -package tenant -destination ./mock_monitor.go -source=../../internal/monitoring/interfaces.go
//go:generate mockgen -build_flags=--mod=mod -package tenant -destination ./mock_tracing.go -source=../../internal/tracing/interfaces.go

func TestHandler_InviteMember(t *testing.T) {
	tests := []struct {
		name       string
		request    *v0.InviteMemberRequest
		setupMocks func(*MockServiceInterface)
		wantErr    bool
		wantCode   codes.Code
	}{
		{
			name: "success",
			request: &v0.InviteMemberRequest{
				TenantId: "11111111-1111-1111-1111-111111111111",
				Email:    "user@example.com",
			},
			setupMocks: func(mockSvc *MockServiceInterface) {
				mockSvc.EXPECT().InviteMember(gomock.Any(), "11111111-1111-1111-1111-111111111111", "user@example.com").
					Return(&types.Invitation{Link: "https://link", Code: "code123"}, nil)
			},
			wantErr: false,
		},
		{
			name: "service error",
			request: &v0.InviteMemberRequest{
				TenantId: "11111111-1111-1111-1111-111111111111",
				Email:    "user@example.com",
			},
			setupMocks: func(mockSvc *MockServiceInterface) {
				mockSvc.EXPECT().InviteMember(gomock.Any(), "11111111-1111-1111-1111-111111111111", "user@example.com").
					Return(nil, errors.New("service error"))
			},
			wantErr:  true,
			wantCode: codes.Internal,
		},
		{
			name: "invalid tenant_id",
			request: &v0.InviteMemberRequest{
				TenantId: "not-a-uuid",
				Email:    "user@example.com",
			},
			setupMocks: func(mockSvc *MockServiceInterface) {},
			wantErr:    true,
			wantCode:   codes.InvalidArgument,
		},
		{
			name: "invalid email",
			request: &v0.InviteMemberRequest{
				TenantId: "11111111-1111-1111-1111-111111111111",
				Email:    "not-an-email",
			},
			setupMocks: func(mockSvc *MockServiceInterface) {},
			wantErr:    true,
			wantCode:   codes.InvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)
			mockMonitor := NewMockMonitorInterface(ctrl)

			h := NewHandler(mockSvc, testValidator, mockTracer, mockMonitor, mockLogger)

			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.InviteMember").
				Return(context.Background(), trace.SpanFromContext(context.Background()))
			tt.setupMocks(mockSvc)

			resp, err := h.InviteMember(context.Background(), tt.request)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
				st, ok := status.FromError(err)
				if ok && st.Code() != tt.wantCode {
					t.Errorf("expected code %v, got %v", tt.wantCode, st.Code())
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if resp == nil {
					t.Error("expected response but got nil")
				}
			}
		})
	}
}

func TestHandler_ListMyTenants(t *testing.T) {
	now := time.Now()
	tenants := []*types.Tenant{
		{ID: "tenant-1", Name: "Tenant 1", CreatedAt: now, Enabled: true},
		{ID: "tenant-2", Name: "Tenant 2", CreatedAt: now, Enabled: false},
	}

	tests := []struct {
		name       string
		ctx        context.Context
		setupMocks func(*MockServiceInterface, *MockLoggerInterface)
		wantErr    bool
		wantCode   codes.Code
	}{
		{
			name: "success",
			ctx:  authentication.WithUserID(context.Background(), "user-123"),
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ListTenantsByUserID(gomock.Any(), "user-123").Return(tenants, nil)
			},
			wantErr: false,
		},
		{
			name:       "unauthenticated",
			ctx:        context.Background(),
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {},
			wantErr:    true,
			wantCode:   codes.Unauthenticated,
		},
		{
			name: "service error",
			ctx:  authentication.WithUserID(context.Background(), "user-123"),
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ListTenantsByUserID(gomock.Any(), "user-123").Return(nil, errors.New("service error"))
			},
			wantErr:  true,
			wantCode: codes.Internal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)
			mockMonitor := NewMockMonitorInterface(ctrl)

			h := NewHandler(mockSvc, testValidator, mockTracer, mockMonitor, mockLogger)

			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.ListMyTenants").
				Return(tt.ctx, trace.SpanFromContext(tt.ctx))
			tt.setupMocks(mockSvc, mockLogger)

			resp, err := h.ListMyTenants(tt.ctx, &v0.ListMyTenantsRequest{})

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
				st, ok := status.FromError(err)
				if ok && st.Code() != tt.wantCode {
					t.Errorf("expected code %v, got %v", tt.wantCode, st.Code())
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if resp == nil || len(resp.Tenants) != len(tenants) {
					t.Errorf("expected %d tenants, got %v", len(tenants), resp)
				}
			}
		})
	}
}

func TestHandler_ListTenants(t *testing.T) {
	now := time.Now()
	tenants := []*types.Tenant{
		{ID: "tenant-1", Name: "Tenant 1", CreatedAt: now, Enabled: true},
	}

	tests := []struct {
		name              string
		setupMocks        func(*MockServiceInterface, *MockLoggerInterface)
		wantErr           bool
		wantNextPageToken string
	}{
		{
			name: "success",
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ListTenants(gomock.Any(), gomock.Any()).Return(tenants, "", nil)
			},
			wantErr: false,
		},
		{
			name: "success with next page token",
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ListTenants(gomock.Any(), gomock.Any()).Return(tenants, "next-token-xyz", nil)
			},
			wantErr:           false,
			wantNextPageToken: "next-token-xyz",
		},
		{
			name: "service error",
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ListTenants(gomock.Any(), gomock.Any()).Return(nil, "", errors.New("service error"))
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)
			mockMonitor := NewMockMonitorInterface(ctrl)

			h := NewHandler(mockSvc, testValidator, mockTracer, mockMonitor, mockLogger)

			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.ListTenants").
				Return(context.Background(), trace.SpanFromContext(context.Background()))
			tt.setupMocks(mockSvc, mockLogger)

			resp, err := h.ListTenants(context.Background(), &v0.ListTenantsRequest{})

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if resp == nil {
					t.Error("expected response but got nil")
				}
				if resp != nil && resp.NextPageToken != tt.wantNextPageToken {
					t.Errorf("expected NextPageToken %q, got %q", tt.wantNextPageToken, resp.NextPageToken)
				}
			}
		})
	}
}

func TestHandler_CreateTenant(t *testing.T) {
	now := time.Now()
	tenant := &types.Tenant{ID: "tenant-123", Name: "Test Tenant", CreatedAt: now, Enabled: true}

	tests := []struct {
		name       string
		request    *v0.CreateTenantRequest
		setupMocks func(*MockServiceInterface, *MockLoggerInterface)
		wantErr    bool
		wantCode   codes.Code
	}{
		{
			name:    "success with no member",
			request: &v0.CreateTenantRequest{Name: "Test Tenant", SkipMembership: true},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().CreateTenant(gomock.Any(), "Test Tenant", "").Return(tenant, nil)
			},
			wantErr: false,
		},
		{
			name:    "service error",
			request: &v0.CreateTenantRequest{Name: "Test Tenant", SkipMembership: true},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().CreateTenant(gomock.Any(), "Test Tenant", "").Return(nil, errors.New("service error"))
			},
			wantErr:  true,
			wantCode: codes.Internal,
		},
		{
			name:       "empty name",
			request:    &v0.CreateTenantRequest{Name: ""},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {},
			wantErr:    true,
			wantCode:   codes.InvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)
			mockMonitor := NewMockMonitorInterface(ctrl)

			h := NewHandler(mockSvc, testValidator, mockTracer, mockMonitor, mockLogger)

			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.CreateTenant").
				Return(context.Background(), trace.SpanFromContext(context.Background()))
			tt.setupMocks(mockSvc, mockLogger)

			resp, err := h.CreateTenant(context.Background(), tt.request)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
				st, ok := status.FromError(err)
				if ok && st.Code() != tt.wantCode {
					t.Errorf("expected code %v, got %v", tt.wantCode, st.Code())
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if resp == nil {
					t.Error("expected response but got nil")
				}
			}
		})
	}
}

func TestHandler_UpdateTenant(t *testing.T) {
	now := time.Now()
	tenant := &types.Tenant{ID: "tenant-123", Name: "Updated", CreatedAt: now, Enabled: true}

	tests := []struct {
		name       string
		request    *v0.UpdateTenantRequest
		setupMocks func(*MockServiceInterface, *MockLoggerInterface)
		wantErr    bool
		wantCode   codes.Code
	}{
		{
			name: "success",
			request: &v0.UpdateTenantRequest{
				TenantId:   "11111111-1111-1111-1111-111111111111",
				Tenant:     &v0.TenantInput{Name: "Updated", Enabled: new(true)},
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
			},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().UpdateTenant(gomock.Any(), gomock.Any(), []string{"name"}).Return(tenant, nil)
			},
			wantErr: false,
		},
		{
			name: "success enabled-only patch",
			request: &v0.UpdateTenantRequest{
				TenantId:   "11111111-1111-1111-1111-111111111111",
				Tenant:     &v0.TenantInput{Enabled: new(false)},
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"enabled"}},
			},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().UpdateTenant(gomock.Any(), gomock.Any(), []string{"enabled"}).Return(tenant, nil)
			},
			wantErr: false,
		},
		{
			name: "invalid mask path",
			request: &v0.UpdateTenantRequest{
				TenantId:   "11111111-1111-1111-1111-111111111111",
				Tenant:     &v0.TenantInput{Name: "Updated", Enabled: new(true)},
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"foo"}},
			},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {},
			wantErr:    true,
			wantCode:   codes.InvalidArgument,
		},
		{
			name: "enabled missing when enabled in mask",
			request: &v0.UpdateTenantRequest{
				TenantId:   "11111111-1111-1111-1111-111111111111",
				Tenant:     &v0.TenantInput{Name: "Updated"},
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"enabled"}},
			},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {},
			wantErr:    true,
			wantCode:   codes.InvalidArgument,
		},
		{
			name: "name missing when name in mask",
			request: &v0.UpdateTenantRequest{
				TenantId:   "11111111-1111-1111-1111-111111111111",
				Tenant:     &v0.TenantInput{Enabled: new(true)},
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
			},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {},
			wantErr:    true,
			wantCode:   codes.InvalidArgument,
		},
		{
			name:       "missing tenant",
			request:    &v0.UpdateTenantRequest{},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {},
			wantErr:    true,
			wantCode:   codes.InvalidArgument,
		},
		{
			name: "service error",
			request: &v0.UpdateTenantRequest{
				TenantId:   "11111111-1111-1111-1111-111111111111",
				Tenant:     &v0.TenantInput{Name: "Updated", Enabled: new(true)},
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
			},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().UpdateTenant(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, errors.New("service error"))
			},
			wantErr:  true,
			wantCode: codes.Internal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)
			mockMonitor := NewMockMonitorInterface(ctrl)

			h := NewHandler(mockSvc, testValidator, mockTracer, mockMonitor, mockLogger)

			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.UpdateTenant").
				Return(context.Background(), trace.SpanFromContext(context.Background()))
			tt.setupMocks(mockSvc, mockLogger)

			resp, err := h.UpdateTenant(context.Background(), tt.request)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
				st, ok := status.FromError(err)
				if ok && st.Code() != tt.wantCode {
					t.Errorf("expected code %v, got %v", tt.wantCode, st.Code())
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if resp == nil {
					t.Error("expected response but got nil")
				}
			}
		})
	}
}

func TestHandler_DeleteTenant(t *testing.T) {
	tests := []struct {
		name       string
		request    *v0.DeleteTenantRequest
		setupMocks func(*MockServiceInterface, *MockLoggerInterface)
		wantErr    bool
		wantCode   codes.Code
	}{
		{
			name:    "success",
			request: &v0.DeleteTenantRequest{TenantId: "11111111-1111-1111-1111-111111111111"},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().DeleteTenant(gomock.Any(), "11111111-1111-1111-1111-111111111111").Return(nil)
			},
			wantErr: false,
		},
		{
			name:    "service error",
			request: &v0.DeleteTenantRequest{TenantId: "11111111-1111-1111-1111-111111111111"},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().DeleteTenant(gomock.Any(), "11111111-1111-1111-1111-111111111111").Return(errors.New("service error"))
			},
			wantErr: true,
		},
		{
			name:       "invalid tenant_id",
			request:    &v0.DeleteTenantRequest{TenantId: "not-a-uuid"},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {},
			wantErr:    true,
			wantCode:   codes.InvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)
			mockMonitor := NewMockMonitorInterface(ctrl)

			h := NewHandler(mockSvc, testValidator, mockTracer, mockMonitor, mockLogger)

			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.DeleteTenant").
				Return(context.Background(), trace.SpanFromContext(context.Background()))
			tt.setupMocks(mockSvc, mockLogger)

			_, err := h.DeleteTenant(context.Background(), tt.request)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
				st, ok := status.FromError(err)
				if ok && tt.wantCode != 0 && st.Code() != tt.wantCode {
					t.Errorf("expected code %v, got %v", tt.wantCode, st.Code())
				}
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestHandler_ProvisionUser(t *testing.T) {
	tests := []struct {
		name       string
		request    *v0.ProvisionUserRequest
		setupMocks func(*MockServiceInterface, *MockLoggerInterface)
		wantErr    bool
		wantCode   codes.Code
	}{
		{
			name: "success",
			request: &v0.ProvisionUserRequest{
				TenantId: "11111111-1111-1111-1111-111111111111",
				Email:    "user@example.com",
			},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ProvisionUser(gomock.Any(), "11111111-1111-1111-1111-111111111111", "user@example.com").Return(nil)
			},
			wantErr: false,
		},
		{
			name: "service error",
			request: &v0.ProvisionUserRequest{
				TenantId: "11111111-1111-1111-1111-111111111111",
				Email:    "user@example.com",
			},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ProvisionUser(gomock.Any(), "11111111-1111-1111-1111-111111111111", "user@example.com").
					Return(errors.New("service error"))
			},
			wantErr: true,
		},
		{
			name: "invalid tenant_id",
			request: &v0.ProvisionUserRequest{
				TenantId: "not-a-uuid",
				Email:    "user@example.com",
			},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {},
			wantErr:    true,
			wantCode:   codes.InvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)
			mockMonitor := NewMockMonitorInterface(ctrl)

			h := NewHandler(mockSvc, testValidator, mockTracer, mockMonitor, mockLogger)

			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.ProvisionUser").
				Return(context.Background(), trace.SpanFromContext(context.Background()))
			tt.setupMocks(mockSvc, mockLogger)

			resp, err := h.ProvisionUser(context.Background(), tt.request)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
				st, ok := status.FromError(err)
				if ok && tt.wantCode != 0 && st.Code() != tt.wantCode {
					t.Errorf("expected code %v, got %v", tt.wantCode, st.Code())
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if resp == nil || resp.Status != "provisioned" {
					t.Error("expected provisioned status")
				}
			}
		})
	}
}

func TestHandler_ListUserTenants(t *testing.T) {
	now := time.Now()
	tenants := []*types.Tenant{
		{ID: "tenant-1", Name: "Tenant 1", CreatedAt: now, Enabled: true},
	}

	tests := []struct {
		name       string
		request    *v0.ListUserTenantsRequest
		setupMocks func(*MockServiceInterface, *MockLoggerInterface)
		wantErr    bool
		wantCode   codes.Code
	}{
		{
			name:    "success",
			request: &v0.ListUserTenantsRequest{UserId: "22222222-2222-2222-2222-222222222222"},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ListTenantsByUserID(gomock.Any(), "22222222-2222-2222-2222-222222222222", gomock.Any()).Return(tenants, nil)
			},
			wantErr: false,
		},
		{
			name:    "service error",
			request: &v0.ListUserTenantsRequest{UserId: "22222222-2222-2222-2222-222222222222"},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ListTenantsByUserID(gomock.Any(), "22222222-2222-2222-2222-222222222222", gomock.Any()).Return(nil, errors.New("service error"))
			},
			wantErr: true,
		},
		{
			name:       "invalid user_id",
			request:    &v0.ListUserTenantsRequest{UserId: "not-a-uuid"},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {},
			wantErr:    true,
			wantCode:   codes.InvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)
			mockMonitor := NewMockMonitorInterface(ctrl)

			h := NewHandler(mockSvc, testValidator, mockTracer, mockMonitor, mockLogger)

			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.ListUserTenants").
				Return(context.Background(), trace.SpanFromContext(context.Background()))
			tt.setupMocks(mockSvc, mockLogger)

			resp, err := h.ListUserTenants(context.Background(), tt.request)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
				st, ok := status.FromError(err)
				if ok && tt.wantCode != 0 && st.Code() != tt.wantCode {
					t.Errorf("expected code %v, got %v", tt.wantCode, st.Code())
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if resp == nil {
					t.Error("expected response but got nil")
				}
			}
		})
	}
}

func TestHandler_ListTenantUsers(t *testing.T) {
	users := []*types.TenantUser{
		{UserID: "user-1", Email: "user1@example.com"},
	}

	tests := []struct {
		name              string
		request           *v0.ListTenantUsersRequest
		setupMocks        func(*MockServiceInterface, *MockLoggerInterface)
		wantErr           bool
		wantCode          codes.Code
		wantNextPageToken string
	}{
		{
			name:    "success",
			request: &v0.ListTenantUsersRequest{TenantId: "11111111-1111-1111-1111-111111111111"},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ListTenantUsers(gomock.Any(), "11111111-1111-1111-1111-111111111111", false, gomock.Any()).Return(users, "", nil)
			},
			wantErr: false,
		},
		{
			name:    "success with next page token",
			request: &v0.ListTenantUsersRequest{TenantId: "11111111-1111-1111-1111-111111111111"},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ListTenantUsers(gomock.Any(), "11111111-1111-1111-1111-111111111111", false, gomock.Any()).Return(users, "next-token-tu", nil)
			},
			wantErr:           false,
			wantNextPageToken: "next-token-tu",
		},
		{
			name:    "service error",
			request: &v0.ListTenantUsersRequest{TenantId: "11111111-1111-1111-1111-111111111111"},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {
				mockSvc.EXPECT().ListTenantUsers(gomock.Any(), "11111111-1111-1111-1111-111111111111", false, gomock.Any()).Return(nil, "", errors.New("service error"))
			},
			wantErr: true,
		},
		{
			name:       "invalid tenant_id",
			request:    &v0.ListTenantUsersRequest{TenantId: "not-a-uuid"},
			setupMocks: func(mockSvc *MockServiceInterface, mockLogger *MockLoggerInterface) {},
			wantErr:    true,
			wantCode:   codes.InvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)
			mockMonitor := NewMockMonitorInterface(ctrl)

			h := NewHandler(mockSvc, testValidator, mockTracer, mockMonitor, mockLogger)

			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.ListTenantUsers").
				Return(context.Background(), trace.SpanFromContext(context.Background()))
			tt.setupMocks(mockSvc, mockLogger)

			resp, err := h.ListTenantUsers(context.Background(), tt.request)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
				st, ok := status.FromError(err)
				if ok && tt.wantCode != 0 && st.Code() != tt.wantCode {
					t.Errorf("expected code %v, got %v", tt.wantCode, st.Code())
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if resp == nil {
					t.Error("expected response but got nil")
				}
				if resp != nil && resp.NextPageToken != tt.wantNextPageToken {
					t.Errorf("expected NextPageToken %q, got %q", tt.wantNextPageToken, resp.NextPageToken)
				}
			}
		})
	}
}

func TestHandler_LookupTenants(t *testing.T) {
	t.Parallel()
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()

	service := NewMockServiceInterface(mockCtrl)
	tracer := NewMockTracingInterface(mockCtrl)
	monitor := NewMockMonitorInterface(mockCtrl)
	logger := NewMockLoggerInterface(mockCtrl)
	setupLoggerMock(mockCtrl, logger)
	logger.EXPECT().Errorw(gomock.Any(), gomock.Any()).AnyTimes()
	logger.EXPECT().Errorw(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).AnyTimes()

	h := NewHandler(service, testValidator, tracer, monitor, logger)
	tracer.EXPECT().Start(gomock.Any(), gomock.Any()).DoAndReturn(func(c context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
		return c, trace.SpanFromContext(c)
	}).AnyTimes()
	ctx := context.Background()

	t.Run("success - by email", func(t *testing.T) {
		req := &v0.LookupTenantsRequest{Email: "test@example.com"}
		tenants := []*types.Tenant{{ID: "t1", Name: "Tenant 1"}, {ID: "t2", Name: "Tenant 2"}}
		service.EXPECT().LookupTenantsByEmail(ctx, req.Email).Return(tenants, nil)

		res, err := h.LookupTenants(ctx, req)
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if len(res.Tenants) != 2 || res.Tenants[0].Id != "t1" {
			t.Fatalf("unexpected result: %v", res.Tenants)
		}
	})

	t.Run("service error", func(t *testing.T) {
		req := &v0.LookupTenantsRequest{Email: "error@example.com"}
		service.EXPECT().LookupTenantsByEmail(ctx, req.Email).Return(nil, errors.New("something went wrong"))

		_, err := h.LookupTenants(ctx, req)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("success - by identity_id", func(t *testing.T) {
		identityID := "550e8400-e29b-41d4-a716-446655440000"
		req := &v0.LookupTenantsRequest{IdentityId: identityID}
		tenants := []*types.Tenant{{ID: "t1", Name: "Tenant 1"}}
		service.EXPECT().LookupTenantsByIdentityID(ctx, identityID).Return(tenants, nil)

		res, err := h.LookupTenants(ctx, req)
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if len(res.Tenants) != 1 || res.Tenants[0].Id != "t1" {
			t.Fatalf("unexpected result: %v", res.Tenants)
		}
	})

	t.Run("invalid - both email and identity_id", func(t *testing.T) {
		req := &v0.LookupTenantsRequest{
			Email:      "test@example.com",
			IdentityId: "550e8400-e29b-41d4-a716-446655440000",
		}

		_, err := h.LookupTenants(ctx, req)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		st, ok := status.FromError(err)
		if !ok {
			t.Fatalf("expected gRPC status error, got: %v", err)
		}
		if st.Code() != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", st.Code())
		}
	})

	t.Run("invalid - neither email nor identity_id", func(t *testing.T) {
		req := &v0.LookupTenantsRequest{}

		_, err := h.LookupTenants(ctx, req)
		if err == nil {
			t.Fatal("expected validation error, got nil")
		}
		st, ok := status.FromError(err)
		if !ok {
			t.Fatalf("expected gRPC status error, got: %v", err)
		}
		if st.Code() != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", st.Code())
		}
	})

	t.Run("invalid email - malformed", func(t *testing.T) {
		req := &v0.LookupTenantsRequest{Email: "not-an-email"}

		_, err := h.LookupTenants(ctx, req)
		if err == nil {
			t.Fatal("expected validation error, got nil")
		}
		st, ok := status.FromError(err)
		if !ok {
			t.Fatalf("expected gRPC status error, got: %v", err)
		}
		if st.Code() != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", st.Code())
		}
	})

	t.Run("invalid identity_id - not a UUID", func(t *testing.T) {
		req := &v0.LookupTenantsRequest{IdentityId: "not-a-uuid"}

		_, err := h.LookupTenants(ctx, req)
		if err == nil {
			t.Fatal("expected validation error, got nil")
		}
		st, ok := status.FromError(err)
		if !ok {
			t.Fatalf("expected gRPC status error, got: %v", err)
		}
		if st.Code() != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", st.Code())
		}
	})
}

func TestHandler_ListTenants_WithFilter(t *testing.T) {
	now := time.Now()
	tenants := []*types.Tenant{
		{ID: "11111111-1111-1111-1111-111111111111", Name: "Acme", CreatedAt: now, Enabled: true},
	}

	trueVal := true
	falseVal := false

	tests := []struct {
		name       string
		request    *v0.ListTenantsRequest
		setupMocks func(*MockServiceInterface)
		wantErr    bool
		wantLen    int
	}{
		{
			name:    "filter enabled=true",
			request: &v0.ListTenantsRequest{Enabled: &trueVal},
			setupMocks: func(mockSvc *MockServiceInterface) {
				mockSvc.EXPECT().ListTenants(gomock.Any(), optionsMatcher{check: func(o types.ListOptions) bool {
					return o.Enabled != nil && *o.Enabled == true
				}}).Return(tenants, "", nil)
			},
			wantLen: 1,
		},
		{
			name:    "filter enabled=false",
			request: &v0.ListTenantsRequest{Enabled: &falseVal},
			setupMocks: func(mockSvc *MockServiceInterface) {
				mockSvc.EXPECT().ListTenants(gomock.Any(), optionsMatcher{check: func(o types.ListOptions) bool {
					return o.Enabled != nil && *o.Enabled == false
				}}).Return(tenants, "", nil)
			},
			wantLen: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)
			mockMonitor := NewMockMonitorInterface(ctrl)

			h := NewHandler(mockSvc, testValidator, mockTracer, mockMonitor, mockLogger)

			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.ListTenants").
				Return(context.Background(), trace.SpanFromContext(context.Background())).AnyTimes()
			tt.setupMocks(mockSvc)

			resp, err := h.ListTenants(context.Background(), tt.request)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if resp == nil {
					t.Fatal("expected response but got nil")
				}
				if len(resp.Tenants) != tt.wantLen {
					t.Errorf("expected %d tenants, got %d", tt.wantLen, len(resp.Tenants))
				}
			}
		})
	}
}

func TestHandler_ListTenantUsers_WithFilter(t *testing.T) {
	users := []*types.TenantUser{
		{UserID: "user-1", Email: "owner@example.com"},
	}

	email := "owner@example.com"

	tests := []struct {
		name       string
		request    *v0.ListTenantUsersRequest
		setupMocks func(*MockServiceInterface)
		wantErr    bool
		wantLen    int
	}{
		{
			name:    "filter by email",
			request: &v0.ListTenantUsersRequest{TenantId: "11111111-1111-1111-1111-111111111111", Email: &email},
			setupMocks: func(mockSvc *MockServiceInterface) {
				mockSvc.EXPECT().ListTenantUsers(gomock.Any(), "11111111-1111-1111-1111-111111111111", false, optionsMatcher{check: func(o types.ListOptions) bool {
					return o.Email == "owner@example.com"
				}}).Return(users, "", nil)
			},
			wantLen: 1,
		},
		{
			name:       "invalid email rejected by validator",
			request:    &v0.ListTenantUsersRequest{TenantId: "11111111-1111-1111-1111-111111111111", Email: func() *string { s := "not-an-email"; return &s }()},
			setupMocks: func(mockSvc *MockServiceInterface) {},
			wantErr:    true,
		},
		{
			name: "filter by identity_id",
			request: &v0.ListTenantUsersRequest{
				TenantId:   "11111111-1111-1111-1111-111111111111",
				IdentityId: func() *string { s := "22222222-2222-2222-2222-222222222222"; return &s }(),
			},
			setupMocks: func(mockSvc *MockServiceInterface) {
				mockSvc.EXPECT().ListTenantUsers(gomock.Any(), "11111111-1111-1111-1111-111111111111", false, optionsMatcher{check: func(o types.ListOptions) bool {
					return o.IdentityID == "22222222-2222-2222-2222-222222222222"
				}}).Return(users, "", nil)
			},
			wantLen: 1,
		},
		{
			name: "identity_id takes precedence over email",
			request: &v0.ListTenantUsersRequest{
				TenantId:   "11111111-1111-1111-1111-111111111111",
				IdentityId: func() *string { s := "22222222-2222-2222-2222-222222222222"; return &s }(),
				Email:      func() *string { s := "ignored@example.com"; return &s }(),
			},
			setupMocks: func(mockSvc *MockServiceInterface) {
				mockSvc.EXPECT().ListTenantUsers(gomock.Any(), "11111111-1111-1111-1111-111111111111", false, optionsMatcher{check: func(o types.ListOptions) bool {
					return o.IdentityID == "22222222-2222-2222-2222-222222222222" && o.Email == ""
				}}).Return(users, "", nil)
			},
			wantLen: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)
			mockMonitor := NewMockMonitorInterface(ctrl)

			h := NewHandler(mockSvc, testValidator, mockTracer, mockMonitor, mockLogger)

			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.ListTenantUsers").
				Return(context.Background(), trace.SpanFromContext(context.Background())).AnyTimes()
			tt.setupMocks(mockSvc)

			resp, err := h.ListTenantUsers(context.Background(), tt.request)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got none")
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if resp == nil {
					t.Fatal("expected response but got nil")
				}
				if len(resp.Users) != tt.wantLen {
					t.Errorf("expected %d users, got %d", tt.wantLen, len(resp.Users))
				}
			}
		})
	}
}

// newTestHandler builds a Handler whose tracer accepts any span.
func newTestHandler(t *testing.T) (*Handler, *MockServiceInterface) {
	svc, tracer, monitor, logger := newHandlerMocks(t)
	return NewHandler(svc, testValidator, tracer, monitor, logger), svc
}

// newHandlerMocks returns what a handler is built with; the tracer accepts
// any span.
func newHandlerMocks(t *testing.T) (*MockServiceInterface, *MockTracingInterface, *MockMonitorInterface, *MockLoggerInterface) {
	ctrl := gomock.NewController(t)
	svc := NewMockServiceInterface(ctrl)
	tracer := NewMockTracingInterface(ctrl)
	logger := NewMockLoggerInterface(ctrl)
	setupLoggerMock(ctrl, logger)
	tracer.EXPECT().Start(gomock.Any(), gomock.Any()).DoAndReturn(
		func(c context.Context, _ string, _ ...trace.SpanStartOption) (context.Context, trace.Span) {
			return c, trace.SpanFromContext(c)
		}).AnyTimes()
	return svc, tracer, NewMockMonitorInterface(ctrl), logger
}

func TestHandler_RemoveTenantUser(t *testing.T) {
	tenantID := "11111111-1111-1111-1111-111111111111"
	userID := "22222222-2222-2222-2222-222222222222"

	tests := []struct {
		name     string
		request  *v0.RemoveTenantUserRequest
		svcErr   error
		callsSvc bool
		wantCode codes.Code
	}{
		{name: "success", request: &v0.RemoveTenantUserRequest{TenantId: tenantID, UserId: userID}, callsSvc: true, wantCode: codes.OK},
		{name: "not a member", request: &v0.RemoveTenantUserRequest{TenantId: tenantID, UserId: userID}, callsSvc: true, svcErr: fmt.Errorf("%w: x", ErrMemberNotFound), wantCode: codes.NotFound},
		{name: "service error", request: &v0.RemoveTenantUserRequest{TenantId: tenantID, UserId: userID}, callsSvc: true, svcErr: errors.New("boom"), wantCode: codes.Internal},
		{name: "invalid user_id", request: &v0.RemoveTenantUserRequest{TenantId: tenantID, UserId: "nope"}, wantCode: codes.InvalidArgument},
		{name: "invalid tenant_id", request: &v0.RemoveTenantUserRequest{TenantId: "nope", UserId: userID}, wantCode: codes.InvalidArgument},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)

			h := NewHandler(mockSvc, testValidator, mockTracer, NewMockMonitorInterface(ctrl), mockLogger)
			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.RemoveTenantUser").
				Return(context.Background(), trace.SpanFromContext(context.Background()))
			if tt.callsSvc {
				mockSvc.EXPECT().RemoveTenantUser(gomock.Any(), tenantID, tt.request.UserId).Return(tt.svcErr)
			}

			_, err := h.RemoveTenantUser(context.Background(), tt.request)
			if got := status.Code(err); got != tt.wantCode {
				t.Fatalf("code %v, want %v (err %v)", got, tt.wantCode, err)
			}
		})
	}
}

// A database timeout tells the caller to try again, not that the service is
// broken.
func TestHandler_LookupTenants_DatabaseTimeout(t *testing.T) {
	h, svc := newTestHandler(t)
	svc.EXPECT().LookupTenantsByEmail(gomock.Any(), "hank@hooli.example").
		Return(nil, fmt.Errorf("failed to list tenants: %w", &pgconn.PgError{Code: "57014"}))

	_, err := h.LookupTenants(context.Background(), &v0.LookupTenantsRequest{Email: "hank@hooli.example"})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("want Unavailable, got %v", err)
	}
}

func TestHandler_ProvisionUser_Rules(t *testing.T) {
	req := &v0.ProvisionUserRequest{TenantId: tTenant, Email: "hank@hooli.example"}

	t.Run("already a member", func(t *testing.T) {
		h, svc := newTestHandler(t)
		svc.EXPECT().ProvisionUser(gomock.Any(), tTenant, "hank@hooli.example").Return(ErrAlreadyMember)
		_, err := h.ProvisionUser(context.Background(), req)
		if status.Code(err) != codes.AlreadyExists {
			t.Fatalf("want AlreadyExists, got %v", err)
		}
	})

	t.Run("personal tenant", func(t *testing.T) {
		h, svc := newTestHandler(t)
		svc.EXPECT().ProvisionUser(gomock.Any(), tTenant, "hank@hooli.example").Return(ErrPersonalTenant)
		_, err := h.ProvisionUser(context.Background(), req)
		if status.Code(err) != codes.FailedPrecondition || reasonOf(err) != "PERSONAL_TENANT" {
			t.Fatalf("got %v", err)
		}
	})
}

func TestHandler_InviteMember_Rules(t *testing.T) {
	req := &v0.InviteMemberRequest{TenantId: tTenant, Email: "bob@initech.example"}

	t.Run("domain not allowed", func(t *testing.T) {
		h, svc := newTestHandler(t)
		svc.EXPECT().InviteMember(gomock.Any(), tTenant, "bob@initech.example").Return(nil, ErrDomainNotAllowed)
		_, err := h.InviteMember(context.Background(), req)
		if status.Code(err) != codes.InvalidArgument || reasonOf(err) != "DOMAIN_NOT_ALLOWED" {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("membership only", func(t *testing.T) {
		h, svc := newTestHandler(t)
		svc.EXPECT().InviteMember(gomock.Any(), gomock.Any(), gomock.Any()).Return(&types.Invitation{}, nil)
		resp, err := h.InviteMember(context.Background(), req)
		if err != nil || resp.Link != "" || resp.Code != "" || resp.Status != "invited" {
			t.Fatalf("got %+v, %v", resp, err)
		}
	})
}

func TestHandler_CreateTenant_Caller(t *testing.T) {
	userID := "22222222-2222-2222-2222-222222222222"

	user := authentication.WithUserID(context.Background(), userID)
	tests := []struct {
		name     string
		ctx      context.Context
		callsSvc bool
		admin    string
		wantCode codes.Code
	}{
		{name: "the caller becomes the admin", ctx: user, callsSvc: true, admin: userID, wantCode: codes.OK},
		{name: "a user's token from a client", ctx: authentication.WithClientID(user, "portal"), callsSvc: true, admin: userID, wantCode: codes.OK},
		{name: "a client's token: no admin", ctx: authentication.WithClientID(user, userID), callsSvc: true, wantCode: codes.OK},
		{name: "no caller", ctx: context.Background(), wantCode: codes.Unauthenticated},
		{name: "a subject that is not a UUID", ctx: authentication.WithUserID(context.Background(), "user@example.com"), wantCode: codes.InvalidArgument},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockSvc := NewMockServiceInterface(ctrl)
			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			setupLoggerMock(ctrl, mockLogger)

			h := NewHandler(mockSvc, testValidator, mockTracer, NewMockMonitorInterface(ctrl), mockLogger)
			mockTracer.EXPECT().Start(gomock.Any(), "tenant.Handler.CreateTenant").Return(tt.ctx, trace.SpanFromContext(tt.ctx))
			if tt.callsSvc {
				mockSvc.EXPECT().CreateTenant(gomock.Any(), "Hooli", tt.admin).Return(&types.Tenant{ID: "t", Name: "Hooli"}, nil)
			}

			_, err := h.CreateTenant(tt.ctx, &v0.CreateTenantRequest{Name: "Hooli"})
			if got := status.Code(err); got != tt.wantCode {
				t.Fatalf("code %v, want %v (err %v)", got, tt.wantCode, err)
			}
		})
	}
}
