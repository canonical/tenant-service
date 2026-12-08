// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"buf.build/go/protovalidate"
	v0 "github.com/canonical/identity-platform-api/v0/tenant"
	"github.com/canonical/tenant-service/internal/config"
	"github.com/canonical/tenant-service/internal/db"
	"github.com/canonical/tenant-service/internal/grpcutil"
	"github.com/canonical/tenant-service/internal/kratos"
	"github.com/canonical/tenant-service/internal/logging"
	"github.com/canonical/tenant-service/internal/monitoring"
	"github.com/canonical/tenant-service/internal/monitoring/prometheus"
	"github.com/canonical/tenant-service/internal/permissions"
	"github.com/canonical/tenant-service/internal/storage"
	"github.com/canonical/tenant-service/internal/tracing"
	"github.com/canonical/tenant-service/pkg/authentication"
	"github.com/canonical/tenant-service/pkg/tenant"
	"github.com/canonical/tenant-service/pkg/web"
	grpc_prometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"github.com/kelseyhightower/envconfig"
	"github.com/spf13/cobra"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "serve starts the web server",
	Long:  `Launch the web application, list of environment variables is available in the readme`,
	Run: func(cmd *cobra.Command, args []string) {
		main()
	},
}

func init() {
	rootCmd.AddCommand(serveCmd)
}

