# terraform-service

A production-shaped Go REST API built on [Fiber](https://gofiber.io), organised
as ports and adapters. A `User` resource exercises every architectural boundary
end to end, so the structure is demonstrated rather than described, and the
domain layer models the Terraform platform vocabulary it is being built for.

Two direct module requires, and only one module beyond the standard library that
Fiber does not already pull in.

## Overview

The repository answers the questions a service normally postpones: where
configuration is read and validated, how errors become HTTP responses, how a
request is correlated across layers, and how the process shuts down without
dropping traffic. Each answer is implemented once and tested.

What is here:

- HTTP API under `/api/v1`, plus liveness and readiness endpoints.
- A modelled domain: `Organization`, `Project`, `Workspace`, `VariableSet`,
  `Run` and `Module`, each with enforced invariants — including the run status
  lifecycle and self-redacting sensitive variables.
- Environment-based configuration, validated at startup — the process refuses to
  start on a bad value.
- Structured logging with `log/slog`; one access log per request, correlated by
  request id.
- Centralized error mapping with a stable error envelope; internal detail never
  reaches a client.
- Graceful shutdown on SIGINT/SIGTERM.
- Thread-safe in-memory persistence behind a port.
- Tests across every layer, passing under `-race`.
- Multi-stage container build onto a distroless, non-root, shell-less image.

## Architecture

```
cmd/api               entrypoint: config, logger, wiring, signals
   ↓
internal/app          composition root and lifecycle
   ↓
internal/transport    Fiber: router, handlers, middleware, error handler
   ↓
internal/service      use cases; declares the ports it consumes
   ↓
service.UserRepository (port)
   ↓
internal/repository/memory   adapter
   ↓
internal/domain       entities and invariants — depends on nothing
```

Dependencies point inwards. Fiber lives only under
`internal/transport/http/**`; the domain and service layers import neither Fiber
nor `net/http` and carry no JSON tags. The rule is checkable:

```sh
go list -deps ./internal/domain ./internal/service ./internal/repository/... | grep fiber   # prints nothing
```

Full description: [docs/sdd/003-architecture.md](docs/sdd/003-architecture.md).
The reasoning behind each choice: [docs/decisions/](docs/decisions/).

## Requirements

- Go 1.24+
- Make
- Docker (optional, for the container targets)
- golangci-lint (optional; `make lint` falls back to `gofmt` + `go vet`)

## Running locally

```sh
cp .env.example .env     # optional; defaults work as-is
make run
```

The server listens on `http://localhost:8080`.

```sh
curl http://localhost:8080/health
# {"status":"ok"}
```

Text logs are easier to read while developing:

```sh
LOG_FORMAT=text LOG_LEVEL=debug make run
```

## Environment variables

The process reads its environment once, at startup, in `internal/config`.
Invalid values abort the boot and are all reported together.

| Variable | Default | Valid values |
| --- | --- | --- |
| `APP_ENV` | `development` | `development`, `staging`, `production` |
| `HTTP_HOST` | `0.0.0.0` | non-empty |
| `HTTP_PORT` | `8080` | 1–65535 |
| `HTTP_READ_TIMEOUT` | `10s` | positive duration |
| `HTTP_WRITE_TIMEOUT` | `10s` | positive duration |
| `HTTP_IDLE_TIMEOUT` | `60s` | positive duration |
| `HTTP_SHUTDOWN_TIMEOUT` | `15s` | positive duration |
| `HTTP_BODY_LIMIT_BYTES` | `1048576` | positive integer |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_FORMAT` | `json` | `json`, `text` |

`.env` is git-ignored and is not read by the process; the runtime supplies the
environment.

## API endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/health` | Liveness. Never touches a dependency. |
| `GET` | `/ready` | Readiness. Aggregates registered dependency checks. |
| `GET` | `/api/v1/users` | List users. |
| `POST` | `/api/v1/users` | Create a user. |
| `GET` | `/api/v1/users/:id` | Fetch a user. |
| `DELETE` | `/api/v1/users/:id` | Delete a user. |

Full contract, including every error code:
[docs/sdd/004-api-specification.md](docs/sdd/004-api-specification.md).

### Examples

Health and readiness:

```sh
curl -s http://localhost:8080/health
# {"status":"ok"}

curl -s http://localhost:8080/ready
# {"status":"ok"}
```

Create a user:

```sh
curl -s -X POST http://localhost:8080/api/v1/users \
  -H 'Content-Type: application/json' \
  -d '{"name":"Ada Lovelace","email":"ada@example.com"}'
```

```json
{
  "id": "54eb7a11-df77-4f9a-9702-aaadc0b1d620",
  "name": "Ada Lovelace",
  "email": "ada@example.com",
  "created_at": "2026-08-20T01:29:24.570499513Z"
}
```

List, fetch and delete:

```sh
curl -s http://localhost:8080/api/v1/users
# {"users":[{"id":"54eb7a11-…","name":"Ada Lovelace","email":"ada@example.com","created_at":"…"}]}

curl -s http://localhost:8080/api/v1/users/54eb7a11-df77-4f9a-9702-aaadc0b1d620

curl -i -X DELETE http://localhost:8080/api/v1/users/54eb7a11-df77-4f9a-9702-aaadc0b1d620
# HTTP/1.1 204 No Content
```

Errors share one envelope:

```sh
curl -s -X POST http://localhost:8080/api/v1/users \
  -H 'Content-Type: application/json' -d '{"name":"","email":"nope"}'
```

```json
{
  "error": {
    "code": "INVALID_INPUT",
    "message": "invalid input",
    "request_id": "ce71f93e-380e-40bb-89c1-a3fad0246840",
    "details": { "name": "must not be empty" }
  }
}
```

Request ids propagate — supply your own and it comes back:

```sh
curl -s -D- -o /dev/null -H 'X-Request-ID: my-trace-1' http://localhost:8080/health | grep -i x-request-id
# X-Request-Id: my-trace-1
```

## Testing

```sh
make test         # go test -race ./...
make test-cover   # coverage profile plus the total
make check        # fmt + vet + lint + test
```

Tests use the standard `testing` package only — no assertion or mocking library.
They are deterministic, offline, and cover the domain, configuration,
repository, service, HTTP transport (routing, DTOs, error mapping, middleware)
and the shutdown lifecycle.

Strategy: [docs/sdd/006-testing-strategy.md](docs/sdd/006-testing-strategy.md).

## Docker

```sh
make docker-build
make docker-run          # http://localhost:8080
# or
docker compose up --build
```

The runtime image is `gcr.io/distroless/static-debian12:nonroot`: a statically
linked binary and nothing else — no shell, no package manager, no toolchain —
running as uid 65532.

## Project structure

```
cmd/api/main.go                  entrypoint
internal/
  app/                           composition root and lifecycle
  config/                        the only reader of the environment
  domain/                        entities, invariants, sentinel errors
  service/                       use cases and the ports they consume
  repository/memory/             in-memory adapter
  transport/http/
    router.go, errors.go         Fiber app, routes, central error handler
    handler/                     request adaptation and DTOs
    middleware/                  request id, logging, recovery, secure headers
    response/                    wire format and error classification
  observability/                 logger construction and context propagation
docs/
  sdd/                           specifications (001–007)
  decisions/                     architecture decision records
  memory/project-memory.md       current state, for the next session
CLAUDE.md                        standing instructions for AI agents
```

## Design decisions

Recorded as ADRs in [docs/decisions/](docs/decisions/):

| ADR | Decision |
| --- | --- |
| [0001](docs/decisions/0001-use-fiber.md) | Fiber as the HTTP framework, confined to the transport layer. |
| [0002](docs/decisions/0002-explicit-dependency-injection.md) | Explicit dependency injection in one composition root — no container. |
| [0003](docs/decisions/0003-repository-boundary.md) | Repository ports declared by their consumer, not beside the implementation. |
| [0004](docs/decisions/0004-structured-logging.md) | `log/slog` for structured logging, passed explicitly, no global. |
| [0005](docs/decisions/0005-domain-entity-relationships.md) | Entities reference each other by ID; rules about one entity live in that entity. |

Smaller choices worth stating:

- **Interfaces only at real boundaries.** There is no `Logger` or `Config`
  interface; `*slog.Logger` and `config.Config` are concrete and sufficient.
- **Handlers return errors, never format them.** One error handler converts an
  error into a response, so the mapping cannot drift between endpoints.
- **`DELETE` on an unknown id returns 404,** not 204 — a client deleting a stale
  id should learn about it.
- **The list endpoint returns an object,** `{"users":[…]}`, so pagination can be
  added without breaking clients.
- **Email uniqueness is enforced by the repository,** because uniqueness is a
  property of the collection rather than of a single entity.
- **`response.Classify` lives in the `response` package** rather than beside the
  error handler: Fiber runs its `ErrorHandler` above the middleware chain, so
  the logging middleware needs the same mapping to log the status the client
  actually received.

## Documentation

The repository documents itself so a new contributor — or an AI agent — can
resume work without prior context:

- [`CLAUDE.md`](CLAUDE.md) — standing instructions and conventions.
- [`docs/sdd/`](docs/sdd/) — what the system must do, with acceptance criteria
  mapped to the tests that verify them.
- [`docs/decisions/`](docs/decisions/) — why each architectural choice was made.
- [`docs/memory/project-memory.md`](docs/memory/project-memory.md) — the current
  state, known issues and next candidates.

## Not implemented

Deliberately absent, each awaiting a real requirement: authentication, a durable
datastore, update semantics on users, pagination, metrics and tracing, OpenAPI
generation.

The Terraform entities exist in the domain layer only — they have no service,
repository or endpoint yet. `User` is the template for that work; see
[docs/memory/project-memory.md](docs/memory/project-memory.md#next-candidates). The seams for all of them are described in
[docs/sdd/003-architecture.md](docs/sdd/003-architecture.md#extension-points).
