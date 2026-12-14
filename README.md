# E-Commerce Backend (Go)

Go backend for a multi-market e-commerce platform. It is a modular monolith
with Clean Architecture on PostgreSQL. See [docs/architecture.md](docs/architecture.md).

**Implemented so far:** customer account registration
(`POST /api/v1/auth/register`) and health probes.

## Quick start (Docker)

```bash
cp .env.example .env              # set POSTGRES_PASSWORD (and DATABASE_URL to match)
docker compose up --build         # postgres → migrations → api on 127.0.0.1:8080
```

Register an account:

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"jane@example.com","password":"correct horse battery","full_name":"Jane Doe","country_code":"EG","language":"ar-EG"}'
```

## Run the API on the host

Start the database and migrations with `docker compose up postgres migrate`.
Then export the variables from `.env` (at least `DATABASE_URL`) and run:

```bash
go run ./cmd/api
```

## API

The OpenAPI 3.1 spec is [api/openapi/openapi.yaml](api/openapi/openapi.yaml).

| Method | Path | Description |
|---|---|---|
| `POST` | `/api/v1/auth/register` | Create a customer account. Returns `201`, or `400/409/413/415/422/429/500/503`. |
| `GET` | `/health/live` | Liveness: the process is up. |
| `GET` | `/health/ready` | Readiness: the database is reachable. |

## Localization

Error messages are returned in English or Arabic, chosen from the
`Accept-Language` header (default English). Codes, fields and `params` are
language-neutral. Catalogs live in
[internal/shared/i18n/locales/](internal/shared/i18n/locales/) and are
embedded into the binary.

```bash
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H 'Content-Type: application/json' -H 'Accept-Language: ar' -d '{}'
```

**Adding a language** (for example French):

1. Copy `en.json` to `fr.json` (the file name must be a BCP 47 tag).
2. Translate every value. Plural messages need the CLDR forms of that
   language (French: `one`, `many`, `other`). See
   [CLDR plural rules](https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html).
3. Run `go test ./...`. The app refuses to start, and the tests fail, if a
   key is missing or a placeholder is unknown.

**Adding an error code or validation rule:** add its key (`error.<CODE>` or
`violation.<field>.<CODE>`) to **every** catalog. The tests in
`internal/delivery/http/responses` fail until you do.

## Configuration

All configuration comes from environment variables. Template: [.env.example](.env.example).

| Variable | Default | Description |
|---|---|---|
| `DATABASE_URL` | **required** | PostgreSQL URL. Secret, never logged. Use `sslmode=verify-full` outside local dev. |
| `APP_ENV` | `development` | `development`, `staging` or `production`. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`. |
| `HTTP_ADDR` | `:8080` | Listen address. |
| `HTTP_READ_HEADER_TIMEOUT` | `5s` | Max time to read request headers. |
| `HTTP_READ_TIMEOUT` | `10s` | Max time to read the whole request. |
| `HTTP_WRITE_TIMEOUT` | `15s` | Max time to write the response. Must exceed `DB_QUERY_TIMEOUT`. |
| `HTTP_IDLE_TIMEOUT` | `60s` | Keep-alive idle timeout. |
| `HTTP_SHUTDOWN_TIMEOUT` | `20s` | Time allowed to drain requests on shutdown. |
| `DB_MAX_CONNS` | `10` | Max pool connections per instance. |
| `DB_CONNECT_TIMEOUT` | `5s` | Connection and startup ping timeout. |
| `DB_QUERY_TIMEOUT` | `3s` | Timeout per query. |
| `REGISTER_RATE_LIMIT_PER_MINUTE` | `5` | Registrations allowed per client IP per minute. |
| `REGISTER_RATE_LIMIT_BURST` | `5` | Burst allowance for the above. |
| `PASSWORD_HASH_CONCURRENCY` | `4` | Max simultaneous Argon2id hashes (64 MiB each). |

Docker Compose additionally reads `POSTGRES_USER`, `POSTGRES_PASSWORD`,
`POSTGRES_DB`, `POSTGRES_PORT` and `API_PORT`.

## Development

```bash
gofmt -w .
go vet ./...
go test ./...                     # unit and HTTP tests, no database needed
make test-race-docker             # race detector (needs cgo; runs in a container)
make test-integration             # throwaway PostgreSQL + migrations + integration tests
make vuln                         # govulncheck
```

## Deployment

- The image is a multi-stage build running as non-root on distroless
  (`Dockerfile`).
- Run migrations (`migrate ... up`) before starting a new application
  version. Migrations must stay backward compatible for rolling deploys.
- Point the liveness probe at `/health/live` and the readiness probe at
  `/health/ready`.
- The process drains in-flight requests on `SIGTERM`.
- Before running behind a reverse proxy or with several instances, read the
  rate-limiting notes in
  [ADR 0002](docs/adr/0002-customer-registration-security.md).

## Documentation

- [Architecture](docs/architecture.md)
- [Database](docs/database.md)
- [ADR 0001: Modular monolith, Clean Architecture](docs/adr/0001-modular-monolith-clean-architecture.md)
- [ADR 0002: Registration security](docs/adr/0002-customer-registration-security.md)
- [ADR 0003: Localized error messages](docs/adr/0003-localized-error-messages.md)
