# ADR-0007: Referential integrity lives in the use case layer, behind function-typed ports

Status: Accepted
Date: 2026-08-20

## Context

[ADR-0005](0005-domain-entity-relationships.md) established that entities
reference each other by ID and that nothing in the domain enforces referential
integrity — a `Workspace` can name a `ProjectID` that does not exist. It named
the use case layer as the place that check belongs, and the project memory
carried it as a known gap.

Building that layer made two questions concrete:

1. A child use case must confirm its parent exists before creating anything.
   `ProjectService` needs "does this organization exist", `WorkspaceService`
   needs the project itself (to inherit its organization), `RunService` needs
   the workspace (to inherit `AutoApply`).
2. A parent must not orphan its children. Deleting an organization that still
   holds projects, variable sets or modules has to be refused.

The obvious implementation — give each service the neighbouring repository
interface — makes `OrganizationService` depend on three other repository ports
for nothing but a count, and forces every test to stub five methods to exercise
one.

## Decision

Enforce referential integrity in the services, and express each cross-entity
dependency as a **function type declared by the consumer**, not as an interface.

```go
type ExistsFunc func(ctx context.Context, id string) (bool, error)
type ProjectFinder func(ctx context.Context, id string) (*domain.Project, error)
type WorkspaceFinder func(ctx context.Context, id string) (*domain.Workspace, error)

type Dependents struct {
    Label string
    Count func(ctx context.Context, parentID string) (int, error)
}
```

The composition root supplies them as method values:

```go
projectService := service.NewProjectService(
    projectRepository,
    organizationRepository.Exists,
    []service.Dependents{{Label: "workspaces", Count: workspaceRepository.CountByProject}},
    nil, nil,
)
```

Two rules follow from this, and are enforced rather than documented:

- **A child inherits, it is not told.** `CreateWorkspaceInput` has no
  `OrganizationID` — it is read from the project. `CreateRunInput` has no
  `AutoApply` — it is read from the workspace. A caller cannot place a
  workspace in one organization's project while claiming another.
- **A missing parent is `ErrNotFound`**, not a validation error: the parent is
  named in the request path, so the resource the caller addressed genuinely is
  not there. A blocked delete is `ErrConflict` — see
  [ADR-0006](0006-conflict-sentinel.md).

## Alternatives Considered

- **Neighbouring repository interfaces.** The straightforward version. It gives
  each service a far wider dependency than it uses, and makes hand-written test
  doubles disproportionate to what is being tested — the project has no mocking
  library by design.
- **A narrow interface per need** (`OrganizationExistenceChecker`, …). Correct
  in spirit and the same shape as the function types, but a named single-method
  interface per relationship is more ceremony for the same effect. Go's own
  answer to a one-method dependency is a func type, and the project already
  uses one for `IDGenerator` and `Clock`.
- **Integrity in the domain.** Would require entities to reach a repository,
  which is precisely the dependency ADR-0005 removed.
- **Cascade delete instead of refusal.** Deleting an organization would delete
  its projects, workspaces and runs. Convenient and destructive: runs are the
  record of changes to real infrastructure, and nothing here is recoverable.
  Refusing is the safe default; a cascade can be added later as an explicit
  opt-in.

## Consequences

### Positive

- Each service depends on exactly the behaviour it uses, and its tests
  substitute it with a one-line closure.
- The known integrity gap from ADR-0005 is closed at the layer that owns it.
- Inheritance-over-instruction removes a class of inconsistent data by
  construction, rather than validating against it.
- The composition root reads as a description of the dependency graph.

### Negative

- The graph is wired by hand in one place, and that place grew: `newHandlers`
  is now the longest function in the project. It is linear and readable, but it
  is the cost ADR-0002 predicted.
- Existence checks are a second round trip before a create, and they are not
  transactional: a parent deleted between the check and the write would still
  orphan a child. In-memory that window is negligible; a SQL adapter should use
  a foreign key, which is the real fix.
- A delete refused because of children requires the caller to walk the tree
  themselves. That is the intended trade.

## References

- [ADR-0005 — Flat entity references](0005-domain-entity-relationships.md)
- [ADR-0002 — Explicit dependency injection](0002-explicit-dependency-injection.md)
- `internal/service/service.go`, `internal/app/app.go`
