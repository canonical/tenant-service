# Tenant Service

The Tenant Service is the multi-tenancy orchestrator for the Identity Platform, providing authorization-aware tenant management.

## Getting Started

To start the development environment, run:

```bash
make dev
```

This command will:
1. Start the necessary dependencies (PostgreSQL, Kratos, Hydra, OpenFGA) using Docker Compose.
2. Build and run the service locally.
3. Start an OIDC client on `http://localhost:4446` to facilitate login flows.

Permission events are disabled by default (`PERMISSIONS_PUBLISHING_MODE=noop`), since they are only consumed by the
authorization service. To publish them locally:

- **`platform` mode (Kafka)**: start the authorization service's dependencies (`make start-deps` in
  `authorization-service`, which provides Kafka on `localhost:9092`) and its listener (`listen --mode platform`,
  which creates the `permissions.tenant-service` topic), then run:

  ```bash
  PERMISSIONS_PUBLISHING_MODE=platform ./start.sh
  ```

- **`standalone` mode (gRPC + OAuth2 client credentials)**: configure `AUTHORIZATION_SERVICE_GRPC_ADDRESS`
  and the Ory Hydra OAuth2 client-credentials variables (`SERVICE_TOKEN_URL`, `SERVICE_CLIENT_ID`,
  `SERVICE_CLIENT_SECRET`, and optionally `SERVICE_TOKEN_SCOPES`) and run with `PERMISSIONS_PUBLISHING_MODE=standalone`.

## Small Development Stack

To run the service with its core dependencies only (for example, to develop a frontend against it), run:

```bash
make dev-small
```

