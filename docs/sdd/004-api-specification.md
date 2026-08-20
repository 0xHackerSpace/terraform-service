# 004 — API Specification

Status: Accepted · Last updated: 2026-08-20

Base URL (local): `http://localhost:8080`
API prefix: `/api/v1`. Operational endpoints live outside it: they are part of
the runtime contract with the orchestrator, not of the public API.

All request and response bodies are `application/json`.

## Common behaviour

### Headers

| Header | Direction | Notes |
| --- | --- | --- |
| `X-Request-ID` | request (optional) | Reused when it matches `[A-Za-z0-9._-]{1,64}`; otherwise replaced. |
| `X-Request-ID` | response | Always present. |
| `X-Content-Type-Options: nosniff` | response | Always. |
| `X-Frame-Options: DENY` | response | Always. |
| `Referrer-Policy: no-referrer` | response | Always. |
| `Content-Security-Policy` | response | `default-src 'none'; frame-ancestors 'none'`. |

### Error envelope

Every failure — including unmatched routes and framework errors — responds with:

```json
{
  "error": {
    "code": "USER_NOT_FOUND_EXAMPLE",
    "message": "human readable, safe to display",
    "request_id": "0f9c1a2b-…",
    "details": { "field": "why it failed" }
  }
}
```

`details` is present only for validation failures. Internal causes are never
included.

### Error codes

| Code | Status | Raised when |
| --- | --- | --- |
| `INVALID_INPUT` | 400 | Malformed JSON or a failed domain invariant. |
| `BAD_REQUEST` | 400 | Framework-level client error without a more specific code. |
| `NOT_FOUND` | 404 | Unknown resource id, or an unmatched route. |
| `METHOD_NOT_ALLOWED` | 405 | Route exists, method does not. |
| `ALREADY_EXISTS` | 409 | Uniqueness violation (currently: email). |
| `PAYLOAD_TOO_LARGE` | 413 | Body exceeds `HTTP_BODY_LIMIT_BYTES`. |
| `INTERNAL_ERROR` | 500 | Unclassified failure or a recovered panic. |

## Operational endpoints

### `GET /health`

Liveness. Never touches an external system.

- **200** — `{"status":"ok"}`

```sh
curl -i http://localhost:8080/health
```

### `GET /ready`

Readiness. Runs every registered dependency check.

- **200** — `{"status":"ok"}`; with checks registered, a `checks` object maps
  each name to `"ok"`.
- **503** — `{"status":"unavailable","checks":{"database":"unavailable"}}`

No checks are registered today, so the endpoint currently answers 200 whenever
the process is up.

```sh
curl -s http://localhost:8080/ready
```

## Users

### `POST /api/v1/users`

Request:

```json
{ "name": "Ada Lovelace", "email": "ada@example.com" }
```

| Field | Type | Constraints |
| --- | --- | --- |
| `name` | string | Required. Trimmed. 1–128 characters. |
| `email` | string | Required. Trimmed, lowercased. ≤ 254 characters. Must contain a local part, `@`, and a dotted domain. |

Unknown fields are ignored. `id` and `created_at` are server-assigned; a client
value for them has no effect.

Responses:

- **201** — the created user.
- **400** `INVALID_INPUT` — malformed JSON (`details.body`) or a failed field
  constraint (`details.<field>`).
- **409** `ALREADY_EXISTS` — the email is already registered.
- **413** `PAYLOAD_TOO_LARGE` — body over the limit.

```sh
curl -s -X POST http://localhost:8080/api/v1/users \
  -H 'Content-Type: application/json' \
  -d '{"name":"Ada Lovelace","email":"ada@example.com"}'
```

```json
{
  "id": "54eb7a11-df77-4f9a-9702-aaadc0b1d620",
  "name": "Ada Lovelace",
  "email": "ada@example.com",
  "created_at": "2026-08-20T01:29:24.570499513Z"
}
```

### `GET /api/v1/users`

Returns every user, ordered by `created_at` ascending with `id` as tie-breaker.
The collection is wrapped in an object so pagination metadata can be added later
without a breaking change. An empty collection serialises as `[]`.

- **200** — `{"users":[ … ]}`

```sh
curl -s http://localhost:8080/api/v1/users
```

### `GET /api/v1/users/{id}`

- **200** — the user.
- **404** `NOT_FOUND` — unknown id.

```sh
curl -s http://localhost:8080/api/v1/users/54eb7a11-df77-4f9a-9702-aaadc0b1d620
```

### `DELETE /api/v1/users/{id}`

- **204** — deleted, empty body.
- **404** `NOT_FOUND` — unknown id. The operation is intentionally *not*
  idempotent: a client deleting a stale id should learn that it no longer exists.

Deleting a user releases its email for reuse.

```sh
curl -i -X DELETE http://localhost:8080/api/v1/users/54eb7a11-df77-4f9a-9702-aaadc0b1d620
```

## User representation

| Field | Type | Notes |
| --- | --- | --- |
| `id` | string | UUIDv4, server-generated. |
| `name` | string | As submitted, trimmed. |
| `email` | string | Normalised to lowercase. |
| `created_at` | string | RFC 3339, UTC. |

## Not implemented

`PUT`/`PATCH` on users, pagination, filtering, authentication. See
[001-project-overview.md](001-project-overview.md#non-goals).
