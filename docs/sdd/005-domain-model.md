# 005 — Domain Model

Status: Accepted · Last updated: 2026-08-20

The domain layer (`internal/domain`) holds entities, their invariants and the
error vocabulary of the application. It imports the standard library only: no
Fiber, no `net/http`, no JSON tags, no storage concepts. Persistence and wire
shapes are the responsibility of the adapters.

The model describes a Terraform collaboration platform: organizations own
projects, projects hold workspaces, workspaces execute runs, and organizations
also own the variable sets and registry modules those runs consume.

> **Implementation status.** Every entity below is enforced in
> `internal/domain` and served end to end — use case, repository adapter and
> HTTP endpoints. See [004-api-specification.md](004-api-specification.md).

## Entity map

```mermaid
erDiagram
    ORGANIZATION ||--o{ PROJECT : owns
    ORGANIZATION ||--o{ VARIABLE_SET : owns
    ORGANIZATION ||--o{ MODULE : owns
    PROJECT      ||--o{ WORKSPACE : groups
    WORKSPACE    ||--o{ RUN : executes
    VARIABLE_SET ||--o{ VARIABLE : contains
    USER         ||--o{ RUN : queues
```

Entities reference each other by ID, never by embedded struct. See
[ADR-0005](../decisions/0005-domain-entity-relationships.md).

## Construction

Every entity is built by a validating constructor that is the only supported way
to obtain a valid value. A violated invariant returns a `*ValidationError`
naming the offending field; there is no way to obtain a partially valid entity.

Constructors with up to four arguments are positional (`NewUser`,
`NewOrganization`, `NewProject`). Beyond that they take a params struct
(`NewWorkspace(WorkspaceParams{…})`, `NewVariableSet`, `NewRun`, `NewModule`),
because a call site cannot keep eight positional strings straight.

Shared rules, in `validation.go`:

| Helper | Applies to | Rule |
| --- | --- | --- |
| `validateID` | every ID and foreign key | Non-empty, ≤ 64 chars, `[A-Za-z0-9][A-Za-z0-9._-]*`. |
| `validateIdentifier` | names that appear in URLs | 3–90 chars, same character set. |
| `validateDisplayName` | human-facing names | 1–128 **runes**, spaces allowed, no control characters. |
| `validateOptionalText` | descriptions, messages | May be empty; bounded; no control characters. |

All string input is trimmed before validation, so a trailing newline is stripped
rather than rejected. Control characters *inside* a value are always refused:
a stored name must never be able to forge a log record.

`NewUser` predates these helpers and still only requires a non-empty ID. That
inconsistency is known and harmless — the ID it receives is server-generated.

## Entities

### Organization

The top-level tenant. Everything else belongs to exactly one organization, and
nothing is shared across that boundary implicitly.

| Field | Rule |
| --- | --- |
| `ID` | Well-formed identifier. |
| `Name` | Addressable identifier — it appears in API paths. |
| `Email` | Owner contact; trimmed and lowercased, ≤ 254 chars. |
| `CreatedAt` | Non-zero, stored UTC. |

### Project

Groups workspaces inside an organization. The level at which access is expected
to be granted once authorization exists.

| Field | Rule |
| --- | --- |
| `ID`, `OrganizationID` | Well-formed identifiers. |
| `Name` | Display name — projects are not addressed by name, so spaces are allowed. |
| `Description` | Optional, ≤ 512 runes. |

### Workspace

Where state lives and runs execute. Belongs to a project, and through it to an
organization; both IDs are stored so a workspace can be authorised without a
join.

| Field | Rule |
| --- | --- |
| `ID`, `OrganizationID`, `ProjectID` | Well-formed identifiers. |
| `Name` | Addressable identifier. |
| `TerraformVersion` | `major.minor.patch`, or `latest`. Empty defaults to `latest`; a `v` prefix is normalised away. |
| `ExecutionMode` | `remote`, `local` or `agent`. Empty defaults to `remote`. |
| `AutoApply` | Applies a successful plan without confirmation. |
| `WorkingDirectory` | Optional. Must be relative, use forward slashes, and stay inside the configuration root. |

