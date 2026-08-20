# Project Memory

Last updated: 2026-08-20

Persistent state of the repository, for whoever — human or agent — picks it up
next. Facts only: what exists, what was decided, what is missing. Reasoning
belongs in [../decisions/](../decisions/), specifications in
[../sdd/](../sdd/).

## Current State

Bootstrap complete and verified. A Go 1.24 REST API on Fiber v2, serving a
`User` resource plus liveness and readiness endpoints, with configuration,
structured logging, centralized error mapping, graceful shutdown, tests, a
container image and a Makefile.

`go build ./...`, `go vet ./...`, `golangci-lint run ./...` and
`go test -race ./...` all pass. The service was run and every endpoint was
exercised over HTTP, including a SIGTERM shutdown.

Persistence is in memory only — data does not survive a restart. This is
intentional at this stage, not an oversight.

## Implemented

- Fiber HTTP server, `/api/v1` prefix, configured timeouts and body limit.
- Endpoints: `GET /health`, `GET /ready`, and CRUD-minus-update on
  `/api/v1/users` (list, create, get, delete).
- Environment-based configuration with fail-fast validation reporting every
  invalid variable at once.
- `log/slog` structured logging; one access log per request with `request_id`,
  `method`, `path`, `status`, `duration_ms`, `client_ip`.
- Middleware: request id (sanitising inbound values), access logging, panic
  recovery, secure headers.
- Centralized error mapping (`response.Classify`) and a stable error envelope.
- `domain.User` with invariants enforced in `NewUser`; sentinel errors plus
  `ValidationError`.
- `UserService` with injectable `IDGenerator` and `Clock`.
- Thread-safe in-memory `UserRepository` with an email uniqueness index.
- Graceful shutdown via `signal.NotifyContext` (SIGINT/SIGTERM).
- Tests across domain, config, observability, repository, service, transport and
  app lifecycle: 39 test functions, 91.9% statement coverage
  (`go test -coverpkg=./...`).
- Multi-stage Dockerfile onto distroless `nonroot`; Compose file; Makefile;
  `.golangci.yml`.

## Architecture

Ports and adapters. `cmd/api` → `internal/app` (composition root) →
`internal/transport/http` (Fiber) → `internal/service` →
`service.UserRepository` port → `internal/repository/memory` →
`internal/domain`.

Dependencies point inwards. Full description in
[../sdd/003-architecture.md](../sdd/003-architecture.md).

## Important Decisions

- Fiber is confined to `internal/transport/http/**` — [ADR-0001](../decisions/0001-use-fiber.md).
- Dependency injection is explicit, in one composition root — [ADR-0002](../decisions/0002-explicit-dependency-injection.md).
- Repository ports are declared by their consumer, not beside the implementation — [ADR-0003](../decisions/0003-repository-boundary.md).
- Logging is `log/slog`, passed explicitly, no global — [ADR-0004](../decisions/0004-structured-logging.md).
- `response.Classify` lives in the `response` package, not next to the error
  handler, because the logging middleware needs the same mapping.
- `DELETE` on an unknown id returns 404, not 204: deleting a stale id should be
  visible to the client.
- The list endpoint returns an object (`{"users":[…]}`) so pagination can be
  added without breaking clients.

## Constraints

- `internal/domain`, `internal/service` and `internal/repository/**` must not
  import Fiber or `net/http`, and must carry no JSON tags. Check:
  `go list -deps ./internal/domain ./internal/service ./internal/repository/... | grep fiber`
  must print nothing.
- Only `internal/config` may read the environment.
- Direct module requires: `gofiber/fiber/v2` and `google/uuid` (the latter is
  already in Fiber's tree, so it adds no module to the build graph). Anything
  that grows the graph requires an ADR.
- No global mutable state, no `init()` for wiring, no `panic` as error handling.
- Internal error detail must never appear in an HTTP response body.
- The test suite must stay offline and pass under `-race`.

## Known Issues

- Data is lost on restart (in-memory repository). Expected at this stage.
- `/ready` has no registered checks, so it currently answers 200 whenever the
  process is up. The aggregation logic exists and is tested.
- `TestRunReturnsListenErrors` binds `203.0.113.1:8080` (TEST-NET-3) to force a
  bind failure; it would behave differently on a host that has that address
  configured.

## Work In Progress

None. The bootstrap is finished and committed.

## Next Candidates

Not started; listed in rough order of likely value.

1. Persistent adapter (PostgreSQL) implementing `service.UserRepository`, with
   its ping registered as a `handler.ReadinessCheck`.
2. Authentication middleware on the `v1` group (the seam is marked in
   `router.go`).
3. Pagination and filtering on `GET /api/v1/users`.
4. OpenTelemetry tracing and Prometheus metrics as transport middleware.
5. A CI workflow running `make check` and the container build.
6. OpenAPI generation from the transport layer.

## Last Relevant Changes

- **2026-08-20** — Initial bootstrap: full project structure, Fiber HTTP layer,
  user use cases, in-memory adapter, tests, Docker, Makefile, SDD documents,
  ADRs 0001–0004.
- **2026-08-20** — Fixed a real defect found while running the service: Fiber
  invokes its `ErrorHandler` above the middleware chain, so the access log
  reported `200 / INFO` for every failure. Error classification moved into
  `internal/transport/http/response` so the logging middleware and the error
  handler share it. Guarded by `TestAccessLogReportsTheMappedStatus`.
