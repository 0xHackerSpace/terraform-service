# Project Context

Go REST API using Fiber. Ports and adapters, minimal dependencies, standard
library first.

This file is an index and a set of standing instructions. Detail lives in
`docs/`; do not grow this file into a dump.

## Architecture

```
HTTP / Fiber
    ↓
Handlers        internal/transport/http/handler
    ↓
Services        internal/service
    ↓
Repository port service.UserRepository (declared at its consumer)
    ↓
Adapters        internal/repository/memory
```

`internal/app` is the composition root — the only package that knows every
other one. `internal/domain` is the centre and depends on nothing.

**Fiber must never leak into the domain or service layers.**

## Development Principles

- Prefer idiomatic Go over ported OO patterns.
- Keep dependencies minimal; check the standard library first.
- Avoid premature abstractions. No interface without a real boundary.
- Prefer explicit dependency injection over containers or globals.
- The domain stays framework-independent: no Fiber, no `net/http`, no JSON tags.
- Pass `context.Context` across every boundary; never create
  `context.Background()` inside a request-scoped operation.
- Classify errors with `errors.Is` / `errors.As`; never compare error strings.
- Never return internal detail (causes, stack traces) in an HTTP response.
- Significant architectural decisions require an ADR.

## Important Conventions

- Only `internal/config` reads the environment. No `os.Getenv` elsewhere.
- Handlers return errors; they never format a failure. The single error handler
  in `internal/transport/http/errors.go` converts them, using
  `response.Classify`.
- DTOs live in the handler package. Domain entities are never bound to a request
  or serialised directly.
- Errors are wrapped with `%w` and never replaced.
- Domain entities are built only through their validating constructor. Entities
  reference each other by ID, never by embedded struct.
- Every entity has a service, repository adapter and endpoints. Read
  `docs/sdd/004-api-specification.md` before changing a route or payload.
- Referential integrity is the use case layer's job, never the domain's. Parent
  checks use `ExistsFunc`/`*Finder`; delete guards use `Dependents`.
- A child inherits from its parent — a workspace's organization, a run's
  `auto_apply` — and never accepts it from the client.
- Single-method dependencies are func types, not interfaces.
- Tests are external (`package foo_test`), table-driven where behaviour varies,
  and use the standard `testing` package only — no assertion or mocking library.
- Constructors take dependencies as parameters and return concrete types.

## Commands

```sh
make run          # run locally
make test         # go test -race ./...
make test-cover   # coverage profile and total
make lint         # golangci-lint (falls back to gofmt + vet)
make build        # binary into ./bin
make check        # fmt + vet + lint + test
make docker-build # container image
```

## Testing

Every change ships with tests at the lowest layer that can express the rule.
HTTP behaviour is tested in-process through `app.Test`; only body limits and
shutdown need a loopback listener. The suite must stay offline and pass under
`-race`.

See `docs/sdd/006-testing-strategy.md`.

## Repository Structure

```
cmd/api/                     entrypoint: config, logger, wiring, signals
internal/app/                composition root and lifecycle
internal/config/             the only reader of the environment
internal/domain/             entities, invariants, sentinel errors
internal/service/            use cases; declares the ports it consumes
internal/repository/memory/  in-memory adapters over one generic store[T]
internal/transport/http/     Fiber app, router, error handler
  handler/                   request adaptation and DTOs
  middleware/                request id, logging, recovery, secure headers
  response/                  wire format and error classification
internal/observability/      logger construction and context propagation
docs/                        specifications, decisions, memory
```

## SDD Workflow

Specifications in `docs/sdd/` describe how the system must behave. They are the
starting point, not an afterthought:

1. Read the relevant spec before implementing.
2. Update or add the specification when behaviour changes.
3. Implement, test, build.
4. Reconcile the docs with what was actually built.

If code and documentation disagree, decide which behaviour is correct, fix the
other, and re-run the tests. Never leave aspirational documentation in place.

## ADR Workflow

`docs/decisions/` records *why*. Before changing architecture, ask: **does an
ADR already cover this decision?**

- Covered and still right → follow it.
- Covered but wrong → write a new ADR and mark the old one
  `Superseded by ADR-XXXX`. Never delete or rewrite an old ADR.
- Not covered and architecturally significant → write one, using the template in
  `docs/decisions/README.md`.

Routine implementation choices do not need an ADR.

## Before changing architecture

Read:
- `docs/sdd/003-architecture.md`
- `docs/decisions/`

## After significant changes

Update `docs/memory/project-memory.md` and the affected SDD documents. Create an
ADR when the change is an architectural decision.

## Session Bootstrap

Read in this order, only as far as the task requires:

1. `CLAUDE.md`
2. `docs/memory/project-memory.md`
3. the relevant `docs/sdd/` documents
4. the relevant `docs/decisions/`

Then `git status`, `git log --oneline -10`, and the files the change touches.

## Important Constraints

- Two direct module requires: `github.com/gofiber/fiber/v2` and
  `github.com/google/uuid` (already in Fiber's tree, so it adds no module to the
  build). Anything that grows the build graph requires an ADR.
- No global mutable state, no `init()` for wiring, no `panic` as error handling.
- No `utils` / `common` / `helpers` packages.
- This check must print nothing:
  `go list -deps ./internal/domain ./internal/service ./internal/repository/... | grep fiber`

## Definition of Done

Specification updated → implemented → `go test -race ./...` passing →
`go vet ./...` clean → `golangci-lint run` clean → build passing → ADR written
if the change was architectural → project memory updated if the state changed.

## Known Architectural Decisions

| ADR | Decision |
| --- | --- |
| [0001](docs/decisions/0001-use-fiber.md) | Fiber is the HTTP framework, confined to the transport layer. |
| [0002](docs/decisions/0002-explicit-dependency-injection.md) | Dependency injection is explicit, in one composition root. |
| [0003](docs/decisions/0003-repository-boundary.md) | Repository ports are declared by their consumer. |
| [0004](docs/decisions/0004-structured-logging.md) | Structured logging with `log/slog`, passed explicitly. |
| [0005](docs/decisions/0005-domain-entity-relationships.md) | Entities reference each other by ID; entity-only rules live in the entity. |
| [0006](docs/decisions/0006-conflict-sentinel.md) | `ErrConflict` is distinct from `ErrAlreadyExists`; both are 409. |
| [0007](docs/decisions/0007-referential-integrity-in-use-cases.md) | Referential integrity in the services, behind function-typed ports. |
| [0008](docs/decisions/0008-immutable-request-strings.md) | Fiber `Immutable: true` — request strings are copies, never buffer views. |

Two non-obvious Fiber details, each found by running the service and each
guarded by a test that fails without the fix:

1. Fiber runs its `ErrorHandler` *above* the middleware chain, so middleware
   cannot read the final status. The logging middleware classifies the error
   itself via `response.Classify`. See `TestAccessLogReportsTheMappedStatus`.
2. Fiber returns strings pointing into fasthttp's recycled request buffer, so a
   stored `c.Params` value is silently corrupted by later traffic. The server
   sets `Immutable: true`; do not remove it. See
   `TestPathParametersSurviveLaterRequests` and ADR-0008.
