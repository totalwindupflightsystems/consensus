# Changelog

All notable changes to this project are documented here.

---

## [Unreleased]

## [0.2.0] — 2026-12-08

First minor cut after v0.1.0. The range `v0.1.0..HEAD` carried 159 non-merge
commits at census time (2 feat, 33 fix, 0 breaking), and since the shipped tag
the product tree has moved 113 paths — dominated by write-contention hardening
on the SQLite planning path, harness-scenario reliability fixes
(SCN-CONSENSUS-030..036), and release-tooling hardening. No breaking marker
appears in any subject or footer, so this is a minor bump. Known open findings
are enumerated in `docs/release/v0.2.0-notes.md`.

### Added

- **Operator-visible legacy checksum normalization (DF-CONSENSUS-082)** —
  migration checksum drift is no longer silently reconciled: legacy checksums
  are normalized through a SHA-256 path with legacy-format normalization and
  `migrate status` reports the classification, so recorded-but-different
  content (the BUG-010/012/017 class) is detectable instead of invisible.
- **s10 MCP tool-call scenario (SCN-CONSENSUS-005)** — the harness scenario
  registry gains an end-to-end MCP tool-call scenario, closing the spot where
  the MCP surface's tool path shipped without a harness-driven scenario in
  v0.1.0.

### Changed

- **README toolchain and install honesty (README-14, README-15, README-6-R2)** —
  the toolchain story, install instructions, and demo banner were rewritten to
  match what actually ships; the npm/brew install path is explicitly marked NOT
  IMPLEMENTED (DOC-23).
- **API reference extended (DOC-30)** — docs/API.md documents the registry POST
  endpoints `/api/v1/projects`, `/api/v1/routing-rules`, and
  `/api/v1/memory-pages` that previously existed only in code.
- **opencode shim route surface widened (ROUTE-ADD-038, ROUTE-ADD-078..082)** —
  `POST /api/session` and the `/experimental/workspace` route siblings are now
  served by the shim instead of 404ing.
- **Release driver hardening** — `scripts/release.sh` now refuses to re-cut an
  existing tag in dry-run preflight (validated against both local refs and
  origin), and the tag-collision gate is pinned by test (CHORE-RELEASE-011-TEST).

### Fixed

- **SQLite write-contention storm on the planning path (INT-CI-017 ×5)** — the
  S9 soak run (5 concurrent sessions) reproduced wholesale `SQLITE_BUSY` lock
  deaths; fixes landed as
  busy-retry with budgets on the respond path, claim path, and the api-layer
  seam, the planning write lock is released before LLM calls, the
  persist-begin-tx retry budget was deepened, `store` stopped self-contending
  on the planning path, and a 3600s soak verified the claim-path and persistence
  arms green with zero `database_locked` events.
- **store self-contention removed on the planning path (DF-CONSENSUS-074)** —
  the store no longer holds a write lock that contends with its own planning
  reads, removing a second SQLITE_BUSY source on the same live path.
- **Provider-shape LLM response resiliency (SCN-CONSENSUS-030, SCN-CONSENSUS-032)** —
  provider-shape parse failures no longer trip the consecutive-error breaker,
  and AgentOutput parse retries are bounded so planning escalates to terminal
  `failed` instead of looping.
- **Harness scenario correctness (SCN-CONSENSUS-031, -034, -035, -036, SCN-CONSENSUS-006)** —
  compaction no longer stores a degenerate no-content fallback as
  `summary_text`; the compaction scenario (s9) is implemented and its embed
  proxy sends an explicit User-Agent (Cloudflare banned Python-urllib) and no
  longer doubles `/v1` on the forward path; `INSERT OR IGNORE` conflict-clause
  inserts classify to their target table; `iteration_commits.active_pointers`
  gains an explicit default/nullable policy (migration 041) with Postgres
  default-literal and test-dialect fixes; agent-authored `audit_logs.result`
  maps into the schema domain; and the scenario driver gained a provider-health
  preflight with a distinct exit code.
- **Postgres dialect carve-outs (INT-CI-018)** — migration 038's SQLite-only
  syntax is guarded for the Postgres dialect, with the `memory_events` primary
  key protected in the carve-out; Postgres integration is green on main again.
- **Verification-path parity (REVIEW-CONSENSUS-20261205-01)** — the staged-SQL
  path now enforces tier policy, closing a bypass relative to the commit path.
