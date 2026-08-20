# 007 — Operational Requirements

Status: Accepted · Last updated: 2026-08-20

## Configuration

Every setting comes from an environment variable, is read exactly once by
`internal/config.Load`, and is validated before anything else starts. Invalid
values abort startup, and all of them are reported at once via `errors.Join`, so
one restart reveals every problem rather than one per attempt.

| Variable | Default | Valid values | Purpose |
| --- | --- | --- | --- |
| `APP_ENV` | `development` | `development`, `staging`, `production` | Environment label; surfaced in logs. |
| `HTTP_HOST` | `0.0.0.0` | non-empty | Bind address. |
| `HTTP_PORT` | `8080` | 1–65535 | Bind port. |
| `HTTP_READ_TIMEOUT` | `10s` | positive duration | Max time to read a request. |
| `HTTP_WRITE_TIMEOUT` | `10s` | positive duration | Max time to write a response. |
| `HTTP_IDLE_TIMEOUT` | `60s` | positive duration | Keep-alive idle timeout. |
| `HTTP_SHUTDOWN_TIMEOUT` | `15s` | positive duration | Drain budget on shutdown. |
| `HTTP_BODY_LIMIT_BYTES` | `1048576` | positive integer | Max request body; over it returns 413. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` | Minimum level. Case-insensitive. |
| `LOG_FORMAT` | `json` | `json`, `text` | Handler selection. `text` suits local work. |

`.env.example` documents the set. `.env` is git-ignored and is never read by the
process itself — the runtime (shell, Compose, orchestrator) supplies the
environment. No package outside `internal/config` calls `os.Getenv`.

## Logging

`log/slog` with a JSON handler by default, written to stdout — the container
convention: the process does not manage log files or rotation.

Every request produces exactly one access log:

```json
{"time":"2026-08-20T01:29:24.570Z","level":"INFO","msg":"http request",
 "request_id":"41fe6dec-…","method":"POST","path":"/api/v1/users",
 "status":201,"duration_ms":0.051,"client_ip":"127.0.0.1"}
```

- 2xx/3xx log at INFO, 4xx at WARN, 5xx at ERROR.
- The logged status is derived from the error when one is present, so it always
  matches what the client received.
- `error` carries the internal cause and appears in logs only — never in a
  response body.
- Recovered panics log the message and the stack trace at ERROR.

The logger is passed explicitly; there is no package-level global. A
request-scoped logger carrying `request_id` travels in the `context.Context`, so
service and repository code can log correlated lines without importing anything
HTTP-related.

Sensitive data: no request body, header or credential is logged. An inbound
`X-Request-ID` is character-validated and length-bounded before it reaches a log
line or a response header, so it cannot be used for log injection.

## Health and readiness

| Endpoint | Question | Depends on |
| --- | --- | --- |
| `GET /health` | Is the process alive? | Nothing. |
| `GET /ready` | Can it serve traffic? | Every registered `handler.ReadinessCheck`. |

Keeping liveness free of dependency checks is deliberate: a database outage
should not cause an orchestrator to restart healthy pods. Readiness is the
endpoint that removes an instance from rotation.

Registering a check is one line in `app.New`:

```go
handler.NewHealthHandler(handler.ReadinessCheck{
    Name:  "database",
    Check: db.PingContext,
})
```

A failing check yields 503 and reports the check name with `"unavailable"`; the
underlying error is logged, not returned.

## Graceful shutdown

`signal.NotifyContext` observes SIGINT and SIGTERM. On cancellation `App.Run`
calls `ShutdownWithTimeout(HTTP_SHUTDOWN_TIMEOUT)`: the listener stops accepting
connections, in-flight requests finish, then the process exits 0. A listener
error is surfaced instead of being swallowed, so a bind failure is a non-zero
exit rather than a silent hang.

Deployment note: `HTTP_SHUTDOWN_TIMEOUT` should be shorter than the
orchestrator's termination grace period (`terminationGracePeriodSeconds` in
Kubernetes, `stop_grace_period` in the provided Compose file, set to 20s against
the 15s default) so the drain completes before SIGKILL.

## Containerization

Multi-stage build:

1. `golang:1.24-alpine` — dependencies are downloaded in their own layer, then
   the binary is built with `CGO_ENABLED=0 -trimpath -ldflags="-s -w"`.
2. `gcr.io/distroless/static-debian12:nonroot` — the runtime image contains the
   binary and nothing else: no shell, no package manager, no toolchain.

The container runs as uid/gid 65532. `APP_ENV=production` and JSON logging are
the image defaults.

Because the image has no shell, a `HEALTHCHECK` shelling out to `curl` is not
possible; liveness and readiness are probed by the orchestrator over HTTP
against `/health` and `/ready`.

## Security posture

Implemented today:

- Request bodies bounded (`HTTP_BODY_LIMIT_BYTES`, default 1 MiB) → 413.
- Read, write and idle timeouts configured on the server.
- Input validated in the domain before it reaches any adapter.
- Internal detail never returned: 5xx bodies are a fixed generic message, and
  recovered panics never reach the client.
- Response headers: `nosniff`, `DENY`, `no-referrer`, and a `default-src 'none'`
  CSP. The Fiber `Server` header is suppressed.
- Inbound `X-Request-ID` is sanitised before use.
- Non-root, shell-less runtime image.
- `.env` is git-ignored; no secret is committed.

Not implemented, by design: authentication, authorization, rate limiting, CORS,
TLS termination (expected at the ingress). The router marks where authentication
middleware attaches to the `v1` group.

## Future observability

Not present, and no dependency has been added for them. The seams:

- **Metrics** — a Prometheus middleware in the chain, registry built in
  `app.New`, exposed on a separate port or a `/metrics` route.
- **Tracing** — an OpenTelemetry middleware; the context already flows to the
  repository, so spans would nest without touching the service layer.
- **OpenAPI** — [004-api-specification.md](004-api-specification.md) is the
  current contract; generating a spec would be a transport-layer concern.
