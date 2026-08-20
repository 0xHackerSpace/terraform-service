# ADR-0001: Use Fiber as the HTTP framework

Status: Accepted
Date: 2026-08-20

## Context

The service needs an HTTP layer: routing with path parameters, grouped route
prefixes for API versioning, a middleware chain, JSON binding and serialisation,
a central error hook, and a graceful shutdown primitive.

Fiber was specified as the framework for this project, so the decision recorded
here is not *whether* to use it but how far it is allowed to reach into the
codebase. That question matters more than the choice itself: an HTTP framework
that leaks into use cases and entities makes the business rules hostage to it.

## Decision

Use Fiber v2 as the HTTP framework, and confine it to
`internal/transport/http/**`.

Concretely:

- `internal/domain`, `internal/service` and `internal/repository/**` must not
  import Fiber, `net/http`, or carry JSON struct tags.
- Handlers may depend on Fiber freely — that is their job as adapters.
- Use cases receive `context.Context` and application-level input structs, never
  `*fiber.Ctx`.
- HTTP DTOs live in the handler package; entities are never bound directly to a
  request or serialised directly to a response.

The rule is mechanically checkable:

```sh
go list -deps ./internal/domain ./internal/service ./internal/repository/... | grep fiber
```

must print nothing.

## Alternatives Considered

- **`net/http` with the Go 1.22+ routing patterns.** No dependency at all, and
  the standard `http.Server` shutdown story. It would have required assembling
  grouping, a central error hook and body-limit handling by hand. Viable, and
  the natural fallback if Fiber were ever dropped — which the boundary above
  keeps affordable.
- **chi or echo.** Comparable capability; neither offers something Fiber lacks
  for this scope, and no measurement was made that would justify preferring one
  on performance grounds.

No benchmarks were run for this decision. Any performance claim about Fiber here
would be repetition, not evidence.

## Consequences

### Positive

- Routing, grouping, middleware, JSON binding and a central `ErrorHandler` come
  for free; `NewServer` stays short.
- `ShutdownWithTimeout` gives the drain semantics NFR-001 requires.
- The business core stays framework-free, so replacing Fiber would mean
  rewriting one package tree, not the application.
- `app.Test` allows full-chain HTTP tests in-process, with no socket.

### Negative

- Fiber is built on `fasthttp`, not `net/http`. Its `*fiber.Ctx` is not an
  `http.Request`/`ResponseWriter` pair, so `net/http` middleware ecosystems do
  not plug in directly, and some libraries (including OpenTelemetry
  instrumentation) need a Fiber-specific adapter.
- `*fiber.Ctx` and the values it holds are only valid for the life of the
  request; anything captured beyond it must be copied. This is why the request
  context is passed down explicitly rather than the `Ctx`.
- The framework runs its `ErrorHandler` above the middleware chain, so
  middleware cannot observe the final status directly. The logging middleware
  works around this by classifying the error itself — see
  [003-architecture.md](../sdd/003-architecture.md#error-propagation).
- One direct module dependency, and its transitive tree, must be kept updated.

## References

- [SDD 003 — Architecture](../sdd/003-architecture.md)
- [ADR-0003 — Repository ports declared by their consumer](0003-repository-boundary.md)
- `internal/transport/http/router.go`
