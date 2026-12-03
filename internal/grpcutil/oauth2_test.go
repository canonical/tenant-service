// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package grpcutil

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	v1 "github.com/canonical/authorization-service/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func TestCredentials_Validate(t *testing.T) {
	valid := Credentials{
		TokenURL:     "http://localhost:4444/oauth2/token",
		ClientID:     "cid",
		ClientSecret: "csecret",
	}
	require.NoError(t, valid.Validate())

	_, err := Dial(context.Background(), "", valid, false, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "gRPC address")

	_, err = Dial(context.Background(), "localhost:9091", Credentials{ClientID: "cid", ClientSecret: "s"}, false, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "token URL")

	_, err = Dial(context.Background(), "localhost:9091", Credentials{TokenURL: "http://x", ClientSecret: "s"}, false, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "client ID")

	_, err = Dial(context.Background(), "localhost:9091", Credentials{TokenURL: "http://x", ClientID: "cid"}, false, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "client secret")

	tlsConn, err := Dial(context.Background(), "localhost:9091", valid, true, "")
	require.NoError(t, err)
	require.NoError(t, tlsConn.Close())
}

func TestTokenSource_CachingRefreshAndScopes(t *testing.T) {
	var tokenCalls atomic.Int32
	var authHeader string
	var gotScope string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := tokenCalls.Add(1)
		authHeader = r.Header.Get("Authorization")
		_ = r.ParseForm()
		gotScope = r.Form.Get("scope")
		w.Header().Set("Content-Type", "application/json")
		expiresIn := 3600
		if call == 1 {
			// Already within x/oauth2's 10s expiry delta so the next Token() call refreshes.
			expiresIn = 1
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "tok-" + string(rune('0'+call)),
			"token_type":   "Bearer",
			"expires_in":   expiresIn,
		})
	}))
	defer srv.Close()

	ts := TokenSource(context.Background(), Credentials{
		TokenURL:     srv.URL,
		ClientID:     "cid",
		ClientSecret: "csecret",
		Scopes:       []string{"tenant-service", "openid"},
	})

	tok1, err := ts.Token()
	require.NoError(t, err)
	assert.Equal(t, "tok-1", tok1.AccessToken)
	assert.Contains(t, authHeader, "Basic ")
	assert.Equal(t, "tenant-service openid", gotScope)
	assert.Equal(t, int32(1), tokenCalls.Load())

	// Second call refreshes because tok-1 is within the expiry delta.
	tok2, err := ts.Token()
	require.NoError(t, err)
	assert.Equal(t, "tok-2", tok2.AccessToken)
	assert.Equal(t, int32(2), tokenCalls.Load())

	// Third call reuses cached tok-2.
	tok3, err := ts.Token()
	require.NoError(t, err)
	assert.Equal(t, "tok-2", tok3.AccessToken)
	assert.Equal(t, int32(2), tokenCalls.Load())
}

func TestBearerPerRPCCredentials_RequireTransportSecurity(t *testing.T) {
	ts := TokenSource(context.Background(), Credentials{
		TokenURL:     "http://localhost:4444/oauth2/token",
		ClientID:     "cid",
		ClientSecret: "csecret",
	})

	plain := newBearerPerRPCCredentials(ts, false)
	assert.False(t, plain.RequireTransportSecurity())

	secure := newBearerPerRPCCredentials(ts, true)
	assert.True(t, secure.RequireTransportSecurity())
}

