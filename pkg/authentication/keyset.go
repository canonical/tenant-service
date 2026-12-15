// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package authentication

import (
	"context"
	"errors"
	"net/url"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/canonical/tenant-service/internal/logging"
	"github.com/canonical/tenant-service/internal/monitoring"
	"github.com/canonical/tenant-service/internal/tracing"
)

var _ TokenVerifierInterface = (*KeySetVerifier)(nil)

var errInvalidJWKSURL = errors.New("the JWKS URL must be an http or https URL with a host and no credentials")

// KeySetVerifier admits the tokens that a key set signed, for example the ones
// that the gateway forwards after it authorizes the request.
type KeySetVerifier struct {
	verifier *oidc.IDTokenVerifier

	tracer  tracing.TracingInterface
	monitor monitoring.MonitorInterface
	logger  logging.LoggerInterface
}

// VerifyToken returns the caller of a token that the key set signed.
func (v *KeySetVerifier) VerifyToken(ctx context.Context, rawToken string) (*Caller, error) {
	ctx, span := v.tracer.Start(ctx, "authentication.KeySetVerifier.VerifyToken")
	defer span.End()

	token, err := v.verifier.Verify(ctx, rawToken)
	if err != nil {
		v.logger.Security().AuthzFailure("", "jwt_api_access")
		return nil, err
	}

	if token.Subject == "" {
		v.logger.Debugf("Token missing subject claim")
		v.logger.Security().AuthzFailure("", "jwt_api_access")
		return nil, errors.New("unauthorized: token missing subject claim")
	}

	var claims struct {
		ClientID string `json:"client_id"`
	}
	if err := token.Claims(&claims); err != nil {
		v.logger.Debugf("Failed to extract claims: %v", err)
		v.logger.Security().AuthzFailure("", "jwt_api_access")
		return nil, err
	}

	return &Caller{ID: token.Subject, ClientID: claims.ClientID}, nil
}

// NewKeySetVerifier verifies tokens with the key set at jwksURL only: it checks
// no issuer.
func NewKeySetVerifier(
	ctx context.Context,
	jwksURL string,
	tracer tracing.TracingInterface,
	monitor monitoring.MonitorInterface,
	logger logging.LoggerInterface,
) (*KeySetVerifier, error) {
	u, err := url.Parse(jwksURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil, errInvalidJWKSURL
	}

	ctx = oidc.ClientContext(ctx, &otelHTTPClient)

	return &KeySetVerifier{
		verifier: oidc.NewVerifier("", oidc.NewRemoteKeySet(ctx, jwksURL), &oidc.Config{
			SkipClientIDCheck:    true,
			SkipIssuerCheck:      true,
			SupportedSigningAlgs: []string{oidc.RS256, oidc.ES256},
		}),
		tracer:  tracer,
		monitor: monitor,
		logger:  logger,
	}, nil
}
