# ADR-0005: Flat entity references and where behaviour lives

Status: Accepted
Date: 2026-08-20

## Context

The domain grew from one entity (`User`) to seven: `Organization`, `Project`,
`Workspace`, `VariableSet` (with `Variable`), `Run` and `Module`. That raised
three questions that would otherwise be answered differently in each new file,
and re-litigated by whoever adds the eighth.

1. How do entities refer to one another — by ID, or by embedded struct?
2. Where does behaviour live: in the entity, or in the service that will
   eventually orchestrate it?
3. What does the domain do about secrets, given that variable sets carry them?

## Decision

**References are IDs.** A `Workspace` holds `OrganizationID` and `ProjectID`
strings, not a `*Organization` and a `*Project`. Nothing in the domain
dereferences a relationship.

`Workspace` stores both `OrganizationID` and `ProjectID` even though the
organization is reachable through the project. The redundancy is deliberate: it
lets a workspace be authorised and scoped without a join, and the two can never
disagree because a workspace is never re-parented.

**Behaviour lives in the entity when it is a rule about that entity alone.**
`Run` owns its status lifecycle (`runTransitions`, `CanTransitionTo`,
`TransitionTo`); `Module` owns version publication and ordering
(`AddVersion`, `LatestVersion`). Anything needing a second entity, persistence,
or a clock stays out of the domain and belongs to a use case.

Correspondingly, invariants that span a *collection* — an organization's names
being unique — are not checked by constructors. They are repository concerns,
as `User.Email` already is.

**Sensitive values redact themselves.** `Variable` implements `fmt.Stringer`
and `slog.LogValuer` so a secret renders as `[REDACTED]` unless a caller reads
the `Value` field deliberately.

## Alternatives Considered

- **Embedded structs / an object graph** (`Workspace.Project *Project`). Reads
  naturally, but forces every adapter to decide how deep to load, invites
  partially-populated entities, and makes a cycle possible. Terraform's own
  API is ID-oriented, so the flat shape also matches the wire model.
- **Anaemic entities, all behaviour in services.** Would put the run lifecycle
  in `service`, leaving `Run` a bag of fields. The transition table is a rule
  about a run and nothing else; moving it out would let two call sites disagree
  about what a `planned` run may become.
- **Aggregate roots** (`Organization` as the entry point to its projects and
  workspaces). Real DDD ceremony, and a genuine option once transactional
  consistency across entities matters. Nothing needs it today, and adopting it
  now would fix the persistence shape before there is a database.
- **A dedicated `Secret` type wrapping a string.** Stronger than a `Sensitive`
  bool — the type system would carry the guarantee. It also spreads through
  every signature that touches a value, for a marginal gain over a type that
  already refuses to print itself.
- **A semantic-versioning library** for module versions. `major.minor.patch` is
  ~40 lines of standard library and no dependency; pre-release ordering is the
  only thing given up, and nothing publishes one.

## Consequences

### Positive

- Entities stay small, independently constructible and trivially testable — no
  fixture needs an object graph.
- A repository adapter maps an entity to one row; the ID fields *are* the
  foreign keys.
- The run lifecycle has exactly one definition, and adding a status forces the
  author to declare its transitions.
- A secret cannot reach a log through an incidental `%v` or log attribute.

### Negative

- Nothing in the domain enforces referential integrity: a `Workspace` can name
  a `ProjectID` that does not exist. That check belongs to the use case, and
  eventually a foreign key.
- Callers that need related data perform their own lookups; an N+1 pattern is
  possible and is the service layer's problem to avoid.
- Storing `OrganizationID` on `Workspace` duplicates what `Project` already
  knows. Safe only while re-parenting is unsupported — if it is ever added, the
  duplication becomes a consistency rule to enforce.
- Redaction is not absolute: `%#v` and direct field reads still expose a value.
  Documented in [SDD 005](../sdd/005-domain-model.md#redaction-of-sensitive-values)
  rather than overstated.

## References

- [SDD 005 — Domain Model](../sdd/005-domain-model.md)
- [ADR-0003 — Repository ports declared by their consumer](0003-repository-boundary.md)
- `internal/domain/run.go`, `internal/domain/variable_set.go`
