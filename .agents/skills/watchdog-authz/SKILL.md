---
name: watchdog-authz
description: >-
  Run a focused read-only Authorization Watchdog audit on Tenant Service
  changes. Use when auditing `pkg/tenant/`, `pkg/webhooks/`, `internal/authorization/`, `internal/openfga/`, `internal/permissions/`.
---

# Tenant Service — Authorization Watchdog Skill

1. Load the canonical audit checklist from [watchdog-authz.md](../../agents/watchdog-authz.md) and `.omp/WATCHDOG.md`.
2. Inspect the current diff (`git diff` / `git diff origin/main...HEAD`) across `pkg/tenant/`, `pkg/webhooks/`, `internal/authorization/`, `internal/openfga/`, `internal/permissions/`.
3. Either run the audit via `invoke_subagent` with `TypeName: "watchdog-authz"` (read-only, `Model: "pro"`), or via `swarm` pinned to `gemini-4-carbon-high` when a swarm is active.
4. Return findings grouped by `blocker` / `concern` / `nit` anchored to exact `file:symbol` paths, or `CLEAN` when compliant.
