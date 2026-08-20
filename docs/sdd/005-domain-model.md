# 005 — Domain Model

Status: Accepted · Last updated: 2026-08-20

The domain layer (`internal/domain`) holds entities, their invariants and the
error vocabulary of the application. It imports the standard library only: no
Fiber, no `net/http`, no JSON tags, no storage concepts. Persistence and wire
shapes are the responsibility of the adapters.

## Entities

### User

```go
type User struct {
    ID        string
    Name      string
    Email     string
    CreatedAt time.Time
}
```

| Field | Meaning |
| --- | --- |
| `ID` | Unique identity, opaque to the domain. Currently a UUIDv4 assigned by the service. |
| `Name` | Display name as supplied, trimmed. |
| `Email` | Contact address, normalised to lowercase. |
| `CreatedAt` | Instant of creation, stored in UTC. |

#### Invariants

Enforced by `NewUser`, which is the only supported way to construct a valid
`User`:

1. `ID` is non-empty.
2. `Name` is non-empty after trimming and at most 128 characters.
3. `Email` is at most 254 characters (RFC 5321 forward-path limit) and matches
   `local@domain.tld`.
4. `Email` is trimmed and lowercased — it is the natural key, so it must
   normalise before any uniqueness comparison.
5. `CreatedAt` is non-zero and stored as UTC.

A violated invariant returns a `*ValidationError` naming the field. There is no
way to obtain a partially valid `User` from the constructor.

#### Uniqueness

`Email` is unique across users. The domain states the rule; enforcement belongs
to the repository, because uniqueness is a property of the collection rather
than of a single entity. The in-memory adapter maintains a secondary index for
it and returns `ErrAlreadyExists`; a SQL adapter would use a unique constraint
and map the driver's violation onto the same sentinel.

#### Lifecycle

Create → read → delete. There is no update use case: none is required today, and
adding a rename or an email change would raise its own questions (re-validation,
uniqueness re-check, audit) better answered against a real requirement.

## Error vocabulary

```go
var (
    ErrNotFound      = errors.New("not found")
    ErrAlreadyExists = errors.New("already exists")
    ErrInvalidInput  = errors.New("invalid input")
)
```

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

## Deliberate omissions

- **No value objects** for `Email` or `UserID`. A `string` with a validating
  constructor carries the same guarantee here; wrapper types would add ceremony
  without removing a real defect class.
- **No repository interface in the domain.** Ports are declared by their
  consumer, `internal/service`. See
  [ADR-0003](../decisions/0003-repository-boundary.md).
- **No domain events, aggregates or specifications.** Nothing in the current
  scope needs them.
