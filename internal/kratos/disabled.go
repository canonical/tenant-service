// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package kratos

import (
	"context"
	"errors"

	ory "github.com/ory/client-go"
)

// ErrDisabled is returned by every method of DisabledClient.
var ErrDisabled = errors.New("identity management is disabled: KRATOS_ADMIN_URL is not set")

// DisabledClient stands in for Kratos when no admin URL is configured, so the
// service can run without it: every call that needs an identity fails with
// ErrDisabled, and the calls that need none work as usual.
type DisabledClient struct{}

// NewDisabledClient returns a client whose every method fails with ErrDisabled.
func NewDisabledClient() *DisabledClient {
	return &DisabledClient{}
}

func (*DisabledClient) GetIdentityIDByEmail(context.Context, string) (string, error) {
	return "", ErrDisabled
}

func (*DisabledClient) CreateIdentity(context.Context, string) (string, error) {
	return "", ErrDisabled
}

func (*DisabledClient) GetIdentity(context.Context, string) (*ory.Identity, error) {
	return nil, ErrDisabled
}

func (*DisabledClient) GetIdentities(context.Context, []string) (map[string]*ory.Identity, error) {
	return nil, ErrDisabled
}

func (*DisabledClient) CreateRecoveryLink(context.Context, string, string) (string, string, error) {
	return "", "", ErrDisabled
}
