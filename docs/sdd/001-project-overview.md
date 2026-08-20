# 001 — Project Overview

Status: Accepted · Last updated: 2026-08-20

## Purpose

`terraform-service` is a Go REST API built on Fiber. This document set describes
the service as it exists today: a production-shaped foundation — configuration,
observability, error handling, lifecycle management and tests — with a `User`
resource that exercises every architectural boundary end to end, and a modelled
domain for a Terraform collaboration platform.

## Problem statement

Starting a Go service usually means re-deciding the same questions: where
configuration is read, how errors become HTTP responses, how a request is
correlated across layers, how the process shuts down without dropping traffic.
Answering them late produces inconsistency; answering them with a framework
produces lock-in. This project answers them once, explicitly, with the standard
library wherever it suffices.

## Scope

In scope today:

- HTTP API with a versioned prefix (`/api/v1`) and operational endpoints.
- CRUD-shaped use cases for `User` (create, get, list, delete).
- The Terraform platform itself, served end to end: `Organization`, `Project`,
  `Workspace`, `VariableSet`, `Run` and `Module`, each with a use case, a
  repository adapter and HTTP endpoints. See
  [004-api-specification.md](004-api-specification.md).
- Referential integrity and delete guards in the use case layer, so nothing is
  orphaned and no child names a parent that does not exist.
- Environment-based configuration validated at startup.
- Structured logging with request correlation.
- Centralized error mapping with a stable error envelope.
- Graceful shutdown on SIGINT/SIGTERM.
- In-memory persistence adapter.
- Unit and transport-level tests, a container image, and a Makefile.

## Non-goals

These are deliberately absent; each would be added against a real requirement,
not in anticipation of one.

- Authentication and authorization. The router has a marked seam for it
  (see [003-architecture.md](003-architecture.md)).
- A durable datastore. The `UserRepository` port exists precisely so one can be
  added without touching the service or the domain.
- Update semantics (`PUT`/`PATCH`) — not required by any current use case.
- Membership between users and organizations. `created_by` on a run is a
  free-form user ID; there is no ownership model yet.
- Cascade delete. A parent with children is refused, not emptied — runs record
  changes to real infrastructure, so the caller walks the tree deliberately.
- Metrics, tracing and OpenAPI generation. See
  [007-operational-requirements.md](007-operational-requirements.md).
- Pagination and filtering on the collection endpoint. The list response is
  already an object so these can be added without a breaking change.

## Stakeholders

| Role | Interest |
| --- | --- |
| Service developers | Add resources and adapters without re-deciding structure. |
| Platform / SRE | Health and readiness probes, structured logs, clean shutdown, small image. |
| Future maintainers (human or agent) | Understand the current state from this repository alone. |

## Technology

| Concern | Choice | Rationale |
| --- | --- | --- |
| Language | Go 1.24 | — |
| HTTP framework | Fiber v2 | [ADR-0001](../decisions/0001-use-fiber.md) |
| Logging | `log/slog` (stdlib) | [ADR-0004](../decisions/0004-structured-logging.md) |
| Configuration | `os.LookupEnv` + stdlib parsing | No dependency earns its place here. |
| Identifiers | `github.com/google/uuid` | Already in Fiber's dependency tree, so using it directly adds no module to the build. |
| Tests | `testing`, `net/http/httptest`, `app.Test` | No assertion or mocking framework. |
| Container | Multi-stage build onto distroless `nonroot` | No shell or toolchain at runtime. |

Direct module dependencies: **two** — `github.com/gofiber/fiber/v2` and
`github.com/google/uuid`. The latter adds nothing to the build graph: Fiber
already requires it, so it is a direct *require* rather than an extra module.

## High-level architecture

```mermaid
flowchart LR
    Client --> Transport["Transport (Fiber)"]
    Transport --> Service["Service / use cases"]
    Service --> Port["UserRepository (port)"]
    Port --> Adapter["memory adapter"]
    Service --> Domain
    Transport -.-> Domain
```

Dependencies point inwards. Fiber is imported only under
`internal/transport/http`. Details in [003-architecture.md](003-architecture.md).
