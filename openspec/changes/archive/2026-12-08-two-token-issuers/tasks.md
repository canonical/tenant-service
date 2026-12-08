## 1. Verification

- [x] 1.1 Add the verifier of the tokens of a key set in `pkg/authentication/keyset.go`.
- [x] 1.2 Test it in `pkg/authentication/keyset_test.go`.

## 2. Configuration

- [x] 2.1 Add `AUTHENTICATION_HTTP_JWKS_URL` in `internal/config/specs.go`.
- [x] 2.2 Use the verifier for the HTTP API in `cmd/serve.go`.
- [x] 2.3 Describe the setting in `README.md`.
- [x] 2.4 Send `GET /api/v0/me/tenants` through external authorization in `k8s/istio.yaml`.
- [x] 2.5 Stop the start when the key set URL is not valid, in `cmd/serve.go`.