func TestBearerPerRPCCredentials_TokenFailureClassification(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		wantCode   codes.Code
	}{
		{name: "400 maps to Unauthenticated", statusCode: http.StatusBadRequest, wantCode: codes.Unauthenticated},
		{name: "401 maps to Unauthenticated", statusCode: http.StatusUnauthorized, wantCode: codes.Unauthenticated},
		{name: "503 maps to Unavailable", statusCode: http.StatusServiceUnavailable, wantCode: codes.Unavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
			}))
			defer srv.Close()

			perRPC := newBearerPerRPCCredentials(TokenSource(context.Background(), Credentials{
				TokenURL:     srv.URL,
				ClientID:     "cid",
				ClientSecret: "csecret",
			}), false)

			_, err := perRPC.GetRequestMetadata(context.Background())
			require.Error(t, err)
			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}

	t.Run("unreachable endpoint maps to Unavailable", func(t *testing.T) {
		perRPC := newBearerPerRPCCredentials(TokenSource(context.Background(), Credentials{
			TokenURL:     "http://127.0.0.1:1/oauth2/token",
			ClientID:     "cid",
			ClientSecret: "csecret",
		}), false)

		_, err := perRPC.GetRequestMetadata(context.Background())
		require.Error(t, err)
		assert.Equal(t, codes.Unavailable, status.Code(err))
	})

	t.Run("token endpoint timeout while RPC context is active maps to Unavailable", func(t *testing.T) {
		perRPC := newBearerPerRPCCredentials(errTokenSource{err: context.DeadlineExceeded}, false)

		_, err := perRPC.GetRequestMetadata(context.Background())
		require.Error(t, err)
		assert.Equal(t, codes.Unavailable, status.Code(err))
	})

	t.Run("respects per-RPC context deadline and coalesces stalled token fetches", func(t *testing.T) {
		var hits atomic.Int32
		hitOnce := make(chan struct{})
		unblock := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hits.Add(1) == 1 {
				close(hitOnce)
			}
			<-unblock
		}))
		defer srv.Close()
		defer close(unblock)

		perRPC := newBearerPerRPCCredentials(TokenSource(context.Background(), Credentials{
			TokenURL:     srv.URL,
			ClientID:     "cid",
			ClientSecret: "csecret",
		}), false)

		var wg sync.WaitGroup
		for range 5 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
				defer cancel()
				_, err := perRPC.GetRequestMetadata(ctx)
				require.Error(t, err)
				assert.Equal(t, codes.DeadlineExceeded, status.Code(err))
			}()
		}

		<-hitOnce
		wg.Wait()
		assert.Equal(t, int32(1), hits.Load(), "concurrent callers must share a single in-flight token fetch")
	})
}

type errTokenSource struct {
	err error
}

func (s errTokenSource) Token() (*oauth2.Token, error) {
	return nil, s.err
}

type authCheckingIngestionServer struct {
	v1.UnimplementedPermissionIngestionServiceServer
	acceptedToken string
}

func (s *authCheckingIngestionServer) IngestPermissionUpdate(
	ctx context.Context,
	_ *v1.PermissionUpdateEnvelope,
) (*v1.IngestPermissionUpdateResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	vals := md.Get("authorization")
	if len(vals) == 0 || vals[0] != "Bearer "+s.acceptedToken {
		return nil, status.Error(codes.Unauthenticated, "invalid bearer token")
	}
	return &v1.IngestPermissionUpdateResponse{}, nil
}

func TestDial_InvalidatesCachedTokenOnUnauthenticated(t *testing.T) {
	var tokenCalls atomic.Int32
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := tokenCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "tok-" + string(rune('0'+call)),
			"token_type":   "Bearer",
			"expires_in":   3600,
		})
	}))
	defer tokenSrv.Close()

	lis := bufconn.Listen(1024 * 1024)
	defer func() { _ = lis.Close() }()

	srv := &authCheckingIngestionServer{acceptedToken: "tok-2"}
	grpcSrv := grpc.NewServer()
	v1.RegisterPermissionIngestionServiceServer(grpcSrv, srv)
	go func() { _ = grpcSrv.Serve(lis) }()
	defer grpcSrv.Stop()

	conn, err := Dial(
		context.Background(),
		"passthrough:///bufnet",
		Credentials{
			TokenURL:     tokenSrv.URL,
			ClientID:     "cid",
			ClientSecret: "csecret",
		},
		false,
		"",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return lis.Dial()
		}),
	)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	client := v1.NewPermissionIngestionServiceClient(conn)

	// First RPC acquires tok-1 (expires_in=3600), gets rejected with Unauthenticated, and invalidates cache.
	_, err = client.IngestPermissionUpdate(context.Background(), &v1.PermissionUpdateEnvelope{})
	require.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	assert.Equal(t, int32(1), tokenCalls.Load())

	// Second RPC fetches fresh tok-2 immediately instead of reusing rejected tok-1 until TTL expiry.
	_, err = client.IngestPermissionUpdate(context.Background(), &v1.PermissionUpdateEnvelope{})
	require.NoError(t, err)
	assert.Equal(t, int32(2), tokenCalls.Load())
}