func serve() error {
	specs := new(config.EnvSpec)
	if err := envconfig.Process("", specs); err != nil {
		panic(fmt.Errorf("issues with environment sourcing: %s", err))
	}
	if specs.InvitationLifetime <= 0 {
		return fmt.Errorf("invitation lifetime must be positive, got %s", specs.InvitationLifetime)
	}

	logger := logging.NewLogger(specs.LogLevel)
	logger.Debugf("env vars: port=%d, grpc_port=%d, log_level=%s, debug=%v, tracing_enabled=%v, permissions_publishing_mode=%s, authentication_enabled=%v",
		specs.Port, specs.GRPCPort, specs.LogLevel, specs.Debug, specs.TracingEnabled, specs.PermissionsPublishingMode, specs.AuthenticationEnabled)
	defer logger.Sync()

	monitor := prometheus.NewMonitor("tenant-service", logger)
	tracer := tracing.NewTracer(tracing.NewConfig(specs.TracingEnabled, specs.OtelGRPCEndpoint, specs.OtelHTTPEndpoint, logger))
	defer func() {
		flushCtx, cancelFlush := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancelFlush()
		if err := tracer.Shutdown(flushCtx); err != nil {
			logger.Errorf("failed to export the last spans: %v", err)
		}
	}()

	dbConfig := db.Config{
		DSN:             specs.DSN,
		MaxConns:        specs.DBMaxConns,
		MinConns:        specs.DBMinConns,
		MaxConnLifetime: specs.DBMaxConnLifetime,
		MaxConnIdleTime: specs.DBMaxConnIdleTime,
		TracingEnabled:  specs.TracingEnabled,
	}
	dbClient, err := db.NewDBClient(dbConfig, tracer, monitor, logger)
	if err != nil {
		return fmt.Errorf("failed to create database client: %v", err)
	}
	defer dbClient.Close()
	s := storage.NewStorage(dbClient, tracer, monitor, logger)

	publisher, err := permissions.NewPublisher(specs.PermissionsConfig(), logger, monitor)
	if err != nil {
		return err
	}
	defer func() {
		if err := publisher.Close(); err != nil {
			logger.Warnw("failed to close permissions publisher", "error", err)
		}
	}()

	var jwtVerifier authentication.TokenVerifierInterface
	if specs.AuthenticationEnabled {
		// Parse allowed subjects from comma-separated string
		var allowedSubjects []string
		if specs.AuthenticationAllowedSubjects != "" {
			subjects := strings.Split(specs.AuthenticationAllowedSubjects, ",")
			for _, s := range subjects {
				trimmed := strings.TrimSpace(s)
				if trimmed != "" {
					allowedSubjects = append(allowedSubjects, trimmed)
				}
			}
		}

		var err error
		jwtVerifier, err = authentication.NewJWTAuthenticator(
			context.Background(),
			specs.AuthenticationIssuer,
			specs.AuthenticationJwksURL,
			allowedSubjects,
			specs.AuthenticationRequiredScope,
			tracer,
			monitor,
			logger,
		)
		if err != nil {
			return fmt.Errorf("failed to setup JWT authenticator: %v", err)
		}
	} else {
		logger.Warn("WARNING: JWT authentication is DISABLED — this should only be used in development/debug mode")
		jwtVerifier = authentication.NewNoopVerifier()
	}

	kratosClient := kratos.NewClient(
		specs.KratosAdminURL,
		tracer,
		monitor,
		logger,
	)

	tenantService := tenant.NewService(
		s,
		publisher,
		kratosClient,
		specs.InvitationLifetime,
		tracer,
		monitor,
		logger,
	)

	authMiddleware := authentication.NewMiddleware(jwtVerifier, tracer, monitor, logger)

	// The HTTP API is behind the gateway, which forwards the Secure Token Service's tokens.
	httpVerifier, err := buildHTTPVerifier(specs, jwtVerifier, tracer, monitor, logger)
	if err != nil {
		return err
	}
	httpAuthMiddleware := authentication.NewMiddleware(httpVerifier, tracer, monitor, logger)

	validator, err := protovalidate.New()
	if err != nil {
		return fmt.Errorf("failed to create request validator: %w", err)
	}

	tenantHandler := tenant.NewHandler(tenantService, validator, tracer, monitor, logger)
	signInHandler := tenant.NewSignInHandler(tenantService, validator, tracer, monitor, logger)
	ssoPolicyHandler := tenant.NewSSOPolicyHandler(tenantService, validator, tracer, monitor, logger)

	// Start gRPC server
	lis, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%v", specs.GRPCPort))
	if err != nil {
		logger.Fatalf("failed to listen on grpc port: %v", err)
	}

	readOnlyMethods, err := grpcReadOnlyMethods()
	if err != nil {
		logger.Fatalf("failed to resolve read-only gRPC methods: %v", err)
	}

	grpc_prometheus.EnableHandlingTimeHistogram()

	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(
			logging.LoggingUnaryInterceptor(logger),
			grpc_prometheus.UnaryServerInterceptor,
			// The login UI calls these before the user has a token, from the internal network.
			authMiddleware.GRPCInterceptorExcluding(
				"/identity.platform.api.tenant.TenantService/LookupTenants",
				v0.TenantSignInService_ListSignInTenants_FullMethodName,
				v0.TenantSignInService_GetSignInContext_FullMethodName,
				v0.TenantSignInService_JoinTenant_FullMethodName,
				v0.TenantSignInService_CreatePersonalTenant_FullMethodName,
			),
			db.TransactionUnaryInterceptor(dbClient, readOnlyMethods, logger),
		),
		grpc.ChainStreamInterceptor(
			logging.LoggingStreamInterceptor(logger),
			grpc_prometheus.StreamServerInterceptor,
			authMiddleware.GRPCStreamInterceptor,
		),
	)
	v0.RegisterTenantServiceServer(grpcServer, tenantHandler)
	v0.RegisterTenantSignInServiceServer(grpcServer, signInHandler)
	v0.RegisterTenantSSOPolicyServiceServer(grpcServer, ssoPolicyHandler)
	grpc_prometheus.Register(grpcServer)

	serveErrCh := make(chan error, 2)

	go func() {
		logger.Infof("Starting gRPC server on port %v", specs.GRPCPort)
		if err := grpcServer.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			serveErrCh <- fmt.Errorf("gRPC server error: %w", err)
		}
	}()

	router := web.NewRouter(
		specs.WebhooksAPIToken,
		tenantHandler,
		httpAuthMiddleware,
		s,
		dbClient,
		tenantService,
		tracer,
		monitor,
		logger,
	)
	logger.Infof("Starting HTTP server on port %v", specs.Port)

	srv := &http.Server{
		Addr:         fmt.Sprintf("0.0.0.0:%v", specs.Port),
		WriteTimeout: time.Second * 60,
		ReadTimeout:  time.Second * 15,
		IdleTimeout:  time.Second * 60,
		Handler:      router,
	}

	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(c)

	go func() {
		logger.Security().SystemStartup()
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErrCh <- fmt.Errorf("server error: %w", err)
		}
	}()

	var serverError error
	select {
	case <-c:
	case err := <-serveErrCh:
		serverError = err
	}

	// Create a deadline to wait for.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	logger.Security().SystemShutdown()

	var shutdownErr error
	var shutdownWg sync.WaitGroup
	shutdownWg.Add(2)

	go func() {
		defer shutdownWg.Done()
		if err := srv.Shutdown(ctx); err != nil {
			shutdownErr = fmt.Errorf("server shutdown error: %w", err)
		}
	}()

	go func() {
		defer shutdownWg.Done()
		grpcStopped := make(chan struct{})
		go func() {
			grpcServer.GracefulStop()
			close(grpcStopped)
		}()
		select {
		case <-grpcStopped:
		case <-ctx.Done():
			logger.Warn("gRPC server graceful stop timed out, forcing stop")
			grpcServer.Stop()
			<-grpcStopped
		}
	}()

	shutdownWg.Wait()
	if serverError == nil {
		serverError = shutdownErr
	}

	return serverError
}

