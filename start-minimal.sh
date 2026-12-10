#!/bin/bash

# Runs the service with its core dependencies only: Postgres, Kratos, and a
# static key set to verify tokens. dev-token.sh signs tokens with its key.

set -e

SCRIPT_DIR=$( cd -- "$( dirname -- "${BASH_SOURCE[0]}" )" &> /dev/null && pwd )
COMPOSE=(docker compose -f "$SCRIPT_DIR/docker-compose.dev.yml" --profile minimal)
KEYS_DIR="$SCRIPT_DIR/docker/jwks"

cleanup () {
  "${COMPOSE[@]}" down -v > /dev/null 2>&1 || true
  exit
}

trap "cleanup" INT EXIT

# step CLI, from its image when it is not installed
step_cli () {
  if command -v step > /dev/null; then
    step "$@"
  else
    docker run --rm -i --user "$(id -u):$(id -g)" -e HOME=/tmp -v "$KEYS_DIR:$KEYS_DIR" smallstep/step-cli step "$@"
  fi
}

if [ ! -f "$KEYS_DIR/private.json" ]; then
  echo "Creating the development key pair in $KEYS_DIR..."
  rm -f "$KEYS_DIR/public.json" "$KEYS_DIR/jwks.json"
  step_cli crypto jwk create "$KEYS_DIR/public.json" "$KEYS_DIR/private.json" \
    --kty EC --crv P-256 --no-password --insecure
  step_cli crypto jwk keyset add "$KEYS_DIR/jwks.json" < "$KEYS_DIR/public.json"
  chmod 644 "$KEYS_DIR/jwks.json"
fi

# Start build in background
make build &
BUILD_PID=$!

echo "Starting Postgres, Kratos and the key set..."
"${COMPOSE[@]}" up -d --wait postgres kratos jwks 2>&1 | grep -E "(Creating|Starting|Waiting|Healthy|Error|error)" || true

echo "Waiting for Kratos..."
for _ in $(seq 1 60); do
  curl -sf http://127.0.0.1:4434/admin/health/ready > /dev/null && break
  sleep 1
done
curl -sf http://127.0.0.1:4434/admin/health/ready > /dev/null || { echo "Kratos is not ready"; exit 1; }

export PORT="8000"
export GRPC_PORT="50051"
export TRACING_ENABLED="false"
export LOG_LEVEL="debug"
export KRATOS_ADMIN_URL="http://127.0.0.1:4434"
export AUTHENTICATION_ENABLED="true"
export AUTHENTICATION_ISSUER="http://localhost:8090"
export AUTHENTICATION_JWKS_URL="http://localhost:8090/jwks.json"
export PERMISSIONS_PUBLISHING_MODE="noop"
export WEBHOOKS_API_TOKEN="secret_api_key"
export DSN="postgres://tenants:tenants@127.0.0.1:5432/tenants"

echo "Waiting for build to complete..."
wait $BUILD_PID
echo "Build completed."

echo "Running database migrations..."
./app migrate --dsn "$DSN" up

cat <<EOF

===============================================
Minimal stack: Postgres, Kratos and a static key set.
HTTP:         http://localhost:$PORT
gRPC:         localhost:$GRPC_PORT
Kratos:       http://localhost:4433 (public), http://localhost:4434 (admin)
Key set:      $AUTHENTICATION_JWKS_URL
===============================================
Get a token for an address; it is registered through Kratos if it has no
account, and the registration webhook creates its personal tenant:
  TOKEN=\$(make dev-token EMAIL=alice@example.com)

Call the API with it:
  curl http://localhost:$PORT/api/v0/me/tenants -H "Authorization: Bearer \$TOKEN"
===============================================

EOF

./app serve
