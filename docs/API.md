# Consensus HTTP API Reference

The Consensus server exposes a JSON REST API under `/api/v1/`, an SSE event
stream, an OpenAPI specification, and several auxiliary surfaces (MCP, webhooks,
opencode shim). This reference covers every endpoint with request/response
examples. The canonical machine-readable contract is the bundled OpenAPI spec —
see [OpenAPI](#openapi-specification) below.

- Base URL: `http://<host>:8090` (default port, configurable via `CONSENSUS_PORT` / config `server.port`; default bind `127.0.0.1` via config `server.hostname` — the opencode shim surface, including the auth-free public `/instance/*` endpoints, must stay on a loopback bind, see SPEC-017 §3.10)
- Auth: set the `Authorization` header to `Bearer $CONSENSUS_API_KEY` (keys are `cs_ak_...` secrets; the first one — the bootstrap admin key — is printed once at server startup, see [API Key Management](#api-key-management)). The webhook endpoint is the exception: it uses a per-registration HMAC signature and no Bearer key.
- Errors: JSON envelope `{"error":{"code":"...","message":"...","details":"..."}}` with the appropriate HTTP status
- Auth failures return `401` with code `UNAUTHORIZED`; missing/invalid UUID path params return `400` with code `INVALID_UUID`

---

## Health (no auth)

### `GET /api/v1/health`

Liveness/readiness probe. No authentication required. Reports version, uptime,
DB backend and diagnostics.

```bash
curl http://localhost:8090/api/v1/health
```

```json
{
  "status": "ok",
  "version": "0.1.0",
  "uptime_seconds": 7,
  "api_latency_ms": 0,
  "db_latency_ms": 0.128,
  "llm_latency_ms": 0,
  "error_rate_pct": 0,
  "db_backend": "sqlite",
  "db_path": "/home/consensus/data/consensus.db",
  "db_size_mb": 0.45,
  "db_tables": 37,
  "db_migrations": 22,
  "schema_version": 23,
  "active_connections": {
    "websocket": 0,
    "db_pool_active": 0,
    "db_pool_max": 0,
    "llm_active": 0,
    "api_requests_last_min": 0
  },
  "system_log": []
}
```

`db_backend` is `"sqlite"` or `"postgres"` depending on the configured adapter.

---

## Event Stream

### `GET /api/v1/events`

Server-Sent Events (SSE) stream. Requires a valid API key (DF-CONSENSUS-30):

| Client | Result |
|---|---|
| No / invalid / expired key | `401 UNAUTHENTICATED` |
| `admin` or `readonly` key | `200` — any `session_id`, or the global stream without one |
| `session` key bound to session X, `session_id=X` | `200` — the stream for X |
| `session` key bound to X, foreign/absent `session_id` | `403 FORBIDDEN` |

401/403 are the standard JSON error envelope, written before any
`text/event-stream` header. Browsers' `EventSource` cannot send
authorization headers — the Chronicle dashboard falls back to memory
polling automatically.

```bash
curl -N -H "Authorization: Bearer <key>" \
  "http://localhost:8090/api/v1/events?session_id=<session-uuid>"
```

Emits `event:` frames as sessions progress (message created, tool executed,
iteration completed, approval requested, ...).

---

## OpenAPI Specification

The machine-readable contract is embedded in the binary and served at these
routes — no working-directory dependency, and the Docker image serves them
too:

| Route | Description |
|---|---|
| `GET /openapi.json` | Bundled OpenAPI spec as JSON |
| `GET /openapi.yaml` | Bundled OpenAPI spec as YAML |
| `GET /doc/api` | Swagger UI explorer for the REST API (servers URL derived from the request Host) |

The served contract is always the copy embedded in the binary. After running
`make bundle-spec`, rebuild Consensus to publish the updated contract.

> `GET /doc` serves the machine-readable OpenAPI document (JSON by default;
> `Accept: application/yaml` returns YAML) for the opencode-compatible surface.
> The interactive REST API explorer remains at `/doc/api`. The document is public.

```bash
curl http://localhost:8090/openapi.json | jq '.paths | keys'
```

**Parity guard.** Because the served document is the bundle embedded in the
binary, a spec edit that was never re-bundled, or a route that shipped
unregistered, is invisible to anyone reading `bundled.yaml`. `make
check-spec-parity` closes that gap: it builds a scratch binary from the working
tree, serves it on a free loopback port with a throwaway SQLite database (`GET
/openapi.json` needs no API key), and compares the *authored* split spec
(`specs/openapi/openapi.yaml` plus the `paths/*.yaml` items it references)
against the *served* document and the runtime route table, per path+method. It
exits non-zero naming every drifted operation — `MISSING` (declared, not
served), `EXTRA` (served, not declared), `ORPHAN` (a path item no `openapi.yaml`
ref reaches) or `UNANSWERED` (declared, but the router answers 404/405) — and it
records the commit it ran at. Path items marked `x-not-implemented: true` are
deliberately declared-but-unserved and are exempt. The same comparison runs
in-process as `go test -run TestSpecParityGuard ./internal/api/`, which is what
makes an unspecced route or an un-re-bundled edit fail the suite instead of the
next manual refresh (specs/024 §A.3, SHIM-SOURCE-003).

**Authoritative path count: 75** (40 opencode shim + 34 native `/api/v1` +
1 HMAC-authenticated webhook path = 40 + 34 + 1 = 75), including the four
`/instance` routes (`/instance`, `/instance/path`, `/instance/vcs`,
`/instance/vcs/diff`) from SPEC-017 §3.10. The embedded
`specs/openapi/bundled.yaml` (served at `/openapi.json`) is the source of truth
— when routes are added or removed, update this count in the same change.

Recompute recipe — measured at the commit that last edited this paragraph.
Re-run these at the editing commit and restate every term; do not quote the
numbers forward:

- total path items: `grep -cE "^  /" specs/openapi/bundled.yaml`
- native `/api/v1` path items: `grep -cE "^  /api/v1" specs/openapi/bundled.yaml`
- opencode shim path items: `grep -c "paths/shim.yaml#" specs/openapi/openapi.yaml`
  (every shim path item in the source document is one `$ref` into
  `specs/openapi/paths/shim.yaml`; this also equals total − native − webhook).
  Source used: the bundled spec's shim entries, NOT the finer-grained
  shim-served route surface (`specs/openapi/upstream/consensus-shim-served-surface.yaml`,
  per-method route entries, 174 unique paths), which is a different unit and
  does not enter this sum.
- webhook path items: 1 (`/webhooks/{source}`, HMAC-SHA256-verified in
  `internal/webhook`).

---

## Sessions

All routes below require an `Authorization` header with the value
`Bearer $CONSENSUS_API_KEY`.

### `POST /api/v1/sessions` — create a session

```bash
curl -X POST http://localhost:8090/api/v1/sessions \
  -H "Authorization: Bearer $CONSENSUS_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"agent_name":"demo","goal":"Summarize the ledger."}'
```

`agent_name` and `goal` are required. The optional request fields are
`model_id`, `context_budget`, `hitl_config`, and `project_id`. Returns `201`
with the created session (id, status, model, created_at).

> **Model selection (DF-CONSENSUS-9):** model selection is config-only at
> runtime — this is deliberate behavior, not a gap. The create-session field
> is `model_id` (there is no `model` field in the schema; an unknown JSON
> field like `"model"` is dropped by the decoder and ignored). `model_id` is
> **stored on the session and echoed in the response**, and it drives
> registry lookups (pricing, context limits), but it does **not** switch what
> executes: the harness runs every session with the model selected by server
> configuration (`llm.default_model` in `consensus.yaml`) through one shared
> LLM client. To change the executing model, set `llm.default_model` there
> (or the `CONSENSUS_LLM_MODEL` environment variable) — per-session routing
> does not exist yet, and a create-session field cannot switch it.

### `GET /api/v1/sessions` — list sessions

```bash
curl http://localhost:8090/api/v1/sessions \
  -H "Authorization: Bearer cs_ak_your_secret_key"
```

Returns a JSON array of sessions. An empty array is valid.

### `GET /api/v1/sessions/{id}` — get one session

```bash
curl http://localhost:8090/api/v1/sessions/<session-uuid> \
  -H "Authorization: Bearer cs_ak_your_secret_key"
```

### `PATCH /api/v1/sessions/{id}` — update a session

Update status (`pause`, `resume`, `cancel`) and/or the per-planning-run turn
budget (`planning_max_turns`); at least one field is required:

```bash
curl -X PATCH http://localhost:8090/api/v1/sessions/<session-uuid> \
  -H "Authorization: Bearer cs_ak_your_secret_key" \
  -H "Content-Type: application/json" \
  -d '{"status":"pause"}'

# raise the turn budget without touching status (works on a failed session too)
curl -X PATCH http://localhost:8090/api/v1/sessions/<session-uuid> \
  -H "Authorization: Bearer cs_ak_your_secret_key" \
  -H "Content-Type: application/json" \
  -d '{"planning_max_turns":50}'
```

`planning_max_turns` is the PER-PLANNING-RUN turn budget
(`sessions.planning_max_turns`, default `10`): a planning run stops after that
many provider calls, and the counter restarts on every new user message —
ordinary multi-turn sessions never accumulate against it
(DF-CONSENSUS-083). The lifetime `iteration` counter keeps advancing for
billing and progress reporting and does not gate tool hand-offs.

### `DELETE /api/v1/sessions/{id}` — delete a session

```bash
curl -X DELETE http://localhost:8090/api/v1/sessions/<session-uuid> \
  -H "Authorization: Bearer cs_ak_your_secret_key"
```

### `POST /api/v1/sessions/{id}/message` — send a message

```bash
curl -X POST http://localhost:8090/api/v1/sessions/<session-uuid>/message \
  -H "Authorization: Bearer cs_ak_your_secret_key" \
  -H "Content-Type: application/json" \
  -d '{"role":"user","content":"Summarize the ledger."}'
```

Queues the user turn and returns `200` with
`{"status":"message_received","session":"...","queued":false}` (the `queued`
field appears when no `Idempotency-Key` was supplied; keyed responses keep the
`message_id`-bearing shape so a replay stays byte-identical to the original
delivery). `queued` says whether the message will be answered by a LATER turn:
`false` when the send woke the session (idle / booting / failed), `true` when a
turn was already in flight (`thinking` / `planning` / `tool_exec`) or the
session is paused — a turn in flight cannot see the new message (its context
snapshot predates the insert), so the harness requeues the session for a
follow-up turn as soon as the in-flight one settles (DF-CONSENSUS-084): the
message is answered by a billed provider call whose reply is persisted, never
dropped.
Processing is asynchronous. Poll `GET /api/v1/sessions/{id}` until the session
returns to `idle`; the durable assistant reply is then available in
`last_message`, and token totals are exposed as `tokens_used_in` and
`tokens_used_out`. The same reply is also listed as a `text_block` by
`GET /api/v1/sessions/{id}/memory`.

> **Duplicate suppression (DF-CONSENSUS-9):** an identical `content` re-sent
> to the same session within 5 seconds of the previous one is dropped as a
> duplicate — this covers the send racing the heartbeat-driven auto-resume,
> and a client retry that lost its `Idempotency-Key` or never had one. The
> duplicate returns the same `200` `message_received` shape as the original,
> so a retrying client cannot distinguish suppression from delivery; only one
> ledger row lands. A distinct message (different content) in the same window
> is always stored.

---

## Session Sub-resources

| Route | Description |
|---|---|
| `GET /api/v1/sessions/{id}/memory` | List memory events for the session |
| `GET /api/v1/sessions/{id}/memory/{memoryID}` | Fetch one memory event |
| `GET /api/v1/sessions/{id}/context` | Active context view (live SQL view) |
| `GET /api/v1/sessions/{id}/iterations` | Per-iteration history (merged from `iteration_commits` snapshots and per-iteration `agent_billing` aggregates; `sources` names which stores contributed) |
| `GET /api/v1/sessions/{id}/tool-calls` | Merged tool-call lifecycle history |
| `GET /api/v1/sessions/{id}/tasks` | Tasks spawned by the session |
| `POST /api/v1/sessions/{id}/tasks` | Create a task |
| `GET /api/v1/sessions/{id}/approvals` | Pending/reviewed approvals |
| `GET /api/v1/sessions/{id}/billing` | Token/cost ledger for the session |

```bash
curl http://localhost:8090/api/v1/sessions/<session-uuid>/billing \
  -H "Authorization: Bearer cs_ak_your_secret_key"
```

### `GET /api/v1/sessions/{id}/tool-calls` — list tool-call history

Returns the session's merged tool-call lifecycle history. This view combines
executor-backed `tool_requests` records with planning-stage `staging_buffer`
records whose command type is `tool_call_ref`; other staging commands are not
included.

**Authorization.** `admin` and `readonly` keys may read any session. A
`session`-scoped key may read only the session to which the key is bound; using
it with another session ID returns `403 FORBIDDEN`.

**Parameters.** `id` is the required session UUID path parameter. The endpoint
accepts no query parameters and does not expose pagination controls.

A successful request returns `200` with a JSON array. The merged result is
ordered oldest first (by `created_at`, then source and ID for ties) and limited
to 100 entries. An empty array is valid when the session has no tool calls.
Every item includes `source` (`tool_request` or `staging_buffer`), `id`,
`session_id`, `iteration`, `tool_name`, `parameters`, the source table's native
`status`, `executed`, and `created_at`. Planning-stage items may also include
`turn`, `seq`, and `description`. Timestamp fields and `result` are included
when available; `result` is a persisted tool-result object for `tool_request`
items and the parsed staging result for `staging_buffer` items.

```json
[
  {
    "source": "tool_request",
    "id": 401,
    "session_id": "4d1db8f7-3634-4e9e-a613-a07b6df4a587",
    "iteration": 9,
    "tool_name": "fetch_url",
    "parameters": {"url": "https://example.com"},
    "status": "completed",
    "executed": true,
    "result": {
      "id": 402,
      "request_id": 401,
      "output": "ok",
      "is_error": false,
      "created_at": "2026-10-10T10:02:03Z"
    },
    "created_at": "2026-10-10T10:02:01Z",
    "executed_at": "2026-10-10T10:02:02Z",
    "completed_at": "2026-10-10T10:02:03Z"
  }
]
```

Errors use the standard JSON envelope:

| Status | Code | Meaning |
|---|---|---|
| `401` | `UNAUTHENTICATED` | API key is missing, invalid, or expired |
| `403` | `FORBIDDEN` | A session-scoped key requested another session |
| `500` | `INTERNAL_ERROR` | The server could not read either tool-call source |

```bash
curl http://localhost:8090/api/v1/sessions/<session-uuid>/tool-calls \
  -H "Authorization: Bearer $CONSENSUS_API_KEY"
```

---

## Tasks

| Route | Description |
|---|---|
| `PATCH /api/v1/tasks/{taskID}` | Update task fields (status, priority, ...) |
| `POST /api/v1/tasks/{taskID}/claim` | Claim a task for execution |

```bash
curl -X POST http://localhost:8090/api/v1/tasks/<task-id>/claim \
  -H "Authorization: Bearer cs_ak_your_secret_key"
```

---

## Tools & Skills

| Route | Description |
|---|---|
| `GET /api/v1/tools` | List available agent tools |
| `POST /api/v1/tools` | Register a tool (admin key) |
| `GET /api/v1/skills` | List installed skills |
| `GET /api/v1/skills/{skillName}` | Fetch one skill's definition |
| `POST /api/v1/tools/{toolName}/execute` | Execute a tool |

A fresh install already ships two tools, so the examples below work without
registering anything first:

| Tool | `handler_type` | `requires_approval` | What it does |
|---|---|---|---|
| `list_sessions` | `go_native` | no | Lists the most recent sessions |
| `demo_approval_gate` | `go_native` | **yes** | Parks each execution request for human review — the on-ramp to the approval flow |

Registering another tool takes an **admin** key. `name`, `description` and
`handler_ref` are required; `hemisphere` (`internal`/`external`),
`handler_type` (`sql_function`/`http_endpoint`/`go_native`/`subprocess`),
`status` and `parameter_schema` default to the registry's own column defaults.

```bash
# List tools
curl http://localhost:8090/api/v1/tools \
  -H "Authorization: Bearer cs_ak_your_secret_key"

# Register a tool
curl -X POST http://localhost:8090/api/v1/tools \
  -H "Authorization: Bearer cs_ak_your_secret_key" \
  -H "Content-Type: application/json" \
  -d '{
        "name": "fetch_url",
        "description": "Fetch a URL and return its body",
        "hemisphere": "external",
        "handler_type": "http_endpoint",
        "handler_ref": "https://fetcher.internal/fetch",
        "requires_approval": true,
        "parameter_schema": {"type":"object","properties":{"url":{"type":"string"}}}
      }'
```

A successful registration returns `201 Created` with the created row; a taken
name returns `409 CONFLICT`; a non-admin key returns `403 FORBIDDEN`.

### Executing a tool

`session_id` is **required** in the execute payload — every execution is
attributed to a session (`400 INVALID_REQUEST: session_id is required`
otherwise). `parameters` is optional and passed to the handler.

```bash
curl -X POST http://localhost:8090/api/v1/tools/list_sessions/execute \
  -H "Authorization: Bearer cs_ak_your_secret_key" \
  -H "Content-Type: application/json" \
  -d '{"session_id":"<session-uuid>","parameters":{}}'
```

For `sql_function` and `go_native` tools the response carries the result
inline. For `http_endpoint` and `subprocess` tools the call enqueues a
`tool_requests` row (`{"status":"pending","message":"tool execution enqueued"}`)
that the harness executor claims asynchronously.

#### Approval-gated tools

If the tool's registry row has `requires_approval=true`, the executor does not
run the request: it parks it at `awaiting_approval` and creates an
`approval_requests` row. Approve or reject it through the approvals API:

```bash
# 1. Request execution of the seeded gated tool
curl -X POST http://localhost:8090/api/v1/tools/demo_approval_gate/execute \
  -H "Authorization: Bearer cs_ak_your_secret_key" \
  -H "Content-Type: application/json" \
  -d '{"session_id":"<session-uuid>"}'

# 2. The request now sits at awaiting_approval; find its approval id
curl "http://localhost:8090/api/v1/tool-requests?status=awaiting_approval" \
  -H "Authorization: Bearer cs_ak_your_secret_key"

# 3. Approve (admin key) — the request is re-queued and executes on the next poll
curl -X POST http://localhost:8090/api/v1/approvals/<approval-id>/review \
  -H "Authorization: Bearer cs_ak_your_secret_key" \
  -H "Content-Type: application/json" \
  -d '{"decision":"approved","notes":"reviewed"}'
```

Rejection cancels the request (`failed` plus a refusal tool result); nothing
executes. The same flow is available from the CLI:
`consensus tool register <name> --description ... --handler-ref ... --requires-approval`.

### Tool execution request inspection

These read-only endpoints expose queued executor requests, their latest persisted
results, and the combined per-session lifecycle view used by integrators.
All require an API key. `admin` and `readonly` keys may inspect any session; a
`session` key is restricted to its bound session. Send the key as
`Authorization: Bearer $CONSENSUS_API_KEY` (or `X-Api-Key` for clients that
cannot set an Authorization header).

#### `GET /api/v1/tool-requests` — list executor requests

Returns a JSON array containing at most 100 requests, ordered oldest first by
`created_at` and then `id`. Both query parameters are optional and may be
combined:

| Query parameter | Type | Meaning |
|---|---|---|
| `session_id` | UUID string | Return requests for one session. A session-scoped key is always restricted to its bound session; asking for another session returns `403`. |
| `status` | string | Exact lifecycle status: `pending`, `awaiting_approval`, `executing`, `completed`, `failed`, or `timeout`. |

```bash
curl "http://localhost:8090/api/v1/tool-requests?session_id=<session-uuid>&status=completed" \
  -H "Authorization: Bearer $CONSENSUS_API_KEY"
```

A list item uses the `ToolRequest` schema described below. Completed and failed
requests include the latest persisted `result`; fields that have not been set
are omitted.

Errors: `401 UNAUTHENTICATED` for a missing, invalid, or expired key; `403
FORBIDDEN` when a session key requests another session; `429 RATE_LIMITED` when
the key exceeds its request budget; and `500 INTERNAL_ERROR` when the database
query fails.

#### `GET /api/v1/tool-requests/{requestID}` — get one executor request

`requestID` is the positive integer ID of a tool request. The response is one
`ToolRequest` object, including its latest result when one exists.

```bash
curl http://localhost:8090/api/v1/tool-requests/<request-id> \
  -H "Authorization: Bearer $CONSENSUS_API_KEY"
```

Errors: `401 UNAUTHENTICATED`; `403 FORBIDDEN` when a session key requests a
request owned by another session; `404 NOT_FOUND` when `requestID` is not a
positive integer or no request has that ID; `429 RATE_LIMITED`; and `500
INTERNAL_ERROR` for an internal read failure.

`ToolRequest` response fields:

| Field | Type | Notes |
|---|---|---|
| `id` | integer | Tool-request ID. |
| `session_id` | UUID string | Owning session. |
| `iteration_id` | integer | Session iteration that issued the request. |
| `tool_name` | string | Registered tool name. |
| `parameters` | object | Parsed tool-specific parameters. |
| `status` | string | One of the six lifecycle statuses listed above. |
| `timeout_ms` | integer | Execution timeout in milliseconds. |
| `approval_request_id` | string | Optional approval request reference. |
| `created_at` | date-time string | Request creation time. |
| `executed_at` | date-time string | Optional execution start time. |
| `completed_at` | date-time string | Optional completion time. |
| `result` | object | Optional latest `ToolResult`. |

A `ToolResult` contains required `id`, `request_id`, `output`, `is_error`, and
`created_at` fields, plus optional `error_code`, `exit_code`, `duration_ms`, and
`token_count` fields.

#### `GET /api/v1/sessions/{id}/tool-calls` — inspect a session lifecycle

Returns up to 100 entries in oldest-first order, merging executor-backed
`tool_requests` rows with planning-buffer `tool_call_ref` rows. There are no
query parameters. The `source` field distinguishes `tool_request` from
`staging_buffer`; `status` is the native lifecycle status from that source.

```bash
curl http://localhost:8090/api/v1/sessions/<session-uuid>/tool-calls \
  -H "Authorization: Bearer $CONSENSUS_API_KEY"
```

Each `SessionToolCall` object contains required `source`, `id`, `session_id`,
`iteration`, `tool_name`, `parameters`, `status`, `executed`, and `created_at`
fields. Optional fields are `turn`, `seq`, `description`, `result`,
`executed_at`, and `completed_at`. For `tool_request` entries, `result` is the
`ToolResult` shape above; for `staging_buffer` entries, it is the parsed staging
result and may have any JSON shape.

Errors: `400 INVALID_UUID` for a UUID-length malformed session ID; `401
UNAUTHENTICATED`; `403 FORBIDDEN` when a session key requests another session;
`429 RATE_LIMITED`; and `500 INTERNAL_ERROR` when either backing query fails.
An authorized session ID with no matching rows returns `200` with `[]`.

---

## Projects, Routing Rules & Memory Pages

These are the registry writers (DF-CONSENSUS-67): `POST` endpoints for stores
that previously shipped with read surfaces only. Each registers one row and
returns `201 Created`; all three require an **admin** key
(`Authorization: Bearer $CONSENSUS_API_KEY`).

Every field name, type, and status code below is quoted from the bundled
OpenAPI contract (`specs/openapi/bundled.yaml`, operations `createProject`,
`createRoutingRule`, and `createMemoryPage`); the example bodies are
constructed from those request schemas, not invented.

### `POST /api/v1/projects` — register a project

Registers a project in the `projects` store; the opencode `GET /project` read
path returns the new row. The request schema (`CreateProjectRequest`) has a
single field: `name` (string, required, maxLength 200).

```bash
curl -X POST http://localhost:8090/api/v1/projects \
  -H "Authorization: Bearer cs_ak_..._key" \
  -H "Content-Type: application/json" \
  -d '{"name":"ledger-audit"}'
```

Returns `201 Created` with the created `ProjectRegistration`:

| Field | Type | Notes |
|---|---|---|
| `id` | string (uuid) | Project ID. |
| `name` | string | The registered project name. |
| `created_at` | integer (int64) | Creation time as Unix seconds. |

Errors: `400` (malformed JSON or missing `name`), `401` (missing or invalid
API key), `403` (API key scope does not permit this action), `500`
(unexpected server error).

### `POST /api/v1/routing-rules` — register an external-event routing rule

Registers a rule in the `routing_rules` store. The webhook router evaluates
enabled rules by ascending priority and routes matching events to the target
session (see [Webhooks](#webhooks)). Request schema
(`CreateRoutingRuleRequest`):

| Field | Type | Required | Notes |
|---|---|---|---|
| `name` | string | yes | maxLength 200. |
| `target_session_id` | string (uuid) | yes | Session that matching events are routed to. |
| `source_pattern` | string | — | Substring required in the event source. |
| `event_type_pattern` | string | — | Substring required in the event type. |
| `payload_pattern` | string | — | Substring required in the JSON payload. |
| `target_workflow_id` | string | — | Workflow target recorded on routed events. |
| `priority` | integer | — | Default `0`. |
| `enabled` | boolean | — | Default `true`. |

At least one of `source_pattern`, `event_type_pattern`, or
`payload_pattern` is required.

```bash
curl -X POST http://localhost:8090/api/v1/routing-rules \
  -H "Authorization: Bearer cs_ak_..._key" \
  -H "Content-Type: application/json" \
  -d '{
        "name": "webhook-ping-router",
        "target_session_id": "4d1db8f7-3634-4e9e-a613-a07b6df4a587",
        "source_pattern": "webhook",
        "event_type_pattern": "ping"
      }'
```

Returns `201 Created` with the created `RoutingRule`. `id`, `name`,
`target_session_id`, `priority`, `enabled`, and `created_at` (RFC 3339) are
always present; `source_pattern`, `event_type_pattern`, `payload_pattern`,
and `target_workflow_id` appear when set. Errors: `400` (malformed JSON,
missing required fields, or no pattern supplied), `401`, `403`, `500`.

### `POST /api/v1/memory-pages` — register a memory page

Registers a named group of memory event IDs in the `memory_pages` store; the
harness resolves the page while assembling the session's active context.
Target events must belong to the same session. Request schema
(`CreateMemoryPageRequest`):

| Field | Type | Required | Notes |
|---|---|---|---|
| `session_id` | string (uuid) | yes | Owning session. |
| `name` | string | yes | maxLength 200. |
| `target_ids` | array of integer (int64) | — | Memory event IDs, each ≥ 1, at most 1000 items; default `[]`. |
| `linked_page_ids` | array of integer (int64) | — | Page IDs to link, each ≥ 1, at most 1000 items; default `[]`. |

```bash
curl -X POST http://localhost:8090/api/v1/memory-pages \
  -H "Authorization: Bearer cs_ak_..._key" \
  -H "Content-Type: application/json" \
  -d '{
        "session_id": "4d1db8f7-3634-4e9e-a613-a07b6df4a587",
        "name": "ledger-runbook",
        "target_ids": [101, 102, 103]
      }'
```

Returns `201 Created` with the created `MemoryPage`: `id` (integer),
`session_id`, `name`, `target_ids`, `linked_page_ids`, and `created_at`
(RFC 3339). Errors: `400` (malformed JSON or missing required fields), `401`,
`403`, `409` (resource in wrong state for this action), `500`.

---

## Approvals

| Route | Description |
|---|---|
| `GET /api/v1/approvals` | List approvals |
| `GET /api/v1/approvals/{approvalID}` | Get one approval |
| `POST /api/v1/approvals/{approvalID}/review` | Review (`{"decision":"approved"}`, `{"decision":"rejected"}`, or `{"decision":"modified"}` with `modified_sql`; optional `notes`) |

---

## Config & Metrics

| Route | Description |
|---|---|
| `GET /api/v1/config` | Server configuration (redacted secrets) |
| `GET /api/v1/metrics` | Operational metrics (also accessible with readonly scope) |

```bash
curl http://localhost:8090/api/v1/config \
  -H "Authorization: Bearer cs_ak_your_secret_key"
```

---

## API Key Management

### First key: the bootstrap admin key

A fresh instance has no credentials, so `POST /api/v1/auth/keys` rejects the
request until one exists — the way in is the bootstrap key. On first startup
against an empty database, the server prints the first admin key exactly once
(in the terminal output of `consensus init` / `consensus serve`; with Docker,
`docker logs`):

```
consensus: first_admin_key created=true key=cs_ak_<64 hex chars> key_prefix=<8 chars> id=<uuid> created_at=<RFC 3339> expires_at=<RFC 3339>
consensus: this key expires at <RFC 3339> (… from now)
consensus: save this key now; it is stored hashed and will not be printed again
```

Capture it now: the raw secret is stored only as a hash and is never printed
again (later startups print `created=false` with just the `key_prefix`). The
bootstrap key has `admin` scope, so it works as a Bearer credential on every
admin endpoint — including `POST /api/v1/auth/keys`, which is how you mint
durable keys for day-to-day use.

Bootstrap keys expire after **90 days** by default
(`CONSENSUS_BOOTSTRAP_KEY_TTL_HOURS=2160`); set the env var to change the
TTL, or `0` for no expiry.

### Key management endpoints

| Route | Description |
|---|---|
| `POST /api/v1/auth/keys` | Create an API key |
| `GET /api/v1/auth/keys` | List API keys |
| `DELETE /api/v1/auth/keys/{keyID}` | Revoke an API key |

Worked sequence — bootstrap key → durable key → new key as Bearer:

```bash
# 1. Mint a durable key with the bootstrap admin key (the response includes
#    the new key's secret in the `api_key` field — shown once)
curl -X POST http://localhost:8090/api/v1/auth/keys \
  -H "Authorization: Bearer $BOOTSTRAP_KEY" \
  -H "Content-Type: application/json" \
  -d '{"scope":"readonly"}'

# 2. Authenticate with the new key
curl http://localhost:8090/api/v1/metrics \
  -H "Authorization: Bearer $NEW_KEY"
```

`POST /api/v1/auth/keys` requires `admin` scope; valid scopes are `admin`,
`session`, `readonly`, `webhook`. The endpoint accepts optional `expires_in`
(seconds from now) and, for `session` scope, `session_id`.

---

## Quarantine (Cognitive Firewall)

| Route | Description |
|---|---|
| `GET /api/v1/quarantine` | List quarantined content |
| `POST /api/v1/quarantine/{qID}/approve` | Approve quarantined content |
| `POST /api/v1/quarantine/{qID}/reject` | Reject quarantined content |

---

## Webhooks

### `POST /webhooks/{source}` — ingest an external event

This route does **not** use an API key. The handler authenticates the exact
request body with the secret stored in a webhook registration
(`internal/webhook/webhook.go:282-294`).

#### 1. Register the source

There is currently no HTTP API or CLI command for webhook registration. Create
the row directly in the configured database. The production schema requires
`id`, `name`, `source`, `url_path`, `secret`, `event_types`, optional session and
workflow targets, `enabled`, and `created_at`
(`migrations/007_webhook_tables.sql:10-22`). For the default SQLite database:

```bash
DB_PATH="$HOME/.consensus/consensus.db"
WEBHOOK_SECRET='replace-with-your-webhook-secret'

sqlite3 "$DB_PATH" <<SQL
INSERT INTO webhook_registrations (
  id, name, source, url_path, secret, event_types,
  target_session_id, target_workflow_id, enabled, created_at
) VALUES (
  'wh_docs_demo', 'docs_demo', 'docs-demo', '/webhooks/docs-demo',
  '$WEBHOOK_SECRET', '{"ping"}',
  NULL, NULL, 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
);
SQL
```

Use the database selected by `database.url` / `CONSENSUS_DB_URL` if it differs
from the default. For Postgres, execute the same column list with your SQL client
and use an RFC 3339 timestamp for `created_at`. Keep the secret out of shell
history and source control in production.

The URL segment is looked up against the registration's `name`, `url_path`, or
`source`; the example deliberately sets `source` to the URL segment
`docs-demo` (`internal/webhook/webhook.go:139-149,586-606`).

#### 2. Sign and deliver the exact bytes

The handler checks `X-Hub-Signature-256`, then `X-Signature-256`, then
`X-Signature`; the first non-empty value wins. The value is the lowercase hex
HMAC-SHA256 of the **raw body bytes**, keyed by the registration secret. A
`sha256=` prefix is accepted but optional
(`internal/webhook/webhook.go:282-294,626-634`). This runnable example signs the
same shell variable that `curl --data-binary` sends:

```bash
BODY='{"event":"ping","message":"hello"}'
SIGNATURE=$(printf '%s' "$BODY" \
  | openssl dgst -sha256 -hmac "$WEBHOOK_SECRET" -hex \
  | cut -d ' ' -f 2)

curl -i -X POST http://localhost:8090/webhooks/docs-demo \
  -H 'Content-Type: application/json' \
  -H "X-Hub-Signature-256: sha256=$SIGNATURE" \
  -H 'X-Event-Type: ping' \
  -H 'X-Delivery-ID: docs-demo-001' \
  --data-binary "$BODY"
```

A new delivery returns:

```http
HTTP/1.1 202 Accepted
Content-Type: application/json

{"status":"accepted"}
```

`X-Event-Type` falls back to `X-GitHub-Event`, then `unknown`.
`X-Delivery-ID` falls back to `X-GitHub-Delivery`; a repeated non-empty delivery
ID returns `200` with `status: "duplicate"`
(`internal/webhook/webhook.go:636-647,701-713`).

#### 3. Understand validation and routing

A missing or mismatched signature is **not rejected at the HTTP boundary**. The
handler still stores the delivery, marks `signature_valid=false`, gives the
event `quarantined` status, and returns the same `202 {"status":"accepted"}` as
a new valid delivery. In the normal server wiring it also submits the body to
the Cognitive Firewall quarantine inserter. This behavior follows
`internal/webhook/webhook.go:634,649-697,712-713,739-744`.

Registration fields currently behave as follows:

| Registration field | Current runtime behavior |
|---|---|
| `event_types` | Stored as text, but not loaded by `rowToRegistration` or consulted by the HTTP handler. It does **not** filter deliveries today; the request headers determine `event_type` (`internal/webhook/webhook.go:773-799,636-643`). |
| `target_session_id` | Copied onto the new `external_events.session_id` row (`internal/webhook/webhook.go:649-662`). It does not by itself wake the session. |
| `target_workflow_id` | Copied onto `external_events.workflow_id` (`internal/webhook/webhook.go:649-662`). No workflow executor is invoked by this handler. |
| `enabled` | `0` rejects the delivery with `403`; `1` permits ingestion (`internal/webhook/webhook.go:609-611`). |

After valid ingestion the event starts as `pending`. Every five seconds the
routing loop reads pending events and tests enabled `routing_rules` in ascending
priority. A rule can match substrings of `source`, `event_type`, and payload; a
match rewrites the event's session/workflow targets and marks it `routed`. A
matched session target is changed from `waiting_sub` or `paused` to `idle`; a
workflow target is recorded on the event, but this loop does not start a
workflow (`cmd/consensus/main.go:237-239`,
`internal/webhook/webhook.go:417-475,485-529`). Webhook events use the stored
source value `webhook`, so routing rules should match `source_pattern='webhook'`
and the delivered event type rather than the registration's source name.

To verify the example delivery in SQLite:

```bash
sqlite3 "$DB_PATH" \
  "SELECT source_id, event_type, signature_valid, status, session_id, workflow_id FROM external_events WHERE source_id = 'docs-demo-001';"
```

With the valid signature and no matching routing rule, the expected fields are
`docs-demo-001|ping|1|pending||`.

---

## Auxiliary Surfaces

| Route | Auth | Description |
|---|---|---|
| `/mcp/*` | — | MCP server (SSE + message endpoints) |
| `/webhooks/{source}` | HMAC-SHA256 signature | Webhook ingestion (SPEC-013); see [Webhooks](#webhooks) |
| `/ui/` | — | Web admin console (proxies API via its own `/api/` path) |
| `/chronicle/` | — | Chronicle investigation workbench |
| `/instance`, `/instance/path`, `/instance/vcs`, `/instance/vcs/diff` | — (public) | opencode protocol shim (SPEC-017 §3.10) — singleton instance list, workspace `PathInfo`, live git branch info, and per-file diff stats; other upstream `/instance/*` sub-paths return 501, unknown sub-paths 404 |
| `/session/*`, `/config/*`, `/agent/*`, `/event`, `/permission/*`, `/project/*`, `/doc`, ... | shim admin key | opencode protocol shim (SPEC-017) — translates the opencode server protocol into native Consensus calls; `/doc` serves the machine-readable shim contract (the REST API explorer lives at `/doc/api`) |

---

## Error Format

All errors use the standard envelope:

```json
{
  "error": {
    "code": "INVALID_UUID",
    "message": "session ID must be a valid UUID: abc",
    "details": "session ID must be a valid UUID: abc"
  }
}
```

Common codes: `UNAUTHORIZED` (401), `INVALID_UUID` (400), `NOT_FOUND` (404),
`CONFLICT` (409), `RATE_LIMITED` (429).
