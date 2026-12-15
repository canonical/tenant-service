// Copyright 2025 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package authentication

import "context"

// Define a private custom type to avoid collisions
type contextKey struct{}

var userContextKey = contextKey{}

type clientContextKey struct{}

// Caller is what a verified token says about its holder.
type Caller struct {
	// ID is the sub claim.
	ID string
	// ClientID is the client_id claim, empty when the token has none.
	ClientID string
}

// WithUserID returns a new context with the given user ID derived from the parent context.
func WithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userContextKey, userID)
}

// GetUserID retrieves the user ID from the context.
// Returns an empty string and false if the user ID is not present.
func GetUserID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(userContextKey).(string)
	return id, ok
}

// WithClientID returns a new context with the client_id of the token.
func WithClientID(ctx context.Context, clientID string) context.Context {
	return context.WithValue(ctx, clientContextKey{}, clientID)
}

// IsClient reports whether the token is for a client: its client_id is equal to its sub.
func IsClient(ctx context.Context) bool {
	clientID, _ := ctx.Value(clientContextKey{}).(string)
	userID, _ := GetUserID(ctx)
	return clientID != "" && clientID == userID
}

func withCaller(ctx context.Context, caller *Caller) context.Context {
	return WithClientID(WithUserID(ctx, caller.ID), caller.ClientID)
}
