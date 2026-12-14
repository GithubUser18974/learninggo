# Architecture

The backend is a **modular monolith** following Clean Architecture
(see [ADR 0001](adr/0001-modular-monolith-clean-architecture.md)).

## Layers and dependency direction

```text
delivery (HTTP)  ──►  application (use cases)  ──►  domain
infrastructure   ──►  implements application/domain interfaces
cmd/api          ──►  wires everything together
```

| Layer | Package | Responsibility |
|---|---|---|
| Entry point | `cmd/api` | Load config, build dependencies, run the server, graceful shutdown. No logic. |
| Domain | `internal/domain/...` | Entities (`Customer`), value objects (`Email`, `Password`, `FullName`, `CountryCode`, `LanguageTag`), enums, business errors, repository contracts. Imports no infrastructure. |
| Application | `internal/application/...` | Use cases (`RegisterCustomer`), DTOs, and the interfaces they need (`PasswordHasher`, `IDGenerator`, `Clock`). |
| Infrastructure | `internal/infrastructure/...` | PostgreSQL repository (`database/postgres`), Argon2id hasher (`security`), UUIDv7 and UTC clock (`system`). |
| Delivery | `internal/delivery/http/...` | Router, middleware, handlers, request decoding, response envelopes. Handlers only translate HTTP to use-case calls. |
| Shared | `internal/shared/logger` | `log/slog` JSON logger and context helpers. |

`internal/infrastructure/security` and `internal/infrastructure/system` are
not in the template layout. They hold implementations that are neither
database, cache, messaging, storage, payment, email nor external APIs.

## Registration request flow

```text
POST /api/v1/auth/register
  RequestID → AccessLog → Recover → SecurityHeaders      (all routes)
  → IPRateLimiter                                         (register only)
  → AuthHandler.Register
       DecodeJSON: content type, 8 KiB cap, unknown fields rejected
  → usecases.RegisterCustomer.Execute
       1. build value objects, collecting every violation      → 422
       2. Argon2id hash (bounded concurrency)                   → 503 if saturated past deadline
       3. CustomerRepository.Create (unique constraint)         → 409 on duplicate email
       4. audit log "customer.registered" (ID + country only)
  ← 201 {"data": Customer}
```

## Cross-cutting decisions

- **Errors**: domain errors are transport-agnostic. The handler maps them to
  stable API codes. Internal errors are logged with the request ID and
  returned as a generic `INTERNAL_ERROR`.
- **Logging**: JSON via `log/slog`. Every line inside a request carries
  `request_id`. Passwords, hashes, emails and names are never logged.
- **Timeouts**: the HTTP server has read, header, write and idle timeouts,
  each DB query is bounded by `DB_QUERY_TIMEOUT`, and the readiness probe has
  a 2s limit.
- **Shutdown**: on SIGINT/SIGTERM the server stops accepting connections,
  drains in-flight requests up to `HTTP_SHUTDOWN_TIMEOUT`, then closes the
  rate limiter and the DB pool.
