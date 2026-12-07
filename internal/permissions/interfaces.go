// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package permissions

import (
	"context"

	v1 "github.com/canonical/authorization-service/api/v1"
)

// Publisher defines the contract for publishing permission lifecycle events
// to downstream authorization infrastructure (Kafka in platform mode or
// Authorization Service gRPC ingestion in standalone mode).
type Publisher interface {
	// Publish publishes permission operations asynchronously for the specified tenant.
	Publish(ctx context.Context, tenantID string, ops ...*v1.PermissionOperation)

	// Close flushes any pending messages and releases underlying connections.
	Close() error
}

// Sender sends permission operations and waits for the authorization service to
// accept them.
type Sender interface {
	// Send sends ops in envelopes of at most MaxOperationsPerEnvelope operations, one
	// after the other, and returns the first error.
	Send(ctx context.Context, ops ...*v1.PermissionOperation) error

	// Close releases underlying connections.
	Close() error
}

// NoopPublisher is a no-op implementation of Publisher used when permission publishing is disabled or during testing.
type NoopPublisher struct{}

var _ Publisher = (*NoopPublisher)(nil)

// NewNoopPublisher creates a new NoopPublisher.
func NewNoopPublisher() *NoopPublisher {
	return &NoopPublisher{}
}

// Publish implements Publisher.
func (n *NoopPublisher) Publish(ctx context.Context, tenantID string, ops ...*v1.PermissionOperation) {
}

// Close implements Publisher.
func (n *NoopPublisher) Close() error {
	return nil
}
