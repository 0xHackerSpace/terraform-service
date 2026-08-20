# ADR-0003: Repository ports declared by their consumer

Status: Accepted
Date: 2026-08-20

## Context

The service must persist users without knowing how. That calls for an interface.
Two questions follow: where does it live, and how many interfaces does the
project need in general?

A common habit — one interface per implementation, defined next to the
implementation — produces packages full of single-implementation abstractions
that no caller benefits from, and inverts nothing: the consumer still depends on
the provider's package for the type.

## Decision

Declare an interface where it is *consumed*, only where a real architectural
boundary exists.

- `service.UserRepository` is declared in `internal/service` — the package that
  calls it. `internal/repository/memory` implements it structurally and does not
  import `service`.
- `handler.UserUseCases` is declared in `internal/transport/http/handler`, for
  the same reason: transport tests can substitute the use cases without the real
  service.
- `handler.ReadinessCheck` holds a function, not an interface, because the
  boundary is a single behaviour.

Interfaces are **not** created for `*slog.Logger`, `config.Config`, or any type
with exactly one implementation and no boundary to protect.

## Alternatives Considered

- **Interface in the domain package.** A common Clean Architecture reading, but
  it makes the domain aware of persistence as a concept, and every adapter then
  imports the domain for its interface as well as its entities. The domain here
  stays a description of the business, nothing else.
- **Interface beside the implementation.** The consumer would import the adapter
  package to name the type, which is the dependency the port exists to remove.
- **No interface; depend on the concrete memory repository.** Honest while there
  is one adapter, but swapping in a database would then touch the service. The
  port is cheap and marks a boundary that is genuinely expected to move.

## Consequences

### Positive

- Dependencies point inwards: adapters depend on the application, never the
  reverse.
- The interface stays as small as its consumer needs — no speculative methods.
- Adding a SQL adapter is a new package plus one line in the composition root.
- Test doubles are trivial to hand-write, so no mocking framework is needed.

### Negative

- If a second consumer needs a similar port, the interface may need to be
  duplicated or moved; that is a deliberate trade — duplication is cheaper than
  a premature shared abstraction.
- Go's structural typing means an adapter can silently drift out of conformance
  until it is wired. The composition root catches this at compile time.

## References

- [SDD 003 — Architecture](../sdd/003-architecture.md#interfaces)
- [SDD 005 — Domain Model](../sdd/005-domain-model.md)
- `internal/service/user.go`, `internal/repository/memory/user.go`