`WorkingDirectory` is validated on the *cleaned* path, so `infra/../../secrets`
is rejected rather than silently normalised, while `infra/prod/../staging`
resolves to `infra/staging`. This is a path-traversal guard, not a tidiness
rule.

### VariableSet and Variable

A reusable collection of variables owned by an organization. A global set
applies to every workspace in the organization; a non-global set applies where
it is attached.

| Field | Rule |
| --- | --- |
| `ID`, `OrganizationID` | Well-formed identifiers. |
| `Name` | Display name. |
| `Global` | Whether the set applies organization-wide. |
| `Variables` | Each valid; unique per `(category, key)`. Slice is copied on construction. |

A `Variable` is a key/value pair:

| Field | Rule |
| --- | --- |
| `Key` | `[A-Za-z_][A-Za-z0-9_]*`, ≤ 128 chars — an identifier both Terraform and the shell accept. |
| `Category` | `terraform` (an input variable) or `env` (exported into the run's environment). |
| `Sensitive` | Marks a secret. |
| `HCL` | Parses `Value` as an HCL expression. Only valid for a `terraform` variable — an environment variable is always a plain string. |

Uniqueness is per `(category, key)`, so a terraform variable and an environment
variable may share a name. A duplicate within one category returns an error
wrapping `ErrAlreadyExists`.

`NewVariableSet` re-validates every variable it is handed rather than trusting
it: a `Variable` can be built as a zero value without passing through
`NewVariable`.

#### Redaction of sensitive values

A sensitive `Variable` renders as `[REDACTED]` through `fmt` (`%v`, `%s`, `%+v`)
and through `log/slog`, because it implements `fmt.Stringer` and
`slog.LogValuer`. This is the domain's only use of `log/slog`, and it does not
log — it implements a standard-library interface so that leaking a secret takes
a deliberate act.

Two paths still expose the value, both explicit:

- reading the `Value` field, which is what an executor legitimately needs;
- `fmt`'s `%#v`, which prints the Go-syntax representation and by design ignores
  `Stringer`.

Neither can be closed without making the value unreadable to its intended
consumer. The flag guards against accident, not against a caller who means it.
`TestSensitiveVariableGoSyntaxIsNotRedacted` records the `%#v` limitation so it
is not mistaken for a guarantee.

### Run

A single execution of Terraform against a workspace. This is the one entity with
behaviour beyond construction: it owns its lifecycle.

| Field | Rule |
| --- | --- |
| `ID`, `WorkspaceID`, `CreatedBy` | Well-formed identifiers. |
| `Status` | Always starts `pending`; not a constructor parameter. |
| `Message` | Optional operator note. |
| `IsDestroy` | Plans destruction of every managed resource. |
| `AutoApply` | Resolved from the workspace at creation, so changing the workspace later does not alter a queued run. |
| `UpdatedAt` | Moves with every transition. |

```mermaid
stateDiagram-v2
    [*] --> pending
    pending --> planning
    planning --> planned
    planning --> planned_and_finished
    planned --> applying
    planned --> discarded
    applying --> applied

    pending --> canceled
    planning --> canceled
    planned --> canceled
    applying --> canceled

    pending --> errored
    planning --> errored
    planned --> errored
    applying --> errored

    applied --> [*]
    planned_and_finished --> [*]
    discarded --> [*]
    errored --> [*]
    canceled --> [*]
```

The transition table is written once, in `runTransitions`; `Valid` and
`IsTerminal` are derived from it, so a new status cannot be added without
declaring where it can go. `TransitionTo` refuses an illegal move and leaves the
run untouched — no partial mutation.

`TransitionTo` splits its failures by cause: a malformed argument — an unknown
status, a zero timestamp — is a `*ValidationError` (→ 400), while a move that is
simply unavailable from the current status wraps `ErrConflict` (→ 409). The
request is well-formed there; the state is what refuses it.

That split resolves the open question this document previously carried. It was
deferred until a use case exposed transitions over HTTP; `POST
/api/v1/runs/{id}/transition` now does, and deleting a parent that still has
children turned out to need the same semantics. See
[ADR-0006](../decisions/0006-conflict-sentinel.md).

### Module

A private registry entry. Its identity is the triple `namespace/name/provider`,
which is how a configuration refers to it:

```hcl
module "vpc" {
  source  = "acme/vpc/aws"
  version = "1.4.0"
}
```

| Field | Rule |
| --- | --- |
| `ID`, `OrganizationID` | Well-formed identifiers. |
| `Namespace`, `Name`, `Provider` | Lowercase alphanumeric segments joined by single hyphens or underscores — the registry's own rule, and what keeps `Source()` unambiguous. |
| `Versions` | Unique releases, kept sorted oldest first. |

A module with no versions is valid: the registry entry exists before its first
release is published. `AddVersion` performs validation, the uniqueness check and
ordering, and the constructor routes through it, so the two cannot disagree.

Ordering is numeric, not lexical: `1.10.0` follows `1.2.10`.

#### Versioning

`version.go` parses `major.minor.patch`, accepting an optional `v` prefix and
normalising it away, so `v1.2.3` and `1.2.3` are one release.

Pre-release and build metadata (`1.2.3-beta.1`, `1.2.3+build`) are deliberately
**not** supported. Ordering them correctly is real work, nothing in the current
scope publishes one, and accepting them later means changing the parser and
nothing else. This is why the domain has no semantic-versioning dependency.

## Error vocabulary

```go
var (
    ErrNotFound      = errors.New("not found")
    ErrAlreadyExists = errors.New("already exists")
    ErrInvalidInput  = errors.New("invalid input")
    ErrConflict      = errors.New("conflict")
)
```

`ErrAlreadyExists` is specifically a uniqueness violation; `ErrConflict` is a
well-formed request that the resource's current state refuses. Both map to 409
and carry different codes, because the client's next move differs.

These are the terms in which the whole application speaks about failure. Layers
wrap them with `%w` to add context; callers classify with `errors.Is`.

`ValidationError` carries the offending field and unwraps to `ErrInvalidInput`:

```go
type ValidationError struct {
    Field   string
    Message string
}
func (e *ValidationError) Unwrap() error { return ErrInvalidInput }
```

So a single error satisfies both `errors.Is(err, ErrInvalidInput)` — used for
status mapping — and `errors.As(err, &validationErr)` — used to populate the
`details` object of the error envelope.

## Uniqueness

Uniqueness is a property of a collection, not of an entity, so no constructor
checks it. The repository enforces it and returns `ErrAlreadyExists`:

| Entity | Expected unique key |
| --- | --- |
| `User` | `Email`. |
| `Organization` | `Name`, case-insensitively. |
| `Project` | `Name` within an organization. |
| `Workspace` | `Name` within an **organization**, not merely within its project. |
| `VariableSet` | `Name` within an organization. |
| `Module` | `namespace/name/provider` within an organization. |

All of these are enforced by the in-memory adapters today, through the store's
unique-key index.

The two uniqueness rules that *are* in the domain are internal to a single
entity — variable keys within a set, versions within a module — because there
the collection is the entity.

## Deliberate omissions

- **No value objects** for `Email`, `UserID` or similar. A `string` with a
  validating constructor carries the same guarantee here; wrapper types would
  add ceremony without removing a real defect class.
- **No repository interfaces in the domain.** Ports are declared by their
  consumer, `internal/service`. See [ADR-0003](../decisions/0003-repository-boundary.md).
- **No domain events, aggregates or specifications.** Nothing in the current
  scope needs them.
- **No update semantics** on any entity beyond `Run`'s status and `Module`'s
  versions. Renames, re-parenting and variable edits raise their own questions
  (re-validation, uniqueness re-checks, audit) that are better answered against
  a real requirement.
