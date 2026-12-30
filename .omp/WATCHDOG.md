# .omp/WATCHDOG.md
# Shared advisor-only baseline for Tenant Service watchdogs

Review every transcript delta strictly against concrete evidence in the repository. Stay silent when a turn introduces no defect, boundary regression, or governance violation.

## Severity Bar
- `blocker`: Auth or webhook bypass, cross-tenant membership/invitation IDOR, OpenFGA fail-open decision, secret/token leak, direct commit/push to `main`/`master`, or broken OpenSpec schema that will fail CI.
- `concern`: Unindexed hot-path SQL queries, N+1 query loops, table-rewriting/locking DDL migrations, unbounded request contexts (`context.Background()` in a request path), missing gRPC transaction/logging/monitoring interceptors, OpenSpec `< 80%` ASD-STE100 (`AST-100`) compliance, or non-Conventional Commit message.
- `nit`: Minor clarity or idiomatic Go 1.26 cleanup when already touching the surrounding function.

## Cross-Cutting Tenant Service Traps
- Never edit generated protobuf (`*.pb.go`) or `mockgen` files by hand; regenerate via `make mocks` and keep `vendor/` in sync (`make vendor`) when `go.mod` changes.
- Every change affecting externally observable behavior in `pkg/`, `internal/`, `cmd/`, `migrations/`, `rockcraft.yaml`, or `.github/workflows/` must stay aligned with `openspec/specs/`.
- Never log raw bearer tokens, webhook secrets, or credentials.
