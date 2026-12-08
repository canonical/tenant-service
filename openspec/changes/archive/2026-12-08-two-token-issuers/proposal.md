## Why

Behind the gateway, the Authorization Service exchanges the credential of the caller at STS and forwards the STS token to the HTTP API. Other services call the gRPC API directly with a client-credentials token of the OAuth2 server. The service verified the tokens of one issuer only, so it rejected one of these callers.

## What Changes

- A new setting, `AUTHENTICATION_HTTP_JWKS_URL`: the key set of the HTTP API. When it is the key set of STS, each API has one issuer.
- The HTTP API accepts only the tokens that the keys at this URL signed. It does not check the issuer, the allowed subjects or the required scope: the gateway authorized the request, and the STS token of a user has no scope.
- The service does not start when the key set URL is not an `http` or `https` URL with a host and without credentials.
- The gRPC API accepts only the tokens of `AUTHENTICATION_ISSUER`, with its checks. The gateway routes HTTP only.
- The gateway sends `GET /api/v0/me/tenants` through external authorization, as the other authenticated routes. The Authorization Service has a rule for the route. Before, the route skipped external authorization, and the caller's own credential reached the service.

## Non-goals

- A check of the issuer on the HTTP API. The platform publishes only the STS key set.
- The tokens of the two issuers on one API.
- Authorization in the service. The Authorization Service does it at the gateway, so only the gateway must send API requests to the HTTP port.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authorization-federation`: the verification of bearer tokens, and the route of the caller's own tenants.

## Impact

`pkg/authentication`, `internal/config`, `cmd` and `k8s/istio.yaml`. No API change and no migration. Without the new setting, the service does not change.
