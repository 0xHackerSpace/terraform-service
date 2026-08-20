# 004 — API Specification

Status: Accepted · Last updated: 2026-08-20

Base URL (local): `http://localhost:8080`
API prefix: `/api/v1`. Operational endpoints live outside it: they are part of
the runtime contract with the orchestrator, not of the public API.

All request and response bodies are `application/json`.

## Resource shape

Collections are nested under their parent, because a project only makes sense
within an organization. Individual resources are addressed by their own ID at
the top level, so a client holding an ID never has to remember its ancestry.

```
/organizations                                  list, create
/organizations/{organization_id}                get, delete
/organizations/{organization_id}/projects       list, create
/organizations/{organization_id}/variable-sets  list, create
/organizations/{organization_id}/modules        list, create
/projects/{project_id}                          get, delete
/projects/{project_id}/workspaces               list, create
/workspaces/{workspace_id}                      get, delete
/workspaces/{workspace_id}/runs                 list, create
/runs/{run_id}                                  get
/runs/{run_id}/transition                       advance status
/variable-sets/{variable_set_id}                get, delete
/modules/{module_id}                            get, delete
/modules/{module_id}/versions                   publish
/users, /users/{id}                             list, create, get, delete
```

A parent ID never appears in a request body when it is already in the path.
Values a child inherits are never accepted from the client — see
[Inherited fields](#inherited-fields).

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
    "code": "NOT_FOUND",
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
| `NOT_FOUND` | 404 | Unknown resource id, a parent that does not exist, or an unmatched route. |
| `METHOD_NOT_ALLOWED` | 405 | Route exists, method does not. |
| `ALREADY_EXISTS` | 409 | Uniqueness violation — a name, a registry source, a module version. |
| `CONFLICT` | 409 | The request is valid but the resource's state refuses it: an illegal run transition, or deleting a parent that still has children. See [ADR-0006](../decisions/0006-conflict-sentinel.md). |
| `PAYLOAD_TOO_LARGE` | 413 | Body exceeds `HTTP_BODY_LIMIT_BYTES`. |
| `INTERNAL_ERROR` | 500 | Unclassified failure or a recovered panic. |

`ALREADY_EXISTS` and `CONFLICT` share a status and differ in what the client
should do: pick another name, versus change the resource's state first.

### Inherited fields

Some fields are derived by the server and rejected as input, so a caller cannot
create an inconsistent record:

| Resource | Field | Source |
| --- | --- | --- |
| Workspace | `organization_id` | The project named in the path. |
| Run | `auto_apply` | The workspace, read when the run is queued. |
| Run | `status` | Always `pending` at creation. |
| All | `id`, `created_at` | Server-assigned. |

### Deletion and referential integrity

Creating a child under a parent that does not exist returns **404**. Deleting a
parent that still has children returns **409 `CONFLICT`**, naming the
collection in the way:

```json
{"error":{"code":"CONFLICT","message":"resource is not in a state that allows this operation","request_id":"…"}}
```

| Deleting | Refused while it has |
| --- | --- |
| Organization | projects, variable sets, or modules |
| Project | workspaces |
| Workspace | runs |

Nothing cascades: runs record changes to real infrastructure, so the caller
walks the tree deliberately. Variable sets, modules, users and runs have no
children. Runs are never deleted.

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

## Organizations

The top-level tenant. `name` is addressable, so it is narrow: 3–90 characters of
letters, digits, hyphens, underscores and dots, starting alphanumeric. It is
unique case-insensitively.

### `POST /api/v1/organizations`

```sh
curl -s -X POST http://localhost:8080/api/v1/organizations \
  -H 'Content-Type: application/json' \
  -d '{"name":"acme-corp","email":"ops@acme.com"}'
```

```json
{
  "id": "326a0726-264c-4045-b0ba-71c2148e3f5c",
  "name": "acme-corp",
  "email": "ops@acme.com",
  "created_at": "2026-08-20T02:33:15.34Z"
}
```

- **201** — created. **400** invalid name or email. **409** name taken.

### `GET /api/v1/organizations`

- **200** — `{"organizations":[ … ]}`, oldest first.

### `GET|DELETE /api/v1/organizations/{organization_id}`

- **200** / **204** — found / deleted.
- **404** unknown. **409** still has projects, variable sets or modules.

## Projects

Group workspaces. `name` is a display name — spaces are allowed — unique within
its organization, case-insensitively.

### `POST /api/v1/organizations/{organization_id}/projects`

```sh
curl -s -X POST http://localhost:8080/api/v1/organizations/$ORG/projects \
  -H 'Content-Type: application/json' \
  -d '{"name":"Platform Infra","description":"shared networking"}'
```

| Field | Type | Constraints |
| --- | --- | --- |
| `name` | string | Required. 1–128 runes, no control characters. |
| `description` | string | Optional, ≤ 512 runes. |

- **201** — created. **400** invalid. **404** unknown organization. **409** name taken.

### `GET /api/v1/organizations/{organization_id}/projects`

- **200** — `{"projects":[ … ]}`. **404** unknown organization — an empty list
  therefore always means "none yet".

### `GET|DELETE /api/v1/projects/{project_id}`

- **200** / **204**. **404** unknown. **409** still has workspaces.

## Workspaces

Hold state and execute runs. `name` is addressable and unique **within the
organization**, not merely within the project.

### `POST /api/v1/projects/{project_id}/workspaces`

```sh
curl -s -X POST http://localhost:8080/api/v1/projects/$PRJ/workspaces \
  -H 'Content-Type: application/json' \
  -d '{"name":"production-network","terraform_version":"v1.9.5","auto_apply":true,"working_directory":"./infra/prod"}'
```

| Field | Type | Constraints |
| --- | --- | --- |
| `name` | string | Required. 3–90 chars, addressable character set. |
| `description` | string | Optional, ≤ 512 runes. |
| `terraform_version` | string | `major.minor.patch` or `latest`. Empty defaults to `latest`; a `v` prefix is normalised away. Pre-release versions are rejected. |
| `execution_mode` | string | `remote` (default), `local` or `agent`. |
| `auto_apply` | bool | Applies a successful plan without confirmation. |
| `working_directory` | string | Optional. Must be relative, use forward slashes, and stay inside the configuration root. Cleaned before storage. |

`organization_id` is **not** accepted: it is inherited from the project.

```json
{
  "id": "6d5b11d0-b637-4061-8d5c-b03062de3622",
  "organization_id": "326a0726-264c-4045-b0ba-71c2148e3f5c",
  "project_id": "41682ce8-02a7-4c0c-a7b7-111baaa1aa0e",
  "name": "production-network",
  "terraform_version": "1.9.5",
  "execution_mode": "remote",
  "auto_apply": true,
  "working_directory": "infra/prod",
  "created_at": "2026-08-20T02:26:41.27Z"
}
```

- **201** — created. **400** invalid — including an absolute or traversing
  `working_directory`. **404** unknown project. **409** name taken in the
  organization.

### `GET /api/v1/projects/{project_id}/workspaces`

- **200** — `{"workspaces":[ … ]}`. **404** unknown project.

### `GET|DELETE /api/v1/workspaces/{workspace_id}`

- **200** / **204**. **404** unknown. **409** still has runs.

## Runs

A single execution of Terraform against a workspace. Runs are **never deleted**:
they are the record of what was done to real infrastructure.

### `POST /api/v1/workspaces/{workspace_id}/runs`

```sh
curl -s -X POST http://localhost:8080/api/v1/workspaces/$WS/runs \
  -H 'Content-Type: application/json' \
  -d '{"message":"from CI","created_by":"usr-1"}'
```

| Field | Type | Constraints |
| --- | --- | --- |
| `message` | string | Optional operator note, ≤ 512 runes. |
| `is_destroy` | bool | Plans destruction of every managed resource. |
| `created_by` | string | Required. The user ID queuing the run. |

`auto_apply` is **not** accepted: it is read from the workspace, so changing the
workspace later cannot retroactively alter a queued run. `status` is always
`pending`.

- **201** — created. **400** invalid. **404** unknown workspace.

### `POST /api/v1/runs/{run_id}/transition`

Advances the run's status. A single action endpoint rather than a general
update: status is the only mutable part of a run, and the domain decides which
moves are legal.

```sh
curl -s -X POST http://localhost:8080/api/v1/runs/$RUN/transition \
  -H 'Content-Type: application/json' -d '{"status":"planning"}'
```

Legal moves are the lifecycle in
[005-domain-model.md](005-domain-model.md#run):

```
pending → planning → planned → applying → applied
                  ↘ planned_and_finished
          planned → discarded
```

plus `errored` and `canceled` from any non-terminal status.

- **200** — the updated run.
- **400** `INVALID_INPUT` — not a known status.
- **404** — unknown run.
- **409** `CONFLICT` — a legal status that is unreachable from the current one,
  including any move out of a terminal status.

### `GET /api/v1/workspaces/{workspace_id}/runs` · `GET /api/v1/runs/{run_id}`

- **200** — `{"runs":[ … ]}` oldest first, or the single run.

## Variable sets

Reusable collections of variables owned by an organization.

### `POST /api/v1/organizations/{organization_id}/variable-sets`

```sh
curl -s -X POST http://localhost:8080/api/v1/organizations/$ORG/variable-sets \
  -H 'Content-Type: application/json' -d '{
    "name":"AWS creds","global":true,
    "variables":[
      {"key":"region","value":"eu-west-1","category":"terraform"},
      {"key":"AWS_SECRET_ACCESS_KEY","value":"…","category":"env","sensitive":true}
    ]}'
```

| Field | Type | Constraints |
| --- | --- | --- |
| `name` | string | Required display name, unique in the organization. |
| `global` | bool | Applies to every workspace in the organization. |
| `variables[].key` | string | `[A-Za-z_][A-Za-z0-9_]*`, ≤ 128 chars. |
| `variables[].category` | string | `terraform` or `env`. |
| `variables[].sensitive` | bool | Marks a secret. |
| `variables[].hcl` | bool | Parses the value as HCL. Only valid for `terraform`. |

Keys are unique per `(category, key)`, so a terraform variable and an
environment variable may share a name.

**Sensitive values are write-only.** The `value` field is omitted entirely from
every response for a sensitive variable — omission is unambiguous in a way an
empty string is not. The key, category and flags stay visible:

```json
{
  "id": "767ec63a-2076-4ad9-a15f-c3fbb7116856",
  "name": "AWS creds",
  "global": true,
  "variables": [
    {"key":"region","value":"eu-west-1","category":"terraform","sensitive":false,"hcl":false},
    {"key":"AWS_SECRET_ACCESS_KEY","category":"env","sensitive":true,"hcl":false}
  ],
  "created_at": "2026-08-20T02:33:15.35Z"
}
```

- **201** — created. **400** invalid key, category, or HCL on an env variable.
  **404** unknown organization. **409** duplicate name, or a duplicate key
  within a category.

### `GET /api/v1/organizations/{organization_id}/variable-sets`

- **200** — `{"variable_sets":[ … ]}`. **404** unknown organization.

### `GET|DELETE /api/v1/variable-sets/{variable_set_id}`

- **200** / **204**. **404** unknown.

## Modules

Private registry entries, identified by `namespace/name/provider`.

### `POST /api/v1/organizations/{organization_id}/modules`

```sh
curl -s -X POST http://localhost:8080/api/v1/organizations/$ORG/modules \
  -H 'Content-Type: application/json' \
  -d '{"namespace":"acme","name":"vpc","provider":"aws","versions":["1.2.0"]}'
```

| Field | Type | Constraints |
| --- | --- | --- |
| `namespace`, `name`, `provider` | string | Lowercase alphanumeric segments joined by single hyphens or underscores. |
| `description` | string | Optional, ≤ 512 runes. |
| `versions` | []string | Optional. Each `major.minor.patch`, unique. |

```json
{
  "id": "ade3aad5-1d8b-455e-8819-d0d499360d7c",
  "namespace": "acme", "name": "vpc", "provider": "aws",
  "source": "acme/vpc/aws",
  "versions": ["1.2.0"],
  "latest_version": "1.2.0",
  "created_at": "2026-08-20T02:33:15.36Z"
}
```

`source` is the address a configuration uses. `latest_version` is omitted until
a release exists. A module with no versions is valid — the registry entry exists
before its first release.

- **201** — created. **400** invalid naming or version. **404** unknown
  organization. **409** the source is already registered in the organization.

### `POST /api/v1/modules/{module_id}/versions`

```sh
curl -s -X POST http://localhost:8080/api/v1/modules/$MOD/versions \
  -H 'Content-Type: application/json' -d '{"version":"v1.10.0"}'
```

Versions are ordered numerically, so `1.10.0` follows `1.2.10`.

- **201** — the module, with the release added.
- **400** malformed version. **404** unknown module. **409** already published.

### `GET /api/v1/organizations/{organization_id}/modules`

- **200** — `{"modules":[ … ]}`. **404** unknown organization.

### `GET|DELETE /api/v1/modules/{module_id}`

- **200** / **204**. **404** unknown.

## Users

Unchanged from the original slice; see
[002-requirements.md](002-requirements.md) FR-003 to FR-006.

| Method | Path | Result |
| --- | --- | --- |
| `GET` | `/api/v1/users` | `{"users":[ … ]}` |
| `POST` | `/api/v1/users` | 201, `{"name","email"}` |
| `GET` | `/api/v1/users/{id}` | 200 / 404 |
| `DELETE` | `/api/v1/users/{id}` | 204 / 404 |

Users are not yet linked to organizations; `created_by` on a run is a free-form
user ID. See [001-project-overview.md](001-project-overview.md#non-goals).

## Not implemented

`PUT`/`PATCH` on any resource, pagination, filtering, authentication, and
membership between users and organizations.
