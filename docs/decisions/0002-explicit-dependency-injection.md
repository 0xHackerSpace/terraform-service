# ADR-0002: Explicit dependency injection

Status: Accepted
Date: 2026-08-20

## Context

Components must be wired together: a repository into a service, a service into a
handler, handlers into a router, all of it into a server with a logger and
configuration. Go offers several ways to do this, from hand-written constructor
calls to reflection-based containers and code generators.

The project also needs tests to substitute dependencies — a failing repository,
a deterministic clock — without a framework.

## Decision

Wire everything by hand in a single composition root, `internal/app.New`, using
constructor injection.

```go
userRepository := memory.NewUserRepository()
userService    := service.NewUserService(userRepository, nil, nil)
handlers       := transporthttp.Handlers{
    Health: handler.NewHealthHandler(),
    User:   handler.NewUserHandler(userService),
}
```

Rules:

- Constructors take their dependencies as parameters and return a concrete type.
- No package-level mutable state, no `init()` for wiring, no service locator.
- The composition root is the only place that knows every package.
- Optional collaborators (`IDGenerator`, `Clock`) are parameters that accept
  `nil` to select a production default, rather than separate constructors.

## Alternatives Considered

- **A reflection container (uber/dig, fx).** Removes the explicit wiring but
  moves construction errors from compile time to run time, adds a dependency,
  and makes the dependency graph invisible without running the program. Not
  worth it at this size — the wiring is under twenty lines.
- **Compile-time generation (google/wire).** Keeps type safety and stays fast,
  but adds a build step and a generated file to review. The problem it solves —
  a wiring graph too large to maintain by hand — does not exist here.
- **Package-level singletons.** Simplest to write and the hardest to test:
  parallel tests would share state, and initialisation order becomes implicit.

## Consequences

### Positive

- The entire dependency graph is readable in one function.
- A missing or wrongly-typed dependency is a compile error.
- Tests construct exactly the graph they need, with no framework.
- No dependency added.

### Negative

- The composition root grows linearly with the system; a much larger service
  would eventually want to split it into per-feature wiring functions.
- Adding a dependency deep in the graph means threading it through the
  constructors above it — which is honest, but is more typing than a container.

## References

- [SDD 003 — Architecture](../sdd/003-architecture.md#dependency-injection)
- `internal/app/app.go`