- **Smaller real-use fixes** — the README demo harness was repaired and its
  proof block re-captured from a passing run (README-16's harness arm); the
  documented `.env` no longer traps the LLM key (DF-CONSENSUS-086); the tool
  workspace root degrades to a per-uid fallback (QA-CONSENSUS-051); a stale
  thinking update can no longer overwrite a completed idle state
  (INT-CI-CONSENSUS-005); `migrate run` honors `--db-url` in direct mode
  (DOC-34).

## [0.1.0] — 2026-10-27

First public release. Consensus is a database-native cognitive architecture for
AI agents: one Go binary (`cmd/consensus`) carrying the full runtime against
either SQLite or PostgreSQL. This is the first cut, so there is no prior tag to
upgrade from — see `docs/release/v0.1.0-notes.md` for the verified install
paths and the gaps that are still open at cut time.

### Added

- **Runtime binary** — the harness execution loop with heartbeat task
  polling, wake signaling, and graceful SIGTERM/SIGINT drain; serves REST
  API, MCP, shims, and the dashboards from a single process.
- **REST API** — `/api/v1/*` (chi router) for sessions, approvals, memory,
  models, and health; SSE event streams; declared OpenAPI contract with a
  served-spec parity test; per-role rate limits.
- **MCP server** — tools, resources, and prompts over JSON-RPC, via SSE
  (`/mcp/sse`) or stdio (`consensus mcp-stdio`) transports.
- **CLI** — cobra-based management commands: serve, init, migrate
  (up/down/status), session, approve/reject, config, models, status,
  memory, tool, skill, completion, version; table/JSON/YAML output formats;
  identity verification against the target server before remote calls.
- **Protocol shims** — opencode server-protocol adapter (session/config/
  event translation onto the native API) and the H3 protocol shim
  (health/process/result/sessions/cancel) so existing agent frontends can
  drive Consensus unmodified.
- **Dual database backends** — SQLite and PostgreSQL behind one driver
  interface; Postgres uses LISTEN/NOTIFY for real-time events, SQLite uses
  a polling bridge; auto-migrations on startup with drift detection.
- **Bootstrap & auth** — first-run bootstrap admin key printed to stdout
  with a 90-day default TTL; agent-role scoping with row-level security;
  admin DB bypass path for migrations and bootstrap.
- **Cognitive firewall (quarantine)** — tool-output scanning with
  quarantine insertion and quarantine events surfaced on the event bus.
- **Webhooks** — external event ingestion at `/webhooks/*` with HMAC
  signature verification (no API key on the ingestion path) and a
  Go-level routing loop that matches rules and wakes target sessions.
- **Human-in-the-loop (HITL)** — approval requests that pause sessions,
  with an expiry cron for stale pending approvals.
- **Dashboards** — web admin UI at `/ui/` and the Chronicle investigation
  workbench at `/chronicle/`, both served by the same binary.
- **Tool registration on-ramp (DF-CONSENSUS-62)** — `POST /api/v1/tools`
  (admin key) and `consensus tool register <name>` create `tools_registry`
  rows, and migration `032_seed_builtin_tools.sql` ships two built-in tools on
  a fresh install (`list_sessions`, plus `demo_approval_gate` with
  `requires_approval=true`). The HITL approval gate was previously reachable
  only by writing SQL by hand: the registry shipped empty, the CLI `tool` verb
  was inspect-only, and no REST create route existed.
- **Release plumbing** — tag-triggered GitHub Actions release workflow
  (GoReleaser on v* tags: build matrix, archives, checksums, release
  assets); goreleaser build stamps (version/commit/date) observable via
  `consensus --version` and `consensus version`.

### Fixed

- **External tool execution could not enqueue (DF-CONSENSUS-62)** —
  `POST /api/v1/tools/{name}/execute` now records
  `tool_requests.iteration_id` (NOT NULL with no column default on both
  backends), so requests for `http_endpoint`/`subprocess` tools reach the
  executor instead of failing with `500 INTERNAL_ERROR: failed to enqueue
  tool`. The test fixture had a `DEFAULT 0` the production schema does not
  have, which is why the bug was invisible to the suite; the fixture now
  matches the production column.
- **Install frictions (DF-CONSENSUS-9)** — README documents the Go 1.26
  prerequisite with exact bare-Debian/Ubuntu tarball commands (and
  `docs/quickstart-cross-platform.md` no longer recommends the outdated
  `apt install golang-go`); a new "Bunker environment" section explains that
  rootless dockerd is already running and how to discover its socket
  (`DOCKER_HOST`, `/run/user/<uid>/docker.sock`) instead of deadlocking
  `systemctl --user start docker` against the held RootlessKit lock; the
  create-session model contract is documented as config-only runtime
  selection (`model_id` is stored/echoed but does not switch execution;
  there is no `model` field), pinned by tests.
- **Duplicate `user_message` rows (DF-CONSENSUS-9)** — an identical re-send
  to the same session within a 5-second window is dropped instead of
  double-stored (send racing the heartbeat-driven auto-resume, or a client
  retry without its `Idempotency-Key`). Wired into all three API-surface
  message paths (send, idempotent send, `Service.SendMessage`); duplicates
  return the same `200` shape as the original.
- **worktree.remove does not implement the declared input contract (DF-CONSENSUS-63)** —
  the request body field `directory` was silently ignored; the fix reads
  `WorktreeRemoveInput.directory` as the body-only target while retaining
  the query selector, and resolves remove/reset workspaces using the
  SPEC-017 fixed workspace precedence so servers launched outside a
  repository can operate on explicitly selected worktrees.

---
