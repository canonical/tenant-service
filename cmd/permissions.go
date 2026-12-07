// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"fmt"

	"github.com/kelseyhightower/envconfig"
	"github.com/spf13/cobra"

	"github.com/canonical/tenant-service/internal/config"
	"github.com/canonical/tenant-service/internal/db"
	"github.com/canonical/tenant-service/internal/logging"
	"github.com/canonical/tenant-service/internal/monitoring"
	"github.com/canonical/tenant-service/internal/permissions"
	"github.com/canonical/tenant-service/internal/storage"
	"github.com/canonical/tenant-service/internal/tracing"
	"github.com/canonical/tenant-service/pkg/tenant"
)

var permissionsCmd = &cobra.Command{
	Use:   "permissions",
	Short: "Manage the permissions that the service publishes",
}

var backfillCmd = &cobra.Command{
	Use:   "backfill",
	Short: "Send again the permissions that the database gives",
	Long: `Send again, tenant by tenant, the permissions that the database gives: can_delete
of the platform admins on every tenant, can_view of every member and can_delete of
the owner of a personal tenant. It reads the settings of the service, needs
PERMISSIONS_PUBLISHING_MODE=standalone, and cannot restore the can_delete of the user
who created a tenant.
Run it while no membership changes: a user removed while it runs can keep can_view.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return backfill(cmd)
	},
}

func init() {
	permissionsCmd.AddCommand(backfillCmd)
	rootCmd.AddCommand(permissionsCmd)
}

func backfill(cmd *cobra.Command) error {
	specs := new(config.EnvSpec)
	if err := envconfig.Process("", specs); err != nil {
		return fmt.Errorf("issues with environment sourcing: %w", err)
	}

	logger := logging.NewLogger(specs.LogLevel)
	defer logger.Sync()
	monitor := monitoring.NewNoopMonitor("tenant-service", logger)
	tracer := tracing.NewNoopTracer()

	sender, err := permissions.NewSender(specs.PermissionsConfig(), logger, monitor)
	if err != nil {
		return err
	}
	defer sender.Close()

	dbClient, err := db.NewDBClient(db.Config{DSN: specs.DSN, MaxConns: 1, MinConns: 0}, tracer, monitor, logger)
	if err != nil {
		return fmt.Errorf("failed to create database client: %w", err)
	}
	defer dbClient.Close()

	tenants, ops, err := tenant.BackfillPermissions(cmd.Context(), storage.NewStorage(dbClient, tracer, monitor, logger), sender)
	fmt.Fprintf(cmd.OutOrStdout(), "Sent %d operations for %d tenants\n", ops, tenants)
	return err
}
