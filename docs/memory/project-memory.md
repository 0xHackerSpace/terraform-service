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

The domain layer now also models the Terraform platform vocabulary —
`Organization`, `Project`, `Workspace`, `VariableSet`/`Variable`, `Run` and
`Module`. **These are domain-only**: they have no service, repository or
endpoint yet. `User` remains the only end-to-end slice.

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
- `UserService` with injectable `IDGenerator` and `Clock`.
- Thread-safe in-memory `UserRepository` with an email uniqueness index.
- Graceful shutdown via `signal.NotifyContext` (SIGINT/SIGTERM).
- Tests across domain, config, observability, repository, service, transport and
  app lifecycle: 63 test functions, 95.0% statement coverage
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
- An illegal `Run` status transition returns `ErrInvalidInput` (→ 400). A
  conflict (409) is arguably more correct; deferred until a use case exposes
  transitions over HTTP. See docs/sdd/005-domain-model.md.
- Nothing enforces referential integrity between domain entities — a workspace
  can name a project ID that does not exist. That belongs to the use case layer
  and, later, a foreign key.
- Sensitive variable redaction covers fmt's %v/%s/%+v and log/slog, but not
  `%#v` or a direct read of the `Value` field. Documented, not a guarantee.

## Work In Progress

None. The bootstrap is finished and committed.

## Next Candidates

Not started; listed in rough order of likely value.

1. Services, repository ports and endpoints for the Terraform entities. The
   `User` slice is the template; `Organization` → `Project` → `Workspace` is
   the natural order, since each depends on the one before.
2. Persistent adapter (PostgreSQL) implementing the repository ports, with its
   ping registered as a `handler.ReadinessCheck`.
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
