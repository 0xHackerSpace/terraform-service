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
- The Terraform platform served end to end: `Organization`, `Project`,
  `Workspace`, `VariableSet`, `Run` and `Module`, each with enforced invariants,
  a use case, a repository adapter and REST endpoints.
- Referential integrity in the use case layer: no child under a missing parent,
  no deletion that orphans children.
- Sensitive variable values that are write-only — omitted from every response.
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
| `GET`/`POST` | `/api/v1/users` | List / create users. |
| `GET`/`DELETE` | `/api/v1/users/:id` | Fetch / delete a user. |
| `GET`/`POST` | `/api/v1/organizations` | List / create organizations. |
| `GET`/`DELETE` | `/api/v1/organizations/:organization_id` | Fetch / delete an organization. |
| `GET`/`POST` | `/api/v1/organizations/:organization_id/projects` | List / create projects. |
| `GET`/`POST` | `/api/v1/organizations/:organization_id/variable-sets` | List / create variable sets. |
| `GET`/`POST` | `/api/v1/organizations/:organization_id/modules` | List / register modules. |
| `GET`/`DELETE` | `/api/v1/projects/:project_id` | Fetch / delete a project. |
| `GET`/`POST` | `/api/v1/projects/:project_id/workspaces` | List / create workspaces. |
| `GET`/`DELETE` | `/api/v1/workspaces/:workspace_id` | Fetch / delete a workspace. |
| `GET`/`POST` | `/api/v1/workspaces/:workspace_id/runs` | List / queue runs. |
| `GET` | `/api/v1/runs/:run_id` | Fetch a run. |
| `POST` | `/api/v1/runs/:run_id/transition` | Advance a run's status. |
| `GET`/`DELETE` | `/api/v1/variable-sets/:variable_set_id` | Fetch / delete a variable set. |
| `GET`/`DELETE` | `/api/v1/modules/:module_id` | Fetch / delete a module. |
| `POST` | `/api/v1/modules/:module_id/versions` | Publish a module version. |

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

Build the entity chain — a workspace inherits its organization from the project,
and a run inherits `auto_apply` from the workspace:

```sh
ORG=$(curl -s -X POST localhost:8080/api/v1/organizations \
  -H 'Content-Type: application/json' \
  -d '{"name":"acme-corp","email":"ops@acme.com"}' | jq -r .id)

PRJ=$(curl -s -X POST localhost:8080/api/v1/organizations/$ORG/projects \
  -H 'Content-Type: application/json' \
  -d '{"name":"Platform Infra"}' | jq -r .id)

WS=$(curl -s -X POST localhost:8080/api/v1/projects/$PRJ/workspaces \
  -H 'Content-Type: application/json' \
  -d '{"name":"production-network","terraform_version":"v1.9.5","auto_apply":true}' | jq -r .id)

RUN=$(curl -s -X POST localhost:8080/api/v1/workspaces/$WS/runs \
  -H 'Content-Type: application/json' \
  -d '{"message":"from CI","created_by":"usr-1"}' | jq -r .id)

curl -s -X POST localhost:8080/api/v1/runs/$RUN/transition \
  -H 'Content-Type: application/json' -d '{"status":"planning"}'
```

An illegal transition, or deleting a parent that still has children, is a
conflict rather than a bad request:

```sh
curl -s -o /dev/null -w '%{http_code}\n' -X POST \
  localhost:8080/api/v1/runs/$RUN/transition \
  -H 'Content-Type: application/json' -d '{"status":"applied"}'
# 409

curl -s -o /dev/null -w '%{http_code}\n' -X DELETE localhost:8080/api/v1/organizations/$ORG
# 409 — it still has a project
```

A sensitive variable is write-only: the value never comes back.

```sh
curl -s -X POST localhost:8080/api/v1/organizations/$ORG/variable-sets \
  -H 'Content-Type: application/json' -d '{
    "name":"AWS creds","global":true,
    "variables":[{"key":"AWS_SECRET_ACCESS_KEY","value":"shhh","category":"env","sensitive":true}]}'
# {"variables":[{"key":"AWS_SECRET_ACCESS_KEY","category":"env","sensitive":true,"hcl":false}], …}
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
| [0006](docs/decisions/0006-conflict-sentinel.md) | A conflict is its own sentinel, distinct from a uniqueness violation. |
| [0007](docs/decisions/0007-referential-integrity-in-use-cases.md) | Referential integrity in the use case layer, behind function-typed ports. |
| [0008](docs/decisions/0008-immutable-request-strings.md) | Request strings are copied, not borrowed — Fiber's buffer is recycled. |

Smaller choices worth stating:

- **Interfaces only at real boundaries.** There is no `Logger` or `Config`
  interface; `*slog.Logger` and `config.Config` are concrete and sufficient.
- **Handlers return errors, never format them.** One error handler converts an
  error into a response, so the mapping cannot drift between endpoints.
- **`DELETE` on an unknown id returns 404,** not 204 — a client deleting a stale
  id should learn about it.
- **The list endpoint returns an object,** `{"users":[…]}`, so pagination can be
  added without breaking clients.
- **Uniqueness is enforced by the repository,** because it is a property of the
  collection rather than of a single entity — and it is scoped: a workspace name
  is unique within its *organization*, not merely within its project.
- **A child inherits, it is not told.** A workspace's organization comes from
  its project; a run's `auto_apply` from its workspace. Neither is accepted from
  the client, so the two can never disagree.
- **Deletion never cascades.** A parent with children is refused with 409; runs
  record changes to real infrastructure, so the caller walks the tree
  deliberately.
- **Seven adapters share one generic `store[T]`,** which owns the mutex, context
  checks, unique-key index, ordering and copying. Two entities own slices and
  supply a deep copy.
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
datastore, `PUT`/`PATCH` semantics, pagination, metrics and tracing, OpenAPI
generation.

Users are not yet linked to organizations, and deletion does not cascade. See
[docs/memory/project-memory.md](docs/memory/project-memory.md#next-candidates). The seams for all of them are described in
[docs/sdd/003-architecture.md](docs/sdd/003-architecture.md#extension-points).
