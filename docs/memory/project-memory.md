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

The Terraform platform is served end to end: `Organization`, `Project`,
`Workspace`, `VariableSet`/`Variable`, `Run` and `Module` each have a use case,
an in-memory repository adapter and HTTP endpoints, alongside the original
`User` slice.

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
- Terraform domain entities, each with a validating constructor:
  `Organization`, `Project`, `Workspace` (execution mode, Terraform version,
  path-traversal-safe working directory), `VariableSet`/`Variable` (per-category
  key uniqueness, self-redacting secrets), `Run` (status lifecycle with a
  transition table), `Module` (registry triple, ordered version publication).
- Shared domain validation helpers (`validation.go`) and a dependency-free
  `major.minor.patch` parser (`version.go`).
- Use cases for all six Terraform entities, including run transitions and module
  version publication.
- Referential integrity in the service layer: parent-existence checks
  (`ExistsFunc`, `ProjectFinder`, `WorkspaceFinder`) and delete guards
  (`Dependents`) that refuse to orphan children.
- Inheritance instead of instruction: a workspace takes its organization from
  its project, a run takes `auto_apply` from its workspace. Neither is accepted
  from the client.
- In-memory adapters for every port, built on one generic `store[T]` that owns
  the mutex, context checks, unique-key index, ordering and copying.
- Nested REST routes for all entities, with sensitive variable values omitted
  from every response.
- `ErrConflict` (409 `CONFLICT`), distinct from `ErrAlreadyExists`.
- `UserService` with injectable `IDGenerator` and `Clock`.
- Thread-safe in-memory `UserRepository` with an email uniqueness index.
- Graceful shutdown via `signal.NotifyContext` (SIGINT/SIGTERM).
- Tests across domain, config, observability, repository, service, transport and
  app lifecycle: 100 test functions, 90.9% statement coverage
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
- Domain entities reference each other by ID, never by embedded struct; rules
  about one entity live in that entity — [ADR-0005](../decisions/0005-domain-entity-relationships.md).
- A conflict has its own sentinel — [ADR-0006](../decisions/0006-conflict-sentinel.md).
- Referential integrity belongs to the use cases, expressed as func-typed ports
  rather than neighbouring repository interfaces — [ADR-0007](../decisions/0007-referential-integrity-in-use-cases.md).
- Fiber runs with `Immutable: true` — [ADR-0008](../decisions/0008-immutable-request-strings.md).
- Deletion never cascades: a parent with children is refused with 409.
- Runs are never deleted; they record changes to real infrastructure.
- The store refuses an update that changes an entity's unique key rather than
  carrying re-indexing logic no caller can reach.
- `Workspace` stores both `OrganizationID` and `ProjectID`, so it can be scoped
  without a join. Safe only while re-parenting is unsupported.
- Module versions are `major.minor.patch` only; pre-release and build metadata
  are rejected rather than mis-ordered.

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
- Parent-existence checks are not transactional: a parent deleted between the
  check and the write would still orphan a child. Negligible in memory; a SQL
  adapter should use a foreign key, which is the real fix.
- Users are not linked to organizations. A run's `created_by` is a free-form
  user ID that nothing validates against the user store.
- Sensitive variable redaction covers fmt's %v/%s/%+v and log/slog, but not
  `%#v` or a direct read of the `Value` field. Documented, not a guarantee.

## Work In Progress

None. The bootstrap is finished and committed.

## Next Candidates

Not started; listed in rough order of likely value.

1. Persistent adapter (PostgreSQL) implementing the repository ports, with its
   ping registered as a `handler.ReadinessCheck`. Foreign keys would replace the
   non-transactional existence checks.
2. Membership linking users to organizations, and validating `created_by`.
3. Authentication middleware on the `v1` group (the seam is marked in
   `router.go`).
4. Pagination and filtering on collection endpoints.
5. OpenTelemetry tracing and Prometheus metrics as transport middleware.
6. A CI workflow running `make check` and the container build.
7. OpenAPI generation from the transport layer.

## Last Relevant Changes

- **2026-08-20** — Initial bootstrap: full project structure, Fiber HTTP layer,
  user use cases, in-memory adapter, tests, Docker, Makefile, SDD documents,
  ADRs 0001–0004.
- **2026-08-20** — Implemented every layer above the domain for the six
  Terraform entities: use cases, in-memory adapters over a new generic
  `store[T]`, handlers and nested routes, wired in `newHandlers`. Added
  referential integrity and delete guards ([ADR-0007](../decisions/0007-referential-integrity-in-use-cases.md)),
  `ErrConflict` ([ADR-0006](../decisions/0006-conflict-sentinel.md)), and 37 new
  tests.
- **2026-08-20** — Fixed a data-corruption defect found by running the service:
  Fiber returns strings pointing into fasthttp's recycled request buffer, so an
  organization ID read from the path and stored on a project was overwritten by
  later traffic. The server now sets `Immutable: true`
  ([ADR-0008](../decisions/0008-immutable-request-strings.md)); guarded by
  `TestPathParametersSurviveLaterRequests`.
- **2026-08-20** — Added the Terraform domain entities (`Organization`,
  `Project`, `Workspace`, `VariableSet`/`Variable`, `Run`, `Module`) with
  shared validation helpers, a version parser and 25 new tests. Domain layer
  only — no service, repository or endpoint. Recorded as
  [ADR-0005](../decisions/0005-domain-entity-relationships.md); specification in
  [SDD 005](../sdd/005-domain-model.md).
- **2026-08-20** — Fixed a real defect found while running the service: Fiber
  invokes its `ErrorHandler` above the middleware chain, so the access log
  reported `200 / INFO` for every failure. Error classification moved into
  `internal/transport/http/response` so the logging middleware and the error
  handler share it. Guarded by `TestAccessLogReportsTheMappedStatus`.
