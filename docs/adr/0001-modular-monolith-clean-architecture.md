# ADR 0001: Modular monolith with Clean Architecture

- Status: Accepted
- Date: 2026-12-14

## Context

The platform must grow to many business capabilities (catalog, orders,
payments and more) across multiple markets. The team and traffic are still
small. Microservices would add network, deployment and data-consistency
costs before any capability needs independent scaling or ownership.

## Decision

- Build a single deployable Go service (`cmd/api`), organized internally by
  Clean Architecture layers: domain ← application ← delivery, with
  infrastructure implementing interfaces declared by the inner layers.
- Use only the standard library `net/http` router (Go 1.22+ method and path
  patterns) and `log/slog`. No web framework.
- Use PostgreSQL through `pgx/v5` with plain parameterized SQL. No ORM, so
  queries stay explicit and reviewable.

## Consequences

- Business rules are testable without HTTP or a database (see
  `internal/application/usecases` tests).
- A capability can be extracted into its own service later by replacing its
  repository or interface implementations, without rewriting its use cases.
- Module boundaries are enforced by convention and code review, not by
  process isolation, so reviewers must reject cross-module database access.
