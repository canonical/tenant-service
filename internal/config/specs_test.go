// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestParseScopes(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{name: "empty", raw: "", want: []string{}},
		{name: "whitespace only", raw: "   \t\n ", want: []string{}},
		{name: "comma separated", raw: "a,b,c", want: []string{"a", "b", "c"}},
		{name: "space separated", raw: "a b c", want: []string{"a", "b", "c"}},
		{name: "mixed commas and whitespace", raw: " a , b\tc , , d ", want: []string{"a", "b", "c", "d"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ParseScopes(tt.raw))
		})
	}
}

func TestEnvSpec_PermissionsConfig(t *testing.T) {
	spec := &EnvSpec{
		PermissionsPublishingMode:       "  StandAlone ",
		KafkaBrokers:                    []string{"localhost:9092"},
		KafkaPermissionsTopic:           "permissions.tenant-service",
		AuthorizationServiceGRPCAddress: "localhost:9091",
		AuthorizationServiceGRPCTimeout: 5 * time.Second,
		AuthorizationServiceGRPCWorkers: 5,
		AuthorizationServiceTLSEnabled:  true,
		ServiceTokenURL:                 "http://localhost:4444/oauth2/token",
		ServiceClientID:                 "cid",
		ServiceClientSecret:             "csecret",
		ServiceTokenScopes:              "openid, tenant-service",
	}

	cfg := spec.PermissionsConfig()
	assert.Equal(t, "standalone", cfg.Mode)
	assert.Equal(t, []string{"localhost:9092"}, cfg.Kafka.Brokers)
	assert.Equal(t, "permissions.tenant-service", cfg.Kafka.Topic)
	assert.Equal(t, "localhost:9091", cfg.AuthorizationService.GRPCAddress)
	assert.Equal(t, 5*time.Second, cfg.AuthorizationService.GRPCTimeout)
	assert.Equal(t, 5, cfg.AuthorizationService.GRPCWorkers)
	assert.True(t, cfg.AuthorizationService.TLSEnabled)
	assert.Equal(t, []string{"openid", "tenant-service"}, cfg.AuthorizationService.TokenScopes)
}
