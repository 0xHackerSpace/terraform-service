# 003 — Architecture

Status: Accepted · Last updated: 2026-08-20

## Architectural style

Ports and adapters (hexagonal), applied pragmatically rather than dogmatically.
The rule that actually matters is the direction of dependencies: everything
points inwards, towards the domain. Ceremony that does not serve that rule —
one interface per struct, a DI container, a package per layer per resource — is
deliberately absent.

## Component boundaries

```mermaid
flowchart TD
    Client([HTTP client]) --> Fiber["Fiber app<br/>internal/transport/http"]
    Fiber --> MW["Middleware<br/>request id · logging · recovery · secure headers"]
    MW --> Handler["Handlers<br/>transport/http/handler"]
    Handler --> Service["UserService<br/>internal/service"]
    Service --> Port{{"UserRepository port<br/>declared in internal/service"}}
    Port --> Memory["memory.UserRepository<br/>internal/repository/memory"]
    Service --> Domain["internal/domain"]
    Handler -.->|errors only| Domain
    Fiber --> EH["errorHandler<br/>response.Classify"]

    subgraph Adapters
        Fiber
        MW
        Handler
        Memory
        EH
    end
```

The composition root, `internal/app`, is the only package that knows every
other one. It wires concrete adapters into the use cases and owns the process
lifecycle.

## Dependency direction

| Layer | May import | Must never import |
| --- | --- | --- |
| `domain` | stdlib only | everything else |
| `service` | `domain`, stdlib | Fiber, `net/http`, transport, config |
| `repository/memory` | `domain`, stdlib | Fiber, transport, service |
| `transport/http/**` | `domain`, `service`, `config`, `observability`, Fiber | — |
| `app` | everything | — |
| `cmd/api` | `app`, `config`, `observability` | domain, service, transport |

Fiber is confined to `internal/transport/http/**`. This is
[ADR-0001](../decisions/0001-use-fiber.md) and is checked mechanically:

```sh
go list -deps ./internal/domain ./internal/service ./internal/repository/... | grep fiber
```

must print nothing.

## Package responsibilities

| Package | Responsibility |
| --- | --- |
| `cmd/api` | Entry point. Config, logger, wiring, signal handling. No business rules. |
| `internal/app` | Composition root and lifecycle (`New`, `Run`). |
| `internal/config` | The only reader of the environment. Loads, defaults, validates. |
| `internal/domain` | Entities, invariants, sentinel errors. Framework-free. |
| `internal/service` | Use cases; declares the ports it consumes. |
| `internal/repository/memory` | In-memory adapters for every repository port, over one generic `store[T]`. |
| `internal/transport/http` | Fiber app construction, routing, error handler. |
| `internal/transport/http/handler` | Request/response adaptation and DTOs. |
| `internal/transport/http/middleware` | Request id, access logging, recovery, secure headers. |
| `internal/transport/http/response` | Wire format: success helpers, error envelope, error classification. |
| `internal/observability` | Logger construction and context propagation. |

## Cross-entity dependencies

The domain does not enforce referential integrity; the use case layer does. Each
cross-entity need is a **function type declared by the consumer**, not an
interface, so a service depends on exactly the behaviour it uses and a test
substitutes it with a closure:

| Type | Used by | Purpose |
| --- | --- | --- |
| `ExistsFunc` | project, variable set, module | Refuse a reference to a missing organization. |
| `ProjectFinder` | workspace | Resolve the project, and inherit its organization. |
| `WorkspaceFinder` | run | Resolve the workspace, and inherit its `AutoApply`. |
| `Dependents` | organization, project, workspace | Count children, to refuse a deletion that would orphan them. |

The composition root supplies them as method values
(`organizationRepository.Exists`, `projectRepository.CountByOrganization`). See
[ADR-0007](../decisions/0007-referential-integrity-in-use-cases.md).

```mermaid
flowchart LR
    OrgSvc[OrganizationService] -.->|Dependents| PrjRepo[(projects)]
    OrgSvc -.->|Dependents| VarRepo[(variable sets)]
    OrgSvc -.->|Dependents| ModRepo[(modules)]
    PrjSvc[ProjectService] -.->|ExistsFunc| OrgRepo[(organizations)]
    PrjSvc -.->|Dependents| WsRepo[(workspaces)]
    WsSvc[WorkspaceService] -.->|ProjectFinder| PrjRepo
    WsSvc -.->|Dependents| RunRepo[(runs)]
    RunSvc[RunService] -.->|WorkspaceFinder| WsRepo
```

## The in-memory store

Seven adapters would otherwise repeat the same mutex, context check and
uniqueness bookkeeping, so `internal/repository/memory` is built on one generic
`store[T]`. Identity, uniqueness and copying are supplied per entity:

```go
newStore("workspace",
    func(w domain.Workspace) string { return w.ID },
    func(w domain.Workspace) string { return w.OrganizationID + "/" + strings.ToLower(w.Name) },
    nil, // no reference types, so a value copy is enough
)
```

