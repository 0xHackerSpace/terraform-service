# ADR-0004: Structured logging with log/slog

Status: Accepted
Date: 2026-08-20

## Context

The service needs machine-parseable logs: one access record per request,
correlation across layers, level-based filtering, and no leakage of internal
detail into responses. It also needs the service and repository layers to be
able to log without importing anything HTTP-related.

## Decision

Use `log/slog` from the standard library, with a JSON handler by default and a
text handler available via `LOG_FORMAT=text` for local work. Logs go to stdout.

- The logger is constructed once in `cmd/api` and passed explicitly. There is no
  package-level global and no `Logger` interface — `*slog.Logger` is already an
  abstraction over its handler.
- The logging middleware derives a request-scoped logger carrying `request_id`
  and places it in the request `context.Context`
  (`observability.ContextWithLogger`), so lower layers can log correlated lines
  through `observability.LoggerFromContext`.
- Each request emits exactly one access log: `request_id`, `method`, `path`,
  `status`, `duration_ms`, `client_ip`, and `error` when one occurred.
- Severity follows the outcome: 2xx/3xx INFO, 4xx WARN, 5xx ERROR.
- Error causes are logged and never returned to the client.

## Alternatives Considered

- **zerolog / zap.** Both are excellent and measurably faster in allocation-heavy
  benchmarks. Neither was measured against this service's load, and adopting one
  would add a dependency and a bespoke logging vocabulary to a project whose
  standard is to prefer the standard library. `slog`'s handler interface leaves
  the door open: swapping in a zap-backed `slog.Handler` later would not change
  a single call site.
- **`log` from the standard library.** No structure, no levels. Insufficient.
- **A project-defined `Logger` interface.** Would allow substituting the logger
  in tests, but tests already do that by pointing `slog` at an
  `io.Discard`/`bytes.Buffer` handler — which is also how the access-log
  regression test asserts its output.

## Consequences

### Positive

- No dependency; the logging vocabulary is the one every Go developer already
  knows.
- Handlers are swappable, so the format decision is not load-bearing.
- Request correlation reaches every layer without spreading HTTP types.
- The access log is assertable in tests by decoding the JSON stream.

### Negative

- `slog` allocates more than the specialised libraries under heavy load. If that
  ever shows up in a profile, the handler can be replaced without touching call
  sites.
- Passing the logger explicitly is more verbose than a global — accepted, since
  it keeps tests parallel-safe and dependencies visible.
- Retrieving a logger from the context is a lookup that can miss;
  `LoggerFromContext` therefore takes an explicit fallback.

## References

- [SDD 007 — Operational Requirements](../sdd/007-operational-requirements.md#logging)
- `internal/observability/logger.go`, `internal/transport/http/middleware/logging.go`
