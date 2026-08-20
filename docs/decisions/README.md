# Architecture Decision Records

An ADR records a decision that shapes the system, together with the context that
made it reasonable. The value is in the *why*: code shows what was chosen, an
ADR explains what it was chosen over, and what that costs.

## When to write one

Write an ADR when a decision:

- constrains how future code must be written (a dependency-direction rule);
- introduces or removes a dependency;
- picks between viable alternatives with real trade-offs;
- would otherwise be re-litigated in six months by someone without the context.

Do **not** write one for routine implementation choices — a helper's name, a
struct's shape, whether to use a map or a slice. Those belong in the code.

## Process

1. Copy the template below into `NNNN-short-title.md`, numbering sequentially
   from the highest existing file.
2. Open it as `Proposed` if it needs discussion; small, obvious decisions may go
   straight to `Accepted`.
3. Reference it from the affected SDD document, and from the code comment where
   the constraint bites, if one helps.
4. Note it in [../memory/project-memory.md](../memory/project-memory.md) when it
   changes the current state.

## Status values

| Status | Meaning |
| --- | --- |
| `Proposed` | Under discussion; not yet binding. |
| `Accepted` | In force. The codebase reflects it. |
| `Deprecated` | No longer applied; nothing replaced it. |
| `Superseded` | Replaced by a later ADR, which must be named. |
| `Rejected` | Considered and declined. Kept so it is not proposed again. |

## Amending decisions

ADRs are never deleted or rewritten to match a new decision — the history is the
point. When a decision changes, write a new ADR and update the old one's header:

```
Status: Superseded by ADR-0010
```

## Index

| ADR | Title | Status |
| --- | --- | --- |
| [0001](0001-use-fiber.md) | Use Fiber as the HTTP framework | Accepted |
| [0002](0002-explicit-dependency-injection.md) | Explicit dependency injection | Accepted |
| [0003](0003-repository-boundary.md) | Repository ports declared by their consumer | Accepted |
| [0004](0004-structured-logging.md) | Structured logging with log/slog | Accepted |
| [0005](0005-domain-entity-relationships.md) | Flat entity references and where behaviour lives | Accepted |
| [0006](0006-conflict-sentinel.md) | A conflict is its own sentinel, distinct from a uniqueness violation | Accepted |
| [0007](0007-referential-integrity-in-use-cases.md) | Referential integrity in the use case layer, behind function-typed ports | Accepted |
| [0008](0008-immutable-request-strings.md) | Request strings are copied, not borrowed | Accepted |

## Template

```markdown
# ADR-XXXX: Decision Title

Status: Proposed | Accepted | Deprecated | Superseded by ADR-YYYY | Rejected
Date: YYYY-MM-DD

## Context

What problem or need prompted the decision? What constraints applied?

## Decision

What was decided, stated plainly.

## Alternatives Considered

What else was viable, and why it was not chosen.

## Consequences

### Positive
- ...

### Negative
- ...

## References

Related documents, ADRs, or code.
```