Two entities own slices — `VariableSet.Variables` and `Module.Versions` — and
supply a real deep copy, because a value copy would share the backing array with
the caller.

The store refuses an update that changes the unique key rather than re-indexing:
nothing renames an entity today, so the alternative would be untested code on a
path no caller can reach.

## Request lifecycle

```mermaid
sequenceDiagram
    participant C as Client
    participant M as Middleware chain
    participant H as Handler
    participant S as Service
    participant R as Repository
    participant E as errorHandler

    C->>M: HTTP request
    M->>M: assign request_id, bind request-scoped logger
    M->>H: c.Next()
    H->>S: use case (ctx from c.UserContext())
    S->>R: port call (same ctx)
    R-->>S: entity or sentinel error
    S-->>H: result or wrapped error
    alt success
        H-->>C: JSON payload
    else failure
        H-->>M: error (never formatted here)
        M-->>E: propagated
        E->>E: response.Classify(err)
        E-->>C: error envelope + request_id
    end
    M->>M: access log (status derived from the error when present)
```

Middleware order is significant: request id first (logging needs it), then
logging, then recovery, then secure headers. A panic therefore still produces an
access log carrying its `request_id`.

## Error propagation

Errors travel upwards as values and are converted exactly once, at the edge.

- `domain` defines the sentinels: `ErrNotFound`, `ErrAlreadyExists`,
  `ErrInvalidInput`, plus `ValidationError`, which wraps `ErrInvalidInput` and
  carries the offending field.
- `service` and adapters wrap with `%w`, adding context, never replacing meaning.
- `response.Classify` maps an error onto `(status, code, message, details)` using
  `errors.Is` / `errors.As`. String comparison is never used.
- `errorHandler` writes the envelope; 5xx causes are logged and dropped from the
  response.

`Classify` lives in the `response` package rather than beside the error handler
because two callers need it: the error handler, and the logging middleware —
Fiber runs the error handler *above* the middleware chain, so at logging time
the response status has not been written yet. Without this the access log
reported 200 for every failure. See `TestAccessLogReportsTheMappedStatus`.

## Dependency injection

Constructor injection, written out by hand in `internal/app.New`:

```go
projectService := service.NewProjectService(
    projectRepository,
    organizationRepository.Exists,
    []service.Dependents{{Label: "workspaces", Count: workspaceRepository.CountByProject}},
    nil, nil,
)
```

`app.New` delegates the graph to `newHandlers`, which reads top to bottom:
adapters, then use cases, then handlers. It is the longest function in the
project, and deliberately so — it is the one place the whole system is visible.

No container, no reflection, no code generation. See
[ADR-0002](../decisions/0002-explicit-dependency-injection.md).

`NewUserService` also accepts an `IDGenerator` and a `Clock`; passing `nil`
selects the production defaults (UUIDv4 and `time.Now`), while tests inject
deterministic ones.

## Interfaces

Interfaces exist only at real architectural boundaries, and are declared by the
consumer:

- `service.UserRepository` — the persistence port, declared in `service`.
- `handler.UserUseCases` — the transport's view of the use cases, declared in
  `handler`, which keeps transport tests free of the real service.
- `handler.ReadinessCheck` — a function-typed seam for dependency probes.

There is no `Logger` or `Config` interface: `*slog.Logger` and `config.Config`
are concrete and satisfactory. See
[ADR-0003](../decisions/0003-repository-boundary.md).

## Configuration

Read once, in `internal/config.Load`, validated as a whole, then passed by value.
Invalid values are reported together via `errors.Join` so one restart reveals
every problem. Details in
[007-operational-requirements.md](007-operational-requirements.md).

## Observability

`internal/observability` builds the `*slog.Logger` and carries a request-scoped
logger through `context.Context`, so the service and repository layers can log
with the request's `request_id` without importing anything HTTP-related.

Metrics and tracing are not present. The seams for them are the middleware chain
and the composition root; adding an OpenTelemetry middleware would not require
changes below the transport layer.

## Shutdown lifecycle

```mermaid
flowchart LR
    S[SIGINT / SIGTERM] --> N[signal.NotifyContext cancels ctx]
    N --> R["App.Run observes ctx.Done()"]
    R --> D[ShutdownWithTimeout: stop accepting, drain in-flight]
    D --> L[Listen goroutine drained]
    L --> X[exit 0]
```

`App.Run` blocks on either a listener error or context cancellation, so a bind
failure is surfaced as a startup error rather than a silent hang.

## Extension points

| To add | Change |
| --- | --- |
| A datastore | New adapter package implementing the repository ports; swap the constructors in `newHandlers`; register its ping as a `handler.ReadinessCheck`. |
| Authentication | A middleware applied to the `v1` group; the seam is marked in `router.go`. |
| A resource | Entity in `domain`, use cases in `service`, port beside them, handler plus a field on `Handlers`. |
| Metrics / tracing | Middleware in the chain, constructed in `app.New`. |
| API v2 | A second group in `registerRoutes`. No internal package is named after a version. |