// buildHTTPVerifier returns the verifier of the HTTP API: the one of the gRPC
// API, or the key set of AUTHENTICATION_HTTP_JWKS_URL when it is set.
func buildHTTPVerifier(
	specs *config.EnvSpec,
	grpcVerifier authentication.TokenVerifierInterface,
	tracer tracing.TracingInterface,
	monitor monitoring.MonitorInterface,
	logger logging.LoggerInterface,
) (authentication.TokenVerifierInterface, error) {
	if !specs.AuthenticationEnabled || specs.AuthenticationHTTPJwksURL == "" {
		return grpcVerifier, nil
	}

	if specs.AuthenticationHTTPJwksURL == specs.AuthenticationJwksURL {
		logger.Warn("AUTHENTICATION_HTTP_JWKS_URL is equal to AUTHENTICATION_JWKS_URL: the HTTP API checks no issuer, allowed subjects or required scope of these tokens")
	}

	verifier, err := authentication.NewKeySetVerifier(context.Background(), specs.AuthenticationHTTPJwksURL, tracer, monitor, logger)
	if err != nil {
		return nil, fmt.Errorf("invalid AUTHENTICATION_HTTP_JWKS_URL: %w", err)
	}

	logger.Infof("The HTTP API admits only the tokens of the JWKS URL: %s", specs.AuthenticationHTTPJwksURL)
	return verifier, nil
}

// grpcReadOnlyMethods returns the RPCs that run without a database transaction:
// those mapped to HTTP GET, and the reads that are gRPC only and so have no
// HTTP verb to be recognised by. None of the latter writes, and the two on the
// sign-in path wait on Kratos before or between their reads.
func grpcReadOnlyMethods() (map[string]bool, error) {
	methods, err := grpcutil.ReadOnlyMethods(v0.TenantService_ServiceDesc)
	if err != nil {
		return nil, err
	}
	methods[v0.TenantSignInService_ListSignInTenants_FullMethodName] = true
	methods[v0.TenantSignInService_GetSignInContext_FullMethodName] = true
	methods[v0.TenantSSOPolicyService_GetTenantSSOPolicy_FullMethodName] = true

	return methods, nil
}

func main() {
	if err := serve(); err != nil {
		fmt.Fprintf(os.Stderr, "Fatal error: %v\n", err)
		os.Exit(1)
	}
}
