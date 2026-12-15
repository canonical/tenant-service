// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package authentication

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"
)

// createTestKeySetServer serves a JWKS with an RSA key ("key-1") and an EC key ("ec-1").
func createTestKeySetServer(t *testing.T, rsaKey *rsa.PrivateKey, ecKey *ecdsa.PrivateKey) *httptest.Server {
	t.Helper()
	ecPub, err := ecKey.PublicKey.ECDH()
	require.NoError(t, err)
	point := ecPub.Bytes()

	b64 := base64.RawURLEncoding.EncodeToString
	jwks := map[string]interface{}{
		"keys": []map[string]interface{}{
			{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "key-1", "n": b64(rsaKey.N.Bytes()), "e": b64(big.NewInt(int64(rsaKey.E)).Bytes())},
			{"kty": "EC", "alg": "ES256", "use": "sig", "kid": "ec-1", "crv": "P-256", "x": b64(point[1:33]), "y": b64(point[33:])},
		},
	}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
}

// signKeySetTestJWT signs claims with RS256 (RSA key), ES256 (EC key) or HS256 (secret).
func signKeySetTestJWT(t *testing.T, alg, keyID string, key any, claims map[string]interface{}) string {
	t.Helper()
	header, err := json.Marshal(map[string]string{"alg": alg, "typ": "JWT", "kid": keyID})
	require.NoError(t, err)
	payload, err := json.Marshal(claims)
	require.NoError(t, err)

	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	h := sha256.Sum256([]byte(input))

	var sig []byte
	switch k := key.(type) {
	case *rsa.PrivateKey:
		sig, err = rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, h[:])
		require.NoError(t, err)
	case *ecdsa.PrivateKey:
		r, s, err := ecdsa.Sign(rand.Reader, k, h[:])
		require.NoError(t, err)
		sig = append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	case []byte:
		mac := hmac.New(sha256.New, k)
		mac.Write([]byte(input))
		sig = mac.Sum(nil)
	}

	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestKeySetVerifier_VerifyToken(t *testing.T) {
	ctx := context.Background()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	server := createTestKeySetServer(t, key, ecKey)
	defer server.Close()

	tests := []struct {
		name    string
		alg     string
		keyID   string
		key     any
		claims  map[string]interface{}
		want    *Caller
		wantErr string
	}{
		{
			name:   "a token of the key set is admitted, whatever its issuer",
			alg:    "RS256",
			keyID:  "key-1",
			key:    key,
			claims: map[string]interface{}{"iss": "any-issuer", "sub": "user-1"},
			want:   &Caller{ID: "user-1"},
		},
		{
			name:   "an ES256 token of the key set is admitted",
			alg:    "ES256",
			keyID:  "ec-1",
			key:    ecKey,
			claims: map[string]interface{}{"iss": "any-issuer", "sub": "user-1"},
			want:   &Caller{ID: "user-1"},
		},
		{
			name:   "a client's token keeps its client_id",
			alg:    "RS256",
			keyID:  "key-1",
			key:    key,
			claims: map[string]interface{}{"sub": "client-1", "client_id": "client-1"},
			want:   &Caller{ID: "client-1", ClientID: "client-1"},
		},
		{
			name:    "a token needs the key set's signature",
			alg:     "RS256",
			keyID:   "key-1",
			key:     otherKey,
			claims:  map[string]interface{}{"sub": "user-1"},
			wantErr: "failed to verify signature",
		},
		{
			name:    "a token needs an algorithm of the key set",
			alg:     "HS256",
			keyID:   "key-1",
			key:     []byte("shared-key"),
			claims:  map[string]interface{}{"sub": "user-1"},
			wantErr: "unexpected signature algorithm",
		},
		{
			name:    "an expired token is refused",
			alg:     "RS256",
			keyID:   "key-1",
			key:     key,
			claims:  map[string]interface{}{"sub": "user-1", "exp": time.Now().Add(-time.Minute).Unix()},
			wantErr: "token is expired",
		},
		{
			name:    "a token needs a subject",
			alg:     "RS256",
			keyID:   "key-1",
			key:     key,
			claims:  map[string]interface{}{"iss": "any-issuer"},
			wantErr: "token missing subject claim",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockTracer := NewMockTracingInterface(ctrl)
			mockLogger := NewMockLoggerInterface(ctrl)
			mockSecurity := NewMockSecurityLoggerInterface(ctrl)

			mockTracer.EXPECT().Start(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, spanName string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
					return ctx, trace.SpanFromContext(ctx)
				},
			)
			mockLogger.EXPECT().Debugf(gomock.Any()).AnyTimes()
			mockLogger.EXPECT().Security().Return(mockSecurity).AnyTimes()
			audits := 0
			if tt.wantErr != "" {
				audits = 1
			}
			mockSecurity.EXPECT().AuthzFailure("", "jwt_api_access").Times(audits)

			claims := map[string]interface{}{"exp": time.Now().Add(time.Hour).Unix()}
			maps.Copy(claims, tt.claims)
			token := signKeySetTestJWT(t, tt.alg, tt.keyID, tt.key, claims)

			verifier, err := NewKeySetVerifier(ctx, server.URL, mockTracer, NewMockMonitorInterface(ctrl), mockLogger)
			require.NoError(t, err)

			caller, err := verifier.VerifyToken(ctx, token)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, caller)
		})
	}
}

func TestNewKeySetVerifier(t *testing.T) {
	tests := []struct {
		name    string
		jwksURL string
		wantErr bool
	}{
		{name: "an https URL with a host", jwksURL: "https://sts.example.com/.well-known/jwks.json"},
		{name: "another scheme", jwksURL: "ftp://sts.example.com/.well-known/jwks.json", wantErr: true},
		{name: "no host", jwksURL: "https:///.well-known/jwks.json", wantErr: true},
		{name: "credentials in the URL", jwksURL: "https://user:pass@sts.example.com/.well-known/jwks.json", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			_, err := NewKeySetVerifier(context.Background(), tt.jwksURL, NewMockTracingInterface(ctrl), NewMockMonitorInterface(ctrl), NewMockLoggerInterface(ctrl))
			if tt.wantErr {
				require.ErrorIs(t, err, errInvalidJWKSURL)
				return
			}
			require.NoError(t, err)
		})
	}
}