This command will:
1. Create a development key pair in `docker/jwks/` on the first run, with the [step CLI](https://smallstep.com/docs/step-cli/)
   (its Docker image when `step` is not installed).
2. Start PostgreSQL, Kratos and an nginx container that serves the public key set on `http://localhost:8090/jwks.json`,
   from `docker-compose.small.yml`. `make dev` runs the same PostgreSQL and Kratos: `docker-compose.dev.yml` extends
   their services and adds the rest of the stack.
3. Build the service, run the migrations and serve HTTP on `localhost:8000` and gRPC on `localhost:50051`.

Authentication is on: the service verifies the signature, the expiry and the issuer of every token against that key set.
To get a token, run:

```bash
TOKEN=$(make dev-token EMAIL=alice@example.com)
curl http://localhost:8000/api/v0/me/tenants -H "Authorization: Bearer $TOKEN"
```

An address without an account is registered through Kratos first, with the password `tenant-service-dev`, and the
registration webhook creates its personal tenant. The token's subject is the Kratos identity ID, and it expires after
an hour (`TTL` in seconds to change it).

Every RPC works, including invitations, provisioning, members' emails, lookups by email and the sign-in service. Kratos
calls the registration and login webhooks as in `make dev`. The stack has no Login UI or Hydra, so browser flows
(accepting an invitation, signing in) and the token hook need `make dev`; Kratos's API flows work without them.
The database is recreated on each run; the key pair is kept.

## Kubernetes Development

To run the full stack in a MicroK8s cluster using Skaffold:

```bash
make dev-k8s
```

This command will:
1. Build the Rockcraft image locally.
2. Push the image to your configured registry (default `localhost:32000`).
3. Deploy dependencies (Postgres, OpenFGA) and the service to Kubernetes.
4. Run the setup jobs (DB migrations, OpenFGA config).
5. Port-forward the service and dependencies to localhost.

To clean up the Kubernetes resources:

```bash
make clean-k8s
```

## Configuration

The service is configured using environment variables.

| Variable | Description | Default | Required |
| :--- | :--- | :--- | :--- |
| `OTEL_GRPC_ENDPOINT` | OpenTelemetry gRPC Collector Endpoint | | No |
| `OTEL_HTTP_ENDPOINT` | OpenTelemetry HTTP Collector Endpoint | | No |
| `TRACING_ENABLED` | Enable OpenTelemetry Tracing | `true` | No |
| `KRATOS_ADMIN_URL` | Ory Kratos Admin API URL | | Yes |
| `INVITATION_LIFETIME` | Duration an invitation remains valid; must be positive | `24h` | No |
| `LOG_LEVEL` | Logging Level; admin-action records are written at `info` | `error` | No |
| `DEBUG` | Enable Debug Mode | `false` | No |
| `PORT` | HTTP Server Port | `8080` | No |
| `GRPC_PORT` | gRPC Server Port | `50051` | No |
| `WEBHOOKS_API_TOKEN` | API token required to protect webhook endpoints | | No |
| `DSN` | PostgreSQL Connection String | | Yes |
| `DB_MAX_CONNS` | Maximum open DB connections | `25` | No |
| `DB_MIN_CONNS` | Minimum open DB connections | `2` | No |
| `DB_MAX_CONN_LIFETIME` | Maximum amount of time a connection may be reused | `1h` | No |
| `DB_MAX_CONN_IDLE_TIME` | Maximum amount of time a connection may be idle | `30m` | No |
| `PERMISSIONS_PUBLISHING_MODE` | Permission event publishing mode (`noop`, `platform`, `standalone`) | `noop` | No |
| `KAFKA_BROKERS` | Comma-separated Kafka broker addresses | | If `platform` mode |
| `KAFKA_PERMISSIONS_TOPIC` | Topic for permission events | `permissions.tenant-service` | No |
| `AUTHORIZATION_SERVICE_GRPC_ADDRESS` | Authorization Service gRPC listener address (`host:port`) | | If `standalone` mode |
| `AUTHORIZATION_SERVICE_GRPC_TIMEOUT` | Per-RPC timeout for `IngestPermissionUpdate` calls | `5s` | No |
| `AUTHORIZATION_SERVICE_GRPC_WORKERS` | Number of worker goroutines for `standalone` gRPC publishing | `5` | No |
| `AUTHORIZATION_SERVICE_TLS_ENABLED` | Enable TLS for outgoing Authorization Service gRPC connections (disabling sends OAuth2 bearer tokens in plaintext; use only for local dev or mesh-terminated traffic) | `false` | No |
| `SERVICE_TOKEN_URL` | OAuth2 token endpoint URL for client-credentials authentication | | If `standalone` mode |
| `SERVICE_CLIENT_ID` | OAuth2 client ID for `standalone` mode gRPC authentication | | If `standalone` mode |
| `SERVICE_CLIENT_SECRET` | OAuth2 client secret for `standalone` mode gRPC authentication | | If `standalone` mode |
| `SERVICE_TOKEN_SCOPES` | Comma- or whitespace-separated OAuth2 scopes requested for token exchange | | No |
| `AUTHENTICATION_ENABLED` | Enable JWT Authentication | `true` | No |
| `AUTHENTICATION_ISSUER` | OIDC Issuer URL | | No |
| `AUTHENTICATION_JWKS_URL` | Manual JWKS URL (optional) | | No |
| `AUTHENTICATION_HTTP_JWKS_URL` | JWKS URL for the HTTP API, for example of the Secure Token Service behind the gateway. When set and authentication is enabled, the HTTP API accepts only the tokens that these keys signed, without a check of the issuer, the allowed subjects or the required scope, also from the CLI's `--http-endpoint`; the gRPC API keeps the tokens of `AUTHENTICATION_ISSUER` | | No |
| `AUTHENTICATION_ALLOWED_SUBJECTS` | Comma-separated allowed subjects | | No |
| `AUTHENTICATION_REQUIRED_SCOPE` | Required scope claim | | No |

## Authentication

The service supports JWT-based authentication using OIDC. By default, it is enabled.

With `AUTHENTICATION_HTTP_JWKS_URL`, the HTTP API does not check the issuer, the allowed subjects or the
required scope: the gateway authorizes each request. Only the gateway must send API requests to the HTTP
port (`PORT`), which also serves the webhooks of Kratos and Hydra, the health checks and the metrics.
`AUTHENTICATION_ISSUER` is still required when authentication is enabled, also if only the HTTP API is
used. With `AUTHENTICATION_ENABLED=false`, `AUTHENTICATION_HTTP_JWKS_URL` has no effect.

### Generating Tokens for Development

To generate a token for local development using the Client Credentials flow:

```bash
# Using explicit token URL
./app token --client-id <id> --client-secret <secret> --token-url <url>

# Using OIDC discovery (issuer URL)
./app token --client-id <id> --client-secret <secret> --issuer-url <url>
```
To use the CLI with authentication:
```bash
./app tenant list --token <jwt-token>
```

## Workflows

The Tenant Service supports several key workflows for managing tenants and users, as defined in ID054.

### 1. Self-Service Registration

This flow ensures that every new user is automatically assigned a Tenant, eliminating "orphaned" identities.

**How to run:**
1. Ensure the dev environment is running (`make dev`).
2. Visit `http://localhost:4446` in your browser.
3. Click the link to start the login flow.
4. You will be redirected to the Login UI. Click **"Sign Up"**.
5. Create a new account.
6. Upon success, you will be redirected back to the callback URL, where you can inspect the ID Token. The token should contain a `tenant_id` claim, indicating a tenant was auto-created.

### 2. User Invitation

Allows tenant owners to invite other users to their tenant.

**How to run:**
Use the CLI to simulate an invite. You need the Tenant ID from the previous step (or list them).

```bash
# List tenants to find your Tenant ID
./app tenant list

# Invite a user (email) to the tenant
./app tenant users invite <tenant-id> <email>
# Example: ./app tenant users invite <uuid> bob@example.com
# Status "invited": a new address gets an account, a recovery link and code, the membership and can_view.
# Status "pending": an existing account, or a new address at a tenant that requires company sign-in,
# becomes a member (and is granted can_view) when the user signs in to the tenant; the invitation
# expires after INVITATION_LIFETIME.
# An invited member gets can_view only; no operation makes a member a tenant admin.
```

### 3. Enterprise Onboarding

Manual provisioning flow for enterprise customers.

**How to run (Admin CLI):**

```bash
# 1. Create a new Tenant; without --skip-membership, a user's token makes the user its member and
# admin (a client's token, whose client_id is its sub, makes no member)
./app tenant create --skip-membership "Acme Corp"
# Output: Tenant created: Acme Corp (ID: <uuid>)

# 2. Provision the first member of the Tenant (granted can_view)
./app tenant users provision <uuid> alice@acme.com
# No operation makes the member a tenant admin: platform admins manage the tenant. For a tenant
# admin, a user of the customer creates the tenant instead, and becomes its admin.
```

### 4. Tenant-Aware Login

Injects the tenant context into the login session.

**How to run:**
1. Visit `http://localhost:4446` to start a new login flow.
2. Log in with a user who belongs to multiple tenants (or created via Enterprise Onboarding).
3. The UI should prompt you to **select a tenant**.
4. After selection, the final ID Token issued will contain the specific `tenant_id` you selected.

### 5. Tenant Switching

Allows users to switch between tenants they belong to.

**How to run:**
1. In the "app" (simulated by `localhost:4446`), click "Log Out" (or clear cookies).
2. Start a new login flow (`http://localhost:4446`).
3. Log in again with the same user.
4. Select a *different* tenant from the selection screen.
5. The new token will reflect the switched tenant.

## E2E Tests

The E2E tests are located in `tests/e2e` and designed to run in isolation with full authentication enabled.

The tests cover both HTTP/REST and gRPC interfaces:
- **HTTP tests** (`e2e_test.go`): Test the REST API via the gRPC-gateway
- **gRPC tests** (`grpc_test.go`): Test the native gRPC interface directly

To run the E2E tests:

```bash
cd tests/e2e
go mod tidy
go test -v .
```

This will:
1. Spin up the full Docker Compose stack (Postgres, OpenFGA, Kratos, Hydra).
2. Build the `tenant-service` binary from the source.
3. Create an OAuth2 client in Hydra for authentication.
4. Run lifecycle tests with JWT authentication enabled.

### Running Against Existing Deployment

If you already have a running deployment (e.g., via `make dev`), you can run tests without setting up the environment:

**Option A: Using a JWT Token**
```bash
E2E_USE_EXISTING_DEPLOYMENT=true \
HTTP_BASE_URL=http://localhost:8000 \
JWT_TOKEN=<your-jwt-token> \
make test-e2e
```

**Option B: Using Client Credentials (exchanges for token automatically)**
```bash
E2E_USE_EXISTING_DEPLOYMENT=true \
CLIENT_ID=<client-id> \
CLIENT_SECRET=<client-secret> \
make test-e2e
```
