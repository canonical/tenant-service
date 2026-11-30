# Coding Agent Instructions — Tenant Service (`AGENTS.md`)

This file tells coding agents (and human contributors) how `canonical/tenant-service` is laid out, how to build and verify a change, and which architectural rules reviewers enforce. Detailed code patterns (constructor order, error wrapping, example service, handler and storage methods) live in [`.github/copilot-instructions.md`](.github/copilot-instructions.md); read both before changing code.

## 1. Repository Layout

| Path | What lives there |
|---|---|
| `main.go` | The process entrypoint. It only calls `cmd.Execute()`. |
| `cmd/` | Cobra commands: `serve`, `migrate`, `version`, `token`, and the `tenant` CLI (`create`, `list`, `update`, `activate`, `deactivate`, `delete`, `users list/invite/provision`) with its gRPC and HTTP clients. `cmd/serve.go` builds every dependency and wires them together. |
| `internal/` | Packages private to this service: `config` (the environment `EnvSpec`), `db` (transactions and the gRPC/HTTP transaction middleware), `storage` (PostgreSQL queries with `Masterminds/squirrel`), `permissions` (permission publishing), `kratos`, `grpcutil`, `logging`, `monitoring`, `tracing`, `types`, `version`. |
| `pkg/` | Feature packages, each with `handlers.go`, `service.go` and `interfaces.go`: `tenant` (the gRPC API), `webhooks` (Kratos and Hydra hooks), `authentication`, `status`, `metrics`, and `web` (the router that mounts them). |
| `migrations/` | Embedded `goose` SQL migrations, run by `go run . migrate up`. |
| `client/` | The generated HTTP client. Do not edit it by hand; regenerate it with `make generate-http-client`. |
| `openspec/` | `specs/` holds the canonical behaviour specs; `changes/` holds proposals, and `changes/archive/` the archived ones. |
| `tests/e2e/` | End-to-end tests, a separate Go module that starts the full stack with Docker Compose (see `tests/e2e/README.md`). |
| `docker/`, `docker-compose.dev.yml`, `k8s/`, `skaffold.yaml`, `rockcraft.yaml` | Local stack, Kubernetes manifests and the OCI image (rock). |

API contracts (protobuf, gRPC stubs, OpenAPI) are owned by [canonical/identity-platform-api](https://github.com/canonical/identity-platform-api). Change them there and bump the dependency here; never add or hand-edit generated contract code in this repository.

## 2. Architectural Rules

### 2.1 Keep `main.go` minimal

- `main.go` contains `package main`, its imports, and a single function, `main()`, which calls `cmd.Execute()`.
- Do not add other functions, types, globals, flags or setup logic to `main.go`. New startup behaviour goes in a command under `cmd/` or in the package that owns it.

### 2.2 Keep `cmd/` as wiring only

- A command parses its flags and configuration, constructs dependencies, injects them, and owns the process lifecycle (start, signal handling, shutdown). That is all.
- Mode parsing, backend selection, retries, queues, auth helpers and other behaviour belong in `internal/` or `pkg/`, behind a constructor or factory that `cmd/` calls. For example, configuration decoding goes in `internal/config`, and choosing an implementation goes in a `New...(cfg, ...)` factory in the package that owns the interface.

### 2.3 Layering and dependency direction

```text
main.go → cmd → pkg/web → pkg/<feature> (handlers → service) → internal/*
```

- Handlers validate requests, call the service, and map results and domain errors to gRPC status codes. Business logic stays in `service.go`, independent of gRPC and HTTP.
- Services reach the database only through `internal/storage`, and run inside the request's transaction from `internal/db`.
- `internal/` packages never import `cmd/` or `pkg/`.
- Every package declares the dependencies it uses as interfaces in its own `interfaces.go`, and receives concrete implementations through its constructor. Only `cmd/` constructs concrete clients.
- Constructors take `tracer`, `monitor`, `logger` as their last three arguments, in that order.

### 2.4 Concurrency and lifecycle

- Tie every goroutine to a `context.Context` or a bounded wait group, and make sure it stops on shutdown.
- Make `Close`/`Stop` methods idempotent and safe to call concurrently (for example with `sync.Once`).
- Do not hold a lock across a blocking wait (a channel send, a timer, network I/O).

### 2.5 OpenSpec

- Follow the workflow in [`CONTRIBUTING.md`](CONTRIBUTING.md): propose → implement → validate → archive. A behaviour change needs a change under `openspec/changes/<change>/` before or with the code.
- Archive a change (the `/archive-spec` command) before the PR merges: the OpenSpec check fails while an active change has unfinished tasks in `tasks.md`, fails `openspec validate --strict`, or is not archived.
- Keep the code matching the design and requirements in `openspec/specs/`. If code and spec disagree, fix one of them in the same PR; the `openspec-detect-drift` skill in `.agents/skills/` helps check this.
- Specs describe behaviour, not coding conventions. Conventions belong in this file and in `.github/copilot-instructions.md`.
- If a change establishes or alters a convention, update this file in the same PR.

## 3. Build, Test and Verify

Run these from the repository root before opening a PR:

```shell
go build ./...                 # or: make build
make vet                       # go vet ./...
make mocks                     # after changing any interfaces.go (go generate ./...)
make test                      # mocks, vet, then go test ./... with coverage
npx @fission-ai/openspec validate <change> --strict   # for each OpenSpec change you add or edit
```

- `make test-e2e` runs the end-to-end suite in `tests/e2e/`. It needs Docker; run it when you change API behaviour, storage, authentication or webhooks.
- `make dev` starts the full local stack (`start.sh`); `make db` applies migrations to it.
- Tests use the standard library `testing` package (no `testify`), table-driven cases, and the `go.uber.org/mock` mocks generated by `make mocks`. Generated `mock_*.go` files are not committed.

## 4. Conventions

- Start every Go file with:

  ```go
  // Copyright 2026 Canonical Ltd.
  // SPDX-License-Identifier: AGPL-3.0-only
  ```

- Name receivers explicitly (`s *Service`, `h *Handler`), never `this` or `self`.
- Pass `context.Context` as the first parameter of every function that does I/O.
- Wrap errors with `%w` only when a caller needs to inspect them; use `%v` for internal details. Sentinel errors live in the package's `errors.go`.
- Commit messages and PR titles follow [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`, `chore:`), which release-please uses to build `CHANGELOG.md`. See [`CONTRIBUTING.md`](CONTRIBUTING.md) for the `pre-commit` setup.
