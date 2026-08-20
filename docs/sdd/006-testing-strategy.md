# 006 — Testing Strategy

Status: Accepted · Last updated: 2026-08-20

## Principles

- The standard `testing` package only. No assertion library, no mocking
  framework, no test-suite runner — none of them would remove enough boilerplate
  to justify a dependency.
- Table-driven tests wherever a behaviour has variants.
- Tests are external (`package foo_test`), so they exercise the public surface a
  caller actually sees.
- No test touches the network beyond loopback, the clock, or the filesystem.
  The suite is deterministic and runs offline.
- Every test runs under `-race` in `make test`.

## Test boundaries

| Layer | What is exercised | What is substituted |
| --- | --- | --- |
| `domain` | Invariants of every constructor, the run lifecycle, module version ordering, secret redaction, error wrapping. | Nothing. |
| `repository/memory` | Store mechanics once (CRUD, ordering, cancellation, concurrency); per-adapter, only what each configures differently — scoped uniqueness, parent filters, counts, deep copies. | Nothing. |
| `service` | Use-case rules, referential integrity, inheritance, delete guards, error wrapping. | `IDGenerator` and `Clock` injected for determinism; closures for `ExistsFunc`/`Dependents` failure paths; the real memory adapters otherwise. |
| `transport/http` | Routing, DTO binding, status and error mapping, middleware, headers, logging, the whole entity graph. | `handler.UserUseCases` stub for transport-only behaviour; the fully wired application for the Terraform resources. |
| `app` | Wiring, graceful shutdown, listener failure. | Nothing; a real listener on an ephemeral port. |
| `config` | Defaults, overrides, validation, combined error reporting. | `t.Setenv`. |
| `observability` | Level filtering, JSON and text handlers, logger context round-trip and fallbacks. | A `bytes.Buffer` as the log sink. |

## Substitution strategy

Doubles are hand-written and tiny, and are only introduced where a real
architectural boundary already exists:

- `failingRepository` in `service` — four one-line methods returning a fixed
  error, to prove the service wraps rather than swallows.
- `stubUseCases` in `transport/http` — function fields, so each test supplies
  only the behaviour it needs.

Where the real implementation is cheap and deterministic, it is preferred over a
double: handler tests mostly run against the real `UserService` backed by the
real in-memory repository, which is why the CRUD flow test is meaningful.

## HTTP testing

Requests are built with `net/http/httptest` and driven through Fiber's
`app.Test(req, -1)`, which exercises the whole chain — middleware, routing,
handler, error handler — in-process, with no socket.

Two cases need a real loopback listener because they concern behaviour Fiber
applies while reading the connection rather than while handling a request:

- `TestBodyLimitIsEnforced` — the 413 is produced during body read.
- `TestRunShutsDownGracefullyOnContextCancellation` — shutdown is a listener
  property.

Both bind `127.0.0.1:0` and clean up after themselves.

## Testing unexported helpers

The domain's validation and version helpers are unexported and are exercised
through the constructors that use them, from an external `domain_test` package
— which is also how callers meet them. `assertValidationError` is the shared
helper: every domain failure must wrap `ErrInvalidInput` and name a field, so
one assertion covers both halves of the contract.

`TestSensitiveVariableGoSyntaxIsNotRedacted` is deliberately unusual: it records
a limitation rather than a guarantee, and skips if `%#v` ever stops exposing the
value.

## Integration-shaped transport tests

The Terraform resources are tested through the **fully wired application**
(`app.New`), not against stubs. That is deliberate: the entity graph only holds
together when routing, handlers, use cases and adapters agree, and that seam is
exactly where the interesting defects live. The `client` and `fixture` helpers
in `terraform_test.go` build an organization → project → workspace chain in a
few lines, so each test states its own scenario.

Stub-based handler tests remain for transport-only behaviour — error mapping,
middleware, headers — where a real service would add nothing.

## Notable regression tests

Both of these exist because running the service found a real defect, and both
fail against the code as it was.

`TestAccessLogReportsTheMappedStatus` — Fiber invokes the error handler *above*
the middleware chain, so the logging middleware saw the not-yet-written response
status and logged `200 / INFO` for every failure. It asserts the logged status
and level for success, 4xx and 5xx by decoding the JSON log stream.

`TestPathParametersSurviveLaterRequests` — Fiber returns strings pointing into
fasthttp's recycled request buffer, so an organization ID read from the path and
stored on a project was later overwritten by another request's bytes. The test
is shaped by the bug: it creates the entity chain, issues unrelated traffic to
recycle the buffers, and only then re-reads the entities. A test that asserted
right after creation would have passed. See
[ADR-0008](../decisions/0008-immutable-request-strings.md).

## Coverage expectations

Coverage is a signal, not a target. The standard is behavioural: every
acceptance criterion in [002-requirements.md](002-requirements.md) names the
test that verifies it, and every error-mapping branch has a case.

`make test-cover` reports the current total, which is **90.9%** of statements.

It passes `-coverpkg=./...` deliberately: the transport subpackages
(`handler`, `middleware`, `response`) are exercised by tests that live in
`internal/transport/http`, and without cross-package attribution Go reports them
as 0% and the total as roughly 54%. `cmd/api` is uncovered by design — it is
wiring, and `internal/app` covers the composition it performs.

## Commands

```sh
make test          # go test -race ./...
make test-cover    # coverage profile plus a total, cross-package attributed
go test -run TestErrorMapping ./internal/transport/http/
```

## When adding a feature

1. Add or update the acceptance criteria in
   [002-requirements.md](002-requirements.md).
2. Write the test at the lowest layer that can express the rule.
3. Add a transport test only if the behaviour is visible over HTTP.
4. Run `make check` (fmt, vet, lint, test) before committing.
