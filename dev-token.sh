#!/bin/bash

# Prints a token for EMAIL, signed with the development key of start-minimal.sh.
# An address without an account is registered through Kratos first, with
# PASSWORD, so the registration webhook creates its personal tenant.
#
# Usage: TOKEN=$(make dev-token EMAIL=alice@example.com)

set -e

SCRIPT_DIR=$( cd -- "$( dirname -- "${BASH_SOURCE[0]}" )" &> /dev/null && pwd )
KEYS_DIR="$SCRIPT_DIR/docker/jwks"

EMAIL="${EMAIL:?usage: make dev-token EMAIL=<address>}"
PASSWORD="${PASSWORD:-tenant-service-dev}"
TTL="${TTL:-3600}"
KRATOS_PUBLIC_URL="http://127.0.0.1:4433"
KRATOS_ADMIN_URL="http://127.0.0.1:4434"
ISSUER="http://localhost:8090"

# step CLI, from its image when it is not installed
step_cli () {
  if command -v step > /dev/null; then
    step "$@"
  else
    docker run --rm -i --user "$(id -u):$(id -g)" -e HOME=/tmp -v "$KEYS_DIR:$KEYS_DIR" smallstep/step-cli step "$@"
  fi
}

if [ ! -f "$KEYS_DIR/private.json" ]; then
  echo "No development key in $KEYS_DIR: run make dev-minimal first" >&2
  exit 1
fi

IDENTITY_ID=$(curl -sf -G "$KRATOS_ADMIN_URL/admin/identities" --data-urlencode "credentials_identifier=$EMAIL" | yq -p json '.[0].id // ""')

if [ -z "$IDENTITY_ID" ]; then
  FLOW_ID=$(curl -sf "$KRATOS_PUBLIC_URL/self-service/registration/api" | yq -p json '.id')
  RESULT=$(curl -s -X POST "$KRATOS_PUBLIC_URL/self-service/registration?flow=$FLOW_ID" \
    -H 'Content-Type: application/json' \
    -d "{\"method\": \"password\", \"password\": \"$PASSWORD\", \"traits\": {\"email\": \"$EMAIL\"}}")
  IDENTITY_ID=$(echo "$RESULT" | yq -p json '.identity.id // ""')
  if [ -z "$IDENTITY_ID" ]; then
    echo "Failed to register $EMAIL: $RESULT" >&2
    exit 1
  fi
  echo "Registered $EMAIL ($IDENTITY_ID) with password $PASSWORD" >&2
fi

step_cli crypto jwt sign --key "$KEYS_DIR/private.json" \
  --iss "$ISSUER" --aud tenant-service --sub "$IDENTITY_ID" \
  --exp $(( $(date +%s) + TTL ))
