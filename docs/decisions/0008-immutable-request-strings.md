# ADR-0008: Request strings are copied, not borrowed

Status: Accepted
Date: 2026-08-20

## Context

Fiber is built on fasthttp, which reuses its request buffers between requests.
Strings returned by `c.Params`, `c.Query` and `c.Get` point *into* that buffer.
They are valid for the life of the handler and no longer.
[ADR-0001](0001-use-fiber.md) recorded this as a known consequence of choosing
Fiber, in the abstract.

Building the nested resources turned it into a live defect. `Project.Create`
read the organization ID from the path and passed it down to be stored on the
entity:

```go
service.CreateProjectInput{OrganizationID: c.Params(paramOrganizationID), ...}
```

The project was created correctly and the response looked right. A few requests
later the stored value had become `8e4-fa9d-43b2-ac03-36564a6e6d2d/work` —
fragments of the organization ID overwritten by a later request's path. Creating
a workspace under that project then failed with a validation error naming an
organization ID nobody had ever sent.

This is silent data corruption. It appears only after unrelated traffic, so no
single-request test sees it, and the layer that suffers it is nowhere near the
layer that caused it.

## Decision

Set `Immutable: true` in the Fiber configuration, so every string taken from the
request context is a copy.

The alternative — copying at each call site — was rejected as a safety property
that depends on remembering. This bug was written by someone who had read and
written the warning in ADR-0001; per-site discipline is not a control.

`TestPathParametersSurviveLaterRequests` locks the behaviour in. It creates the
entity chain, issues unrelated traffic to recycle the buffers, and only then
re-reads the entities. It fails against the unfixed configuration.

## Alternatives Considered

- **`strings.Clone` (or `utils.CopyString`) at each use site.** No global cost,
  and it makes the copy visible. It also has to be repeated in every handler
  that stores a parameter, forever, including in handlers not yet written. The
  failure mode of forgetting is silent corruption discovered in production.
- **Copy inside the service layer instead.** Moves the same discipline one layer
  down and makes the service responsible for a transport concern it should know
  nothing about.
- **Only copy parameters that get stored.** Requires knowing, at the point of
  reading, whether the value outlives the request — which is exactly the
  judgement that failed here.

## Consequences

### Positive

- The entire class of bug is closed once, at the boundary that creates it.
- Handlers can pass request values into use cases without ceremony, which is
  what every handler in the project already does.
- A future handler cannot reintroduce the defect by omission.

### Negative

- Every `c.Params`/`c.Query`/`c.Get` allocates a copy, where before it returned
  a view into the buffer. For a JSON API whose handlers immediately marshal a
  response, this is not a meaningful cost — but it is a real one, and anyone
  tempted to remove the flag for throughput should read this ADR and the test
  before doing so.
- The safety is invisible at the call site: nothing in a handler shows why the
  value is safe to keep. Hence this record, and the comment on the config.

## References

- [ADR-0001 — Use Fiber as the HTTP framework](0001-use-fiber.md)
- `internal/transport/http/router.go`, `TestPathParametersSurviveLaterRequests`
- Fiber documentation, "Zero Allocation"
