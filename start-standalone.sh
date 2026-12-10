#!/bin/bash

# Runs the service with Postgres only: no Kratos, Hydra or OpenFGA.
# Authentication is off, so the bearer value is the caller's user ID.
# The calls that need Kratos return UNIMPLEMENTED (HTTP 501).

set -e

COMPOSE_FILE=./docker-compose.dev.yml

cleanup () {
  docker compose -f "$COMPOSE_FILE" down -v > /dev/null 2>&1 || true
  exit
}

trap "cleanup" INT EXIT

# Start build in background
make build &
BUILD_PID=$!

echo "Starting Postgres..."
docker compose -f "$COMPOSE_FILE" up --wait --force-recreate -d postgres 2>&1 | grep -E "(Creating|Starting|Waiting|Healthy|Error|error)" || true

export PORT="8000"
export GRPC_PORT="50051"
export TRACING_ENABLED="false"
export LOG_LEVEL="debug"
export AUTHENTICATION_ENABLED="false"
export PERMISSIONS_PUBLISHING_MODE="noop"
export WEBHOOKS_API_TOKEN="secret_api_key"
export DSN="postgres://tenants:tenants@127.0.0.1:5432/tenants"
unset KRATOS_ADMIN_URL

echo "Waiting for build to complete..."
wait $BUILD_PID
echo "Build completed."

echo "Running database migrations..."
./app migrate --dsn "$DSN" up

USER_ID="00000000-0000-4000-8000-000000000001"

cat <<EOF

===============================================
Standalone mode: Postgres only, no Kratos, Hydra or OpenFGA.
Authentication is off: the bearer value is the caller's user ID.
Invitations, provisioning, email lookups, members' emails and the
sign-in service return UNIMPLEMENTED (HTTP 501).

HTTP: http://localhost:$PORT
gRPC: localhost:$GRPC_PORT
===============================================
Create a user with a personal tenant:
curl -X POST http://localhost:$PORT/api/v0/webhooks/registration \\
  -H "Authorization: $WEBHOOKS_API_TOKEN" \\
  -d '{"identity_id": "$USER_ID", "email": "dev@example.com"}'

Call the API as that user:
curl http://localhost:$PORT/api/v0/me/tenants \\
  -H "Authorization: Bearer $USER_ID"
===============================================

EOF

./app serve
