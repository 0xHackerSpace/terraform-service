# ADR-0006: A conflict is its own sentinel, distinct from a uniqueness violation

Status: Accepted
Date: 2026-08-20

## Context

[SDD 005](../sdd/005-domain-model.md) recorded an open question: an illegal
`Run` status transition returned a `*ValidationError`, so it classified as
`ErrInvalidInput` and answered HTTP 400. That was noted as "arguably a
conflict (409)", deferred until a use case actually exposed transitions over
HTTP.

Building the service and transport layers made it concrete, and produced a
second case of the same shape:

- `POST /api/v1/runs/{id}/transition` with `{"status":"applied"}` on a pending
  run. The body is well-formed and the status is a real one; the run's current
  state is what refuses it.
- `DELETE /api/v1/organizations/{id}` while the organization still has
  projects. The request is entirely valid; the resource's state refuses it.

400 is wrong for both — it tells the client to fix its request, when there is
nothing wrong with the request. The existing `ErrAlreadyExists` already maps to
409, so one option was to reuse it.

## Decision

Add a distinct sentinel, `domain.ErrConflict`, and map it to HTTP 409 with the
code `CONFLICT`.

`ErrAlreadyExists` keeps its narrower meaning — a uniqueness violation — and its
own code, `ALREADY_EXISTS`. Both are 409; they differ in what the client should
do about it.

`Run.TransitionTo` now splits its failures accordingly: a malformed argument (an
unknown status, a zero timestamp) stays a `*ValidationError` → 400, while a move
that is unavailable from the current status wraps `ErrConflict` → 409.

## Alternatives Considered

- **Reuse `ErrAlreadyExists`.** Same status, no new sentinel. It would make the
  error code a lie: nothing "already exists" when a pending run cannot be
  applied, and a client branching on `ALREADY_EXISTS` to mean "pick another
  name" would be misled.
- **Keep returning 400.** Simple, and no change. But it misdirects the caller
  into re-checking a request that was correct, and it makes retry logic wrong:
  409 on a state conflict is retryable after the state changes, 400 never is.
- **A dedicated error type carrying the current and requested state**, so the
  client could see the transition it asked for. More useful in principle, but
  nothing consumes that structure today, and the message already names both.

## Consequences

### Positive

- The API distinguishes "your request is malformed" from "the resource is not
  in a state that allows this", which is the distinction a client actually
  needs.
- The delete guards in the use case layer have a natural error to return, so
  they did not have to invent one.
- The open question in SDD 005 is closed with evidence rather than guessed at
  in advance.

### Negative

- One more sentinel in the vocabulary, and one more code clients may need to
  handle. Both 409s share a status, so a client that only reads the status is
  unaffected.
- The `Run.TransitionTo` contract changed: callers asserting `ErrInvalidInput`
  for an illegal move now need `ErrConflict`. The domain tests were updated in
  the same commit.

## References

- [SDD 005 — Domain Model](../sdd/005-domain-model.md#run)
- [SDD 004 — API Specification](../sdd/004-api-specification.md#error-codes)
- `internal/domain/errors.go`, `internal/transport/http/response/errors.go`
