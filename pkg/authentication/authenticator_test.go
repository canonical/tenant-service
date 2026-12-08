// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package authentication

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestNewHTTPAuthenticator(t *testing.T) {
	tests := []struct {
		name        string
		httpJwksURL string
		wantKeySet  bool
		wantErr     error
	}{
		{name: "without a key set the HTTP API keeps the gRPC verifier"},
		{name: "with a key set the HTTP API has its own verifier", httpJwksURL: "https://sts.example.com/.well-known/jwks.json", wantKeySet: true},
		{name: "an invalid key set URL is an error", httpJwksURL: "sts.example.com/jwks.json", wantErr: errInvalidJWKSURL},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockLogger := NewMockLoggerInterface(ctrl)
			grpcVerifier := NewMockTokenVerifierInterface(ctrl)
			if tt.wantKeySet {
				mockLogger.EXPECT().Infof(gomock.Any(), gomock.Any())
			}

			verifier, err := NewHTTPAuthenticator(context.Background(), tt.httpJwksURL, grpcVerifier, NewMockTracingInterface(ctrl), NewMockMonitorInterface(ctrl), mockLogger)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			if tt.wantKeySet {
				assert.IsType(t, &KeySetVerifier{}, verifier)
			} else {
				assert.Same(t, grpcVerifier, verifier)
			}
		})
	}
}
