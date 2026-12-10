CGO_ENABLED?=0
GOOS?=linux
GO_BIN?=app
GO?=go
GOFLAGS?=-ldflags=-w -ldflags=-s -a -buildvcs
MICROK8S_REGISTRY_FLAG?=SKAFFOLD_DEFAULT_REPO=localhost:32000
SKAFFOLD?=skaffold
CONFIGMAP?=deployments/kubectl/configMap.yaml
DSN?=postgresql://tenants:tenants@localhost:5432/tenants?sslmode=disable
OPENAPI_SPEC_URL?=https://raw.githubusercontent.com/canonical/identity-platform-api/main/openapi/openapi.yaml
.EXPORT_ALL_VARIABLES:

# Go related
mocks: vendor
	$(GO) install go.uber.org/mock/mockgen@v0.3.0
	# generate gomocks
	$(GO) generate ./...
.PHONY: mocks

test: mocks vet
	$(GO) test ./... -cover -coverprofile coverage_source.out
	# this will be cached, just needed to the test.json
	$(GO) test ./... -cover -coverprofile coverage_source.out -json > test_source.json
	cat coverage_source.out | grep -v "mock_*" | tee coverage.out
	cat test_source.json | grep -v "mock_*" | tee test.json
.PHONY: test

test-unit: mocks vet
	$(GO) test ./... -short
.PHONY: test-unit

test-e2e:
	cd tests/e2e && $(GO) test -v .
.PHONY: test-e2e

vet:
	$(GO) vet ./...
.PHONY: vet

vendor:
	$(GO) mod vendor
.PHONY: vendor

govulncheck: vendor
	$(GO) install golang.org/x/vuln/cmd/govulncheck@latest
	PATH="$$($(GO) env GOPATH)/bin:$$PATH" govulncheck ./...
.PHONY: govulncheck

generate-http-client:
	@mkdir -p openapi
	curl -fsSL "$(OPENAPI_SPEC_URL)" -o openapi/openapi.yaml
	oapi-codegen -include-tags TenantService -generate types,client -package httpclient -o client/http/client.gen.go openapi/openapi.yaml
.PHONY: generate-http-client

build:
	$(GO) build -o $(GO_BIN) ./
.PHONY: build

# Development
dev:
	./start.sh
.PHONY: dev

dev-minimal:
	./start-minimal.sh
.PHONY: dev-minimal

dev-token:
	@./dev-token.sh
.PHONY: dev-token

dev-k8s:
	$(MICROK8S_REGISTRY_FLAG) $(SKAFFOLD) run --port-forward
.PHONY: dev-k8s

clean-k8s:
	$(SKAFFOLD) delete
.PHONY: clean-k8s

# Database migrations
db-status:
	$(GO) run . migrate --dsn $(DSN) status
.PHONY: db-status

db:
	$(GO) run . migrate --dsn $(DSN) up
.PHONY: db

db-down:
	$(GO) run . migrate --dsn $(DSN) down
.PHONY: db-down


