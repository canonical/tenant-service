// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"testing"

	v0 "github.com/canonical/identity-platform-api/v0/tenant"
	"github.com/canonical/tenant-service/internal/config"
	"github.com/canonical/tenant-service/internal/logging"
	"github.com/canonical/tenant-service/internal/monitoring"
	"github.com/canonical/tenant-service/internal/tracing"
	"github.com/canonical/tenant-service/pkg/authentication"
	"google.golang.org/grpc"
)

// Every RPC either writes, and runs in a transaction, or only reads, and runs
// without one: a new RPC has to be put on one side here.
func TestGRPCReadOnlyMethods(t *testing.T) {
	readOnly, err := grpcReadOnlyMethods()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	transactional := map[string]bool{
		v0.TenantService_InviteMember_FullMethodName:                    true,
		v0.TenantService_CreateTenant_FullMethodName:                    true,
		v0.TenantService_UpdateTenant_FullMethodName:                    true,
		v0.TenantService_DeleteTenant_FullMethodName:                    true,
		v0.TenantService_ProvisionUser_FullMethodName:                   true,
		v0.TenantService_RemoveTenantUser_FullMethodName:                true,
		v0.TenantService_SetTenantMFAPolicy_FullMethodName:              true,
		v0.TenantSignInService_JoinTenant_FullMethodName:                true,
		v0.TenantSignInService_CreatePersonalTenant_FullMethodName:      true,
		v0.TenantSSOPolicyService_SetTenantSSOPolicy_FullMethodName:     true,
		v0.TenantSSOPolicyService_SetTenantSSODomains_FullMethodName:    true,
		v0.TenantSSOPolicyService_RemoveTenantSSOBinding_FullMethodName: true,
	}

	for _, sd := range []grpc.ServiceDesc{
		v0.TenantService_ServiceDesc,
		v0.TenantSignInService_ServiceDesc,
		v0.TenantSSOPolicyService_ServiceDesc,
	} {
		for _, m := range sd.Methods {
			method := "/" + sd.ServiceName + "/" + m.MethodName
			if readOnly[method] == transactional[method] {
				t.Errorf("%s: read-only %v, transactional %v", method, readOnly[method], transactional[method])
			}
		}
	}
}

func TestBuildHTTPVerifier(t *testing.T) {
	logger := logging.NewNoopLogger()
	tracer := tracing.NewNoopTracer()
	monitor := monitoring.NewNoopMonitor("tenant-service", logger)
	grpcVerifier := authentication.NewNoopVerifier()

	tests := []struct {
		name       string
		specs      config.EnvSpec
		wantKeySet bool
		wantErr    bool
	}{
		{
			name:  "without a key set the HTTP API keeps the gRPC verifier",
			specs: config.EnvSpec{AuthenticationEnabled: true},
		},
		{
			name:       "with a key set the HTTP API has its own verifier",
			specs:      config.EnvSpec{AuthenticationEnabled: true, AuthenticationHTTPJwksURL: "https://sts.example.com/.well-known/jwks.json"},
			wantKeySet: true,
		},
		{
			name:  "the key set has no effect without authentication",
			specs: config.EnvSpec{AuthenticationHTTPJwksURL: "https://sts.example.com/.well-known/jwks.json"},
		},
		{
			name:    "an invalid key set URL stops the start",
			specs:   config.EnvSpec{AuthenticationEnabled: true, AuthenticationHTTPJwksURL: "sts.example.com/jwks.json"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verifier, err := buildHTTPVerifier(&tt.specs, grpcVerifier, tracer, monitor, logger)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if _, isKeySet := verifier.(*authentication.KeySetVerifier); isKeySet != tt.wantKeySet {
				t.Fatalf("key set verifier: got %v, want %v", isKeySet, tt.wantKeySet)
			}
			if !tt.wantKeySet && verifier != authentication.TokenVerifierInterface(grpcVerifier) {
				t.Fatal("expected the gRPC verifier")
			}
		})
	}
}
