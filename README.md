# Consensus

![CONSENSUS](docs/social-preview.png)

**Stop building agents on sand. Your database is the runtime.**

---

## Your Agent Framework Is Lying To You

88% of agentic AI projects never reach production. Not because of bad prompts.
Not because of model limitations. Because of **state**.

The orchestration frameworks — LangChain, CrewAI, AutoGPT, Bee Agent — share
the same architecture: a Python script holding your agent's thoughts in a
`dict`, a JSON blob, or an in-memory vector store. Then it crashes. Everything
your agent learned is gone. The API credits are burned. The context window
overflowed three iterations ago. And you can't trace *why* it made that
decision because the reasoning was evicted from the buffer.

**That's not an agent. That's a slot machine with a nice README.**

The coding agents — Claude Code, OpenCode, Cursor, Copilot, pi-agent, Hermes,
OpenClaw — are worse. Every session starts from zero. No memory across
invocations. No audit trail of what was tried and failed. The agent fixes a
bug on Tuesday, reintroduces it on Thursday because it has no idea it already
solved this problem. You paste in the same 400 lines of context every time.
You repeat yourself more than the model does.

**That's not autonomous. That's a fancy autocomplete with a CLI.**

---

## The Database *Is* The Agent

Consensus flips the architecture. The database is not a sidecar bolted on
after the fact to save artifacts. The database **is** the execution engine.

- Agent context is a live SQL VIEW, not a Python dict
- Agent memory is an append-only ledger enforced by database triggers — not a
  JSON file that gets overwritten on the next save
- Every state change is ACID-committed or fully rolled back — no "the agent
  thinks it saved but the filesystem disagrees"
- Session isolation is enforced at the DB layer — Agent A physically cannot
  read Agent B's data

This isn't theoretical. It's running. Right now. With real DeepSeek API calls.

### Proof — Live Demo Output

```
╔══════════════════════════════════════════════════════════════╗
║     Consensus — Real LLM-Powered Agent Harness Demo         ║
╚══════════════════════════════════════════════════════════════╝

━━━ DEMO 2: Multi-Topic Sessions ━━━
   ┌─ Demo 2a (Security) ─────────────────────────────
   │ Status: idle | Iterations: 2 | Tokens: 1735 in / 712 out
   │ Memory events: 5
  💬 [text_block] I've stored 3 common web vulnerabilities as text_block events in memory_events:
...
  💬 [text_block] Vulnerability 3: Cross-Site Request Forgery (CSRF) — A malicious site causes a...
  💬 [text_block] Vulnerability 2: Cross-Site Scripting (XSS) — Attacker-supplied script execute...
  💬 [text_block] Vulnerability 1: SQL Injection (SQLi) — Untrusted input is concatenated into S...
    [user_message] Start the security audit now.
   └─────────────────────────────────────────

━━━ DEMO 3: Crash Recovery ━━━
   Pre-crash committed evidence: durable_agent_artifacts=2 user_messages=1 memory_events=3 staging_buffer={none} stranded=0 stranded_entries=[]
   ✓ Observed in-flight status "planning"
   💥 Server killed while work was in flight
   ✓ Database intact on disk
   Recovery diagnostics after abnormal exit: durable_agent_artifacts=2 user_messages=2 memory_events=4 staging_buffer={none} stranded=0 stranded_entries=[]
   ✓ Server restarted
   ✓ Committed agent artifact survived restart: durable_agent_artifacts=2 user_messages=2 memory_events=4 staging_buffer={none} stranded=0 stranded_entries=[]
   ℹ In-flight transaction is not claimed as durable; staged/executed residue is reported above
```

Real LLM calls. Real committed agent output survives `kill -9`. The open
transaction does not: it rolls back atomically, while any durable
`staging_buffer` residue is reported as recovery diagnostics.

Run it yourself:
```bash
DEEPSEEK_API_KEY=$DEEPSEEK_API_KEY go test -v -run TestDemo -timeout 300s ./demo/
```

---

## What Your Current Framework Can't Do

| Your Framework | What Happens | Consensus |
|---------------|-------------|------------|
| Agent commits a value, server restarts | Gone. Start over. Burn more tokens. | SQLite WAL preserves the committed artifact; heartbeat can recover active session state. Proven. |
| Agent makes a bad decision | Good luck finding *why*. The reasoning was evicted 5 turns ago. | Append-only `memory_events` ledger. Full audit trail. Every thought, every tool call, permanently recorded. |
| Context window hits 128K tokens | Hope your manual truncation didn't cut anything important. | Vector-validated compression is disabled by default (`compression.enabled: false`); the default DeepSeek provider has no embeddings endpoint. When enabled with an embeddings-capable provider, summaries must pass cosine similarity ≥0.85 against the original or escalate. |
| "I know the agent mentioned the API key issue somewhere" | `grep` through log files. Good luck. | Semantic retrieval (harness-internal). Embed your query, get ranked results by cosine similarity inside memory compression. No user-facing search endpoint — retrieval powers the compression worker, not a public API. |
| Two agents running concurrently | Shared dicts. Race conditions. Agent B overwrites Agent A's state. | Session-scoped memory. DB-level isolation. Physically impossible to cross-contaminate. |
| API rate limit triggers a retry loop | Agent retries 400 times before you notice. $200 gone. | `agent_circuit_breakers`. 3 consecutive errors → session pauses. Configurable per session (`harness.max_consecutive_errors`, default 3). (LLM error paths in planning and task-claim iterations) |
| Agent "saves" its work | Did it actually save? Did the file write complete? Who knows? | ACID transactions. Commit fully or rollback entirely. No partial state. Ever. |

### Your Coding Agent Has Amnesia

| Tool | What It Can't Do | Consensus |
|------|-----------------|------------|
| Claude Code, OpenCode, Cursor, Copilot | Session starts from zero. Every. Single. Time. | Persistent sessions with append-only memory. Agent remembers what it did yesterday. |
| pi-agent, Hermes, OpenClaw | "I already fixed this bug. Why am I fixing it again?" | Full audit trail. Every decision, every tool call, every fix — permanently recorded and queryable. |
| All of them | You paste context. It responds. You paste more context. It responds again. | The agent owns its context. It queries its own memory. It decides what's relevant. |
| All of them | No shared state between parallel agents. Each lives in its own silo. | Multi-session with DB-level isolation. Agents can spawn sub-agents that share a memory ledger. |
| All of them | $50 debugging session, 40 turns deep, terminal crashes. Gone. | SQLite WAL preserves committed session, ledger, and audit rows. The open transaction rolls back; uncommitted model output and paid tokens are not claimed as recovered. |

---

## The Test Suite Doesn't Lie

For memory-cap observations and the current unestablished minimum, see
[Memory floor](docs/DEBUGGING.md#memory-floor).

```bash
go test -short -count=1 ./...
```

The default short suite is keyless. The key-gated crash E2E launches a real
server, makes real DeepSeek API calls, first records committed agent output,
then starts another iteration, observes an in-flight status, kills the server,
and verifies the same committed artifact after restart. It also reports
staged/executed `staging_buffer` residue. The open transaction is expected to
roll back; the test does not claim that
uncommitted work or every paid token survives. Vector-validated compression
uses a cosine similarity ≥0.85 acceptance threshold.

### M0 frontdoor gate

```bash
make test-e2e-frontdoor
```

This opt-in gate builds the checkout into a scratch directory, starts a fresh
loopback server and database on a free port, and uses a real DeepSeek provider
to write and read back `df_probe.txt`. It then kills the server while that
write claim is executing, restarts with an expired lease, and requires the
same request to recover. The run fails on a paused/failed or non-terminal
session, a stub or abandoned tool request, missing provider billing, wrong
file bytes, or a leaked server listener.

Set `DEEPSEEK_API_KEY` (or `FRONTDOOR_API_KEY`). On Hermes hosts the script can
also read `DEEPSEEK_API_KEY` from `$HOME/.hermes/.env`; it never falls back to
the mock provider. Defaults are `deepseek-flash` and
`https://api.deepseek.com/v1`; override them with `FRONTDOOR_LLM_MODEL` and
`FRONTDOOR_LLM_BASE_URL`. `FRONTDOOR_TIMEOUT_SECONDS` bounds each provider/
recovery phase (default 420). Failure artifacts are retained;
`FRONTDOOR_KEEP_ARTIFACTS=1` also retains them after a pass.

---

## 5-Minute Setup

**Version:** This README describes the current source version, `0.2.0` (unreleased), as recorded in `VERSION`. The most recent published release is `v0.1.0`.

The repository has 1 git tag; cloning without selecting a tagged release tracks moving `main`.

### Option 1: Build from the public repository (recommended)

The repository is anonymously cloneable, so the source build is the working
fresh-user path:

**Requirements:** building requires the Go toolchain — go.mod targets
`go 1.26.0` (toolchain `go1.26.11`). A bare Debian/Ubuntu agent (a fresh VPS,
a bunker box) ships with no Go at all, and the distro `apt` package
(`golang-go`) is years older than 1.26 — install the upstream toolchain
first, then come back here. Node.js and Bun are not required to build or run Consensus;
both are required only for the optional `make test-opencode-upstream` suite. Its
runner does not enforce minimum versions (last verified with Node 22 and Bun
1.4.2).

#### Installing Go 1.26 on a bare Debian/Ubuntu agent

The three steps — download the tarball, extract to `/usr/local`, add it to
`PATH` — then verify:

```bash
# 1. Download (amd64; on arm64 use go1.26.11.linux-arm64.tar.gz)
curl -fLO https://go.dev/dl/go1.26.11.linux-amd64.tar.gz

# 2. Extract to /usr/local (remove any older tree first — tar will not
#    overwrite a stale /usr/local/go cleanly)
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf go1.26.11.linux-amd64.tar.gz

# 3. Put the toolchain on PATH for future shells
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.profile
source ~/.profile   # or log out and back in

# 4. Verify — must print go1.26.11
go version
# → go version go1.26.11 linux/amd64
```

`go.mod` declares `go 1.26.0` with `toolchain go1.26.11`, so any 1.26.x local
toolchain works: if yours is older than the pinned toolchain, the first
build prints `go: downloading go1.26.11` and builds with the exact pinned
version. Without `sudo`, extract into
your home directory instead (`mkdir -p ~/go-toolchain && tar -C ~/go-toolchain
-xzf go1.26.11.linux-amd64.tar.gz` and put `~/go-toolchain/go/bin` on `PATH`).

If that auto-download cannot run — no route to the module proxy, or a
hardened sandbox that blocks toolchain fetches — install the pinned
toolchain explicitly. Run these OUTSIDE the module directory (from your
home directory); they install a version-pinned Go wrapper into `$HOME/go/bin`:

```bash
cd ~   # outside the consensus module
go install golang.org/dl/go1.26.11@latest
go1.26.11 download
```

Then build through the wrapper — `~/go/bin/go1.26.11 build -o bin/consensus
./cmd/consensus/` — or put `~/go/bin` first on `PATH` and call every Go
command as `go1.26.11`.

> **`go install` is not supported for this project — clone + build is the
> only supported source install.** The hosting repository
> (`github.com/totalwindupflightsystems/consensus`, the URL cloned below)
> and the Go module path (`module github.com/wojons/consensus` in `go.mod`)
> are different names, a leftover of the original author namespace. Renaming
> the module would rewrite every import path in the tree, so the two names
> deliberately stay. Consequence: `go install
> github.com/totalwindupflightsystems/consensus/cmd/consensus@latest` is
> rejected with `version constraints conflict: ... module declares its path
> as: github.com/wojons/consensus but was required as:
> github.com/totalwindupflightsystems/consensus`, and `go install
> github.com/wojons/consensus/cmd/consensus@latest` fails with `remote:
> Repository not found` (nothing is hosted at the module path). Neither form
> works; build from a clone instead.

```bash
git clone https://github.com/totalwindupflightsystems/consensus.git
cd consensus
export DEEPSEEK_API_KEY="sk-..."
go build -o bin/consensus ./cmd/consensus/

# The shipped config explicitly pins database.max_open_conns: 10 (raised from
# 5: pool=5 saturated at 16+ concurrent sessions with 82/320 client timeouts).
./bin/consensus init --config consensus.yaml
./bin/consensus serve --config consensus.yaml
```

> **Never export `CONSENSUS_API_KEY` on the server.** It is the *client-side*
> API auth key (a `cs_ak_...` Bearer secret), **not** an LLM credential — and it
> is rank 1 of the `llm.api_key` ladder, so when `DEEPSEEK_API_KEY` is also set
> it wins, the first LLM call 401s naming the `cs_ak_` tail, and the circuit
> breaker trips. Export only the provider key on the server. Since
> DF-CONSENSUS-086 that boot prints the cause verbatim — `CONSENSUS_API_KEY was
> used as the LLM key because it set llm.api_key (ladder rank 1)` — but the
> remedy is to leave `CONSENSUS_API_KEY` unset and use it only in CLI/curl
> clients (see [Configuration](#configuration)).

Save the one-time admin key printed by `init`. On first boot, `serve` also
prints the bootstrap admin key once on stdout (stored hashed, never printed
again) — save it when you see it. In a second terminal, verify the
server and open Chronicle:

```bash
curl http://localhost:8090/api/v1/health
# → {"status":"ok",...}
open http://localhost:8090/chronicle/    # macOS
# xdg-open http://localhost:8090/chronicle/  # Linux desktop
```

The config-file path is recommended because its database pool is explicit and
reviewable, but a config file is no longer required for DeepSeek. With only
`DEEPSEEK_API_KEY` set, Consensus selects `https://api.deepseek.com/v1` and the
DeepSeek-compatible `deepseek-v4-flash` model instead of the OpenAI defaults.
Set `CONSENSUS_LLM_BASE_URL`, `CONSENSUS_LLM_MODEL`, or
`CONSENSUS_LLM_PROVIDER` to override those choices. `CONSENSUS_LLM_PROVIDER`
also accepts `deepseek` as a first-class provider name: it selects the
OpenAI-compatible client with the DeepSeek endpoint and model defaults, so
`CONSENSUS_LLM_PROVIDER=deepseek CONSENSUS_LLM_MODEL=deepseek-v4-flash` works
without any other configuration, and `POST /api/v1/sessions` reports the
`CONSENSUS_LLM_MODEL` value you exported. When no
`database.max_open_conns` is supplied, Consensus uses the fixed default pool of
8 connections. The `database.max_open_conns` override applies to both backends:
SQLite passes it to the driver as the connection cap (falling back to 4
connections when the key is unset or 0), and PostgreSQL maps it to the pgx
connection pool's `MaxConns` (fallback 10). The 8-connection default above is
injected by the config loader before the backend ever sees the value. For
example:

```bash
CONSENSUS_DB_URL="sqlite:///tmp/consensus.db" ./bin/consensus init
CONSENSUS_DB_URL="sqlite:///tmp/consensus.db" CONSENSUS_PORT=8124 \
  CONSENSUS_LLM_BASE_URL="https://api.deepseek.com/v1" \
  ./bin/consensus serve
```

> **⚠ Always build before you run.** Never execute a stale binary: the
> repo-root `./consensus` file is a gitignored build artifact from an old
> checkout and goes out of date with every pull, and `bin/consensus`
> must be rebuilt after `git pull` too. Always `go build -o bin/consensus
> ./cmd/consensus/` (or `make build`; `make fresh` also removes the stray
> root binary). Confirm what you're about to run with
> `bin/consensus --version`.

### Option 2: Docker (registry access currently required)

CI publishes `ghcr.io/totalwindupflightsystems/consensus:latest` on every push
to `main` (the default branch), once the Docker job's build-and-push step
succeeds; each run also publishes a second tag containing the commit SHA. The
image path follows this repository
(`github.com/totalwindupflightsystems/consensus`). Pushes to any other branch,
and pull requests, build the image but do not publish it.

Anonymous GHCR pulls of it currently return HTTP 401; package visibility is
not something this repository's documentation can change, so prefer the
source build above. If your GitHub account already has package access, log in
first (username: your GitHub username; password: a personal access token with
the `read:packages` scope):

```bash
docker login ghcr.io
```

Then pull and run:

```bash
docker pull ghcr.io/totalwindupflightsystems/consensus:latest

docker run -d \
  --name consensus \
  -p 8090:8090 \
  -v consensus-data:/home/consensus/data \
  -e DEEPSEEK_API_KEY="$DEEPSEEK_API_KEY" \
  ghcr.io/totalwindupflightsystems/consensus:latest

curl http://localhost:8090/api/v1/health
```

**Production (PostgreSQL + pgvector; same GHCR access requirement):**

```bash
docker run -d \
  --name consensus \
  -p 8090:8090 \
  -e CONSENSUS_DB_URL="postgres://user:***@host:5432/consensus?sslmode=require" \
  -e DEEPSEEK_API_KEY="$DEEPSEEK_API_KEY" \
  ghcr.io/totalwindupflightsystems/consensus:latest
```

> Do **not** add `-e CONSENSUS_API_KEY=...` to either `docker run` recipe. It
> outranks `DEEPSEEK_API_KEY` as the LLM key (rank 1 of the `llm.api_key`
> ladder), so a `cs_ak_...` auth key becomes the LLM credential and every call
> 401s. Create API keys after first boot through `POST /api/v1/auth/keys`
> (see [docs/API.md](docs/API.md#api-key-management)).

#### Port 8090 already in use? (stale sidecar shadowing)

If `serve` dies with an actionable diagnostic naming the occupant class
(instead of a bare `bind: address already in use`), the listen port is
shadowed by a stale `consensus-sidecar` or other leftover process. The
tell-tale symptom: `curl http://localhost:8090/api/v1/health` returns
`404 page not found` instead of `{"status":"ok",...}` — the stale sidecar
owns the port and answers every path with 404.

Identify the occupant read-only (host state — never kill it automatically):

```bash
ss -tlnp | grep :8090
```

Start on a free port instead — either form works:

```bash
CONSENSUS_PORT=8095 ./bin/consensus serve
# or
./bin/consensus serve --port 8095
```

Then verify: `curl http://localhost:8095/api/v1/health` → `{"status":"ok",...}`.

#### Bunker environment: rootless Docker is already running — discover it, don't start it

On bunker-managed agents (and any host where Docker runs rootless under your
user), a `dockerd` is already up before your shell exists — the agent spawn
brings it up. It holds the RootlessKit state directory
`$XDG_RUNTIME_DIR/dockerd-rootless` (i.e. `/run/user/<uid>/dockerd-rootless`)
and serves the Docker API on `/run/user/<uid>/docker.sock`.

Do NOT run `systemctl --user start docker` there: a second daemon cannot take
the RootlessKit lock and the unit hangs — `failed to lock ... another
RootlessKit is running`. The command is not broken; the daemon it wants to
start is already the one running.

Discover the existing socket instead:

```bash
# 1. Environment first — the agent usually exports the answer
echo "$DOCKER_HOST"
# → unix:///run/user/1000/docker.sock (typical on a bunker agent)

# 2. Probe the standard rootless socket paths for your uid
ls -la /run/user/$(id -u)/docker.sock
ls -la "$XDG_RUNTIME_DIR/dockerd-rootless" 2>/dev/null   # RootlessKit state

# 3. Point the client at what you found (docker reads DOCKER_HOST, so if
#    step 1 printed it you are already wired up)
export DOCKER_HOST="unix:///run/user/$(id -u)/docker.sock"
docker info --format '{{.ServerVersion}}'   # answers ⇒ socket is live
```

Then `docker login ghcr.io` and the Option 2 pull below work unchanged — the
client is talking to the running rootless daemon through its socket.

### Cutting a release

Releases are tag-driven: an annotated `v*` tag push runs the GoReleaser
workflow and publishes the archives. The full procedure — CHANGELOG promotion,
the prep commit, waiting for green CI on that exact SHA, the preflight
checks, and rollback — is documented in
[docs/release.md](docs/release.md). From a clean, pushed checkout,
`make release-dry` runs the preflight and prints the tag command without
creating one.

Three commands. You have a running agent harness with:
- Append-only memory ledger
- Vector-validated compression (harness-internal; disabled by default)
- ACID transactions
- Crash recovery
- Circuit breakers
- Session isolation

### First login / API key

On first startup against a fresh database, Consensus prints its first admin
key exactly once (in the terminal output of `consensus init` / `consensus
serve`; with Docker, in `docker logs`):

```
consensus: first_admin_key created=true key=cs_ak_<64 hex chars> key_prefix=<8 chars> id=<uuid> created_at=<RFC 3339> expires_at=<RFC 3339>
consensus: this key expires at <RFC 3339> (… from now)
consensus: save this key now; it is stored hashed and will not be printed again
```

Capture it immediately — the secret is stored only as a hash and never printed
again (restarts print `created=false` with just the `key_prefix`). It has
`admin` scope, so it authenticates every admin endpoint. Use it as Bearer to
mint durable keys of any scope:

```bash
curl -X POST http://localhost:8090/api/v1/auth/keys \
  -H "Authorization: Bearer $BOOTSTRAP_KEY" \
  -H "Content-Type: application/json" \
  -d '{"scope":"readonly"}'
```

The response includes the new key's secret (`api_key`). Key management
(`POST`/`GET /api/v1/auth/keys`, `DELETE /api/v1/auth/keys/{keyID}`) is
documented in [docs/API.md](docs/API.md). Bootstrap keys expire after **90
days** by default; override with `CONSENSUS_BOOTSTRAP_KEY_TTL_HOURS` (`0` =
no expiry).

### Configuration

| Env Var | Default | What it does |
|---------|---------|-------------|
| `DEEPSEEK_API_KEY` | (required) | DeepSeek API key for LLM calls |
| `OPENROUTER_API_KEY` | — | Alternative: use OpenRouter instead of DeepSeek direct |
| `OPENAI_API_KEY` | — | OpenAI API key when the `openai` provider is selected |
| `ANTHROPIC_API_KEY` | — | Anthropic API key when the `anthropic` provider is selected |
| `CONSENSUS_LLM_BASE_URL` | `https://api.deepseek.com/v1` | Override LLM API endpoint |
| `OPENROUTER_BASE_URL` | — | Fallback LLM API endpoint override for OpenRouter |
| `LM_STUDIO_BASE_URL` | unset (fallback disabled) | Optional LM Studio fallback after primary retries; see [LM Studio fallback routing](docs/quickstart-cross-platform.md#lm-studio-fallback-routing) for precedence and an example |
| `CONSENSUS_LLM_PROVIDER` | `openai` (with the DeepSeek endpoint and `deepseek-v4-flash` when only `DEEPSEEK_API_KEY` is set) | Override the LLM provider; `deepseek` is a first-class alias for the OpenAI-compatible DeepSeek client (`openai`, `anthropic`, `openrouter`, `deepseek`, `mock`) |
| `CONSENSUS_LLM_MODEL` | provider-specific | Override the default LLM model |
| `CONSENSUS_API_KEY` | — | **Not an LLM key.** Rank-1 override for `llm.api_key`, so a `cs_ak_...` value here is sent to the LLM provider and 401s; it is also the client-side key the CLI/curl client sends for server auth. Leave it unset on the server whenever `DEEPSEEK_API_KEY`/`OPENAI_API_KEY`/`OPENROUTER_API_KEY` is set — a boot that still does so warns `CONSENSUS_API_KEY was used as the LLM key because it set llm.api_key (ladder rank 1)` |
| `CONSENSUS_DB_URL` | `sqlite://$HOME/.consensus/consensus.db` | PostgreSQL or SQLite DSN |
| `CONSENSUS_CONFIG` | auto-discovered | Explicit configuration file path |
| `CONSENSUS_HOSTNAME` | `127.0.0.1` | Server bind address |
| `CONSENSUS_PORT` | `8090` | Server listen port (if occupied by a stale sidecar, see [Port 8090 already in use?](#port-8090-already-in-use-stale-sidecar-shadowing)) |
| `CONSENSUS_SERVER` | `http://localhost:8090` | Server base URL used by CLI client commands |
| `CONSENSUS_LOG_LEVEL` | `info` | Log level (`debug`, `info`, `warn`, or `error`) |
| `CONSENSUS_BOOTSTRAP_KEY_TTL_HOURS` | `90d` | Bootstrap admin-key lifetime in hours (`0` disables expiry) |
| `CONSENSUS_CRIER_URL` | `http://localhost:8767` | Crier relay base URL |
| `CONSENSUS_CRIER_AGENT` | — | Crier agent identity and inbox |
| `CONSENSUS_AUTO_SYNC` | — | Auto-refresh model registry interval (e.g. `24h`) |
| `CONSENSUS_MOCK_LLM` | disabled | Enable the mock LLM provider when set to `1` |

**Docker Compose** (`docker-compose.prod.yml` — full stack, Consensus +
PostgreSQL) also requires authenticated access to the currently private GHCR
image:

```yaml
# Consensus — Production Docker Compose
# ====================================
# Consensus + PostgreSQL 16 + pgvector, no dev tools.
#
# Start and wait for Consensus health: docker compose -f docker-compose.prod.yml up -d --wait
# Stop:    docker compose -f docker-compose.prod.yml down
# Logs:    docker compose -f docker-compose.prod.yml logs -f
#
# Prerequisites:
#   - .env file with DEEPSEEK_API_KEY (do NOT add CONSENSUS_API_KEY: it is
#     rank 1 of the llm.api_key ladder and would shadow the provider key)
#   - Docker Engine 24+ with Compose v2
#
# axiom:trace work_item=prod-docker-compose spec=specs/003-database.md

services:
  # ── PostgreSQL 16 with pgvector ──────────────────────────────────
  postgres:
    image: pgvector/pgvector:pg16
    container_name: consensus-postgres
    restart: unless-stopped
    environment:
      POSTGRES_USER: consensus
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:-consensus}
      POSTGRES_DB: consensus
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U consensus -d consensus"]
      interval: 10s
      timeout: 5s
      retries: 5
      start_period: 10s
    ports:
      - "127.0.0.1:${CONSENSUS_PG_PORT:-5432}:5432"   # local-only; don't expose to network; host port overridable so a local postgres on 5432 does not block the stack
    networks:
      - consensus-net

  # ── Consensus Runtime ────────────────────────────────────────────
  # Image published by .github/workflows/ci.yml from this repo. Anonymous
  # GHCR pulls currently return 401: run `docker login ghcr.io` first with
  # a personal access token that has read:packages.
  consensus:
    image: ghcr.io/totalwindupflightsystems/consensus:latest
    container_name: consensus-runtime
    restart: unless-stopped
    depends_on:
      postgres:
        condition: service_healthy
    ports:
      - "8090:8090"
    command:
      - serve
      - --db-url
      - postgres://consensus:${POSTGRES_PASSWORD:-consensus}@postgres:5432/consensus?sslmode=disable
      - --hostname
      - "0.0.0.0"
      - --port
      - "8090"
      - --log-level
      - ${CONSENSUS_LOG_LEVEL:-info}
    environment:
      - DEEPSEEK_API_KEY=${DEEPSEEK_API_KEY}
      - CONSENSUS_LLM_BASE_URL=${CONSENSUS_LLM_BASE_URL:-}
      - CONSENSUS_AUTO_SYNC=${CONSENSUS_AUTO_SYNC:-24h}
    volumes:
      - consensus-data:/home/consensus/data
    healthcheck:
      test: ["CMD-SHELL", "curl -fsS --connect-timeout 5 --max-time 8 http://localhost:8090/api/v1/health || exit 1"]
      interval: 30s
      timeout: 10s
      retries: 3
      start_period: 30s
    networks:
      - consensus-net

volumes:
  pgdata:
    name: consensus-pgdata
  consensus-data:
    name: consensus-data

networks:
  consensus-net:
    name: consensus-net
    driver: bridge
```

> The dev `docker-compose.yml` is PostgreSQL-only — it exists to run the local
> integration tests (Makefile `test-pg*` targets, `internal/migrate/postgres_full_test.go`),
> not the Consensus server. For a full Consensus + PostgreSQL stack use
> `docker compose -f docker-compose.prod.yml up -d`.
>
> Both compose files publish the PostgreSQL container on host port **5432** by
> default. If something already listens on `127.0.0.1:5432` (a local `postgres`
> service is common), the stack fails to start with
> `Bind for 127.0.0.1:5432 failed: port is already allocated`. Move the host side
> with `CONSENSUS_PG_PORT` — the container port stays 5432:
>
> ```bash
> CONSENSUS_PG_PORT=15432 docker compose -f docker-compose.prod.yml up -d --wait
> ```

---

## Documentation

- **[HTTP API Reference](docs/API.md)** — every REST endpoint with request/response examples, auth requirements, and error codes
- **[Integration Guide](docs/INTEGRATION.md)** — connect external systems: MCP clients (SSE + stdio) and the H3 brain-swap adapter, with worked examples
- **[Configuration Reference](docs/CONFIG.md)** — YAML configuration reference: every key with its type, compiled default, environment override, and the code that consumes it
- **HITL approvals** — Use `consensus approve list`, `consensus approve show`, `consensus approve accept`, or `consensus approve reject` to review and decide pending approval requests; see [CLI Exit Codes](docs/CLI-EXIT-CODES.md) for per-verb behavior.
- **[CLI Exit Codes](docs/CLI-EXIT-CODES.md)** — per-verb exit-code table (0/1/2 + 3–7), the scriptable-CLI rationale, and `set -e`-safe usage examples
- **[Tools & Skills](docs/TOOLS.md)** — the tool and skill registry: the two seeded built-in tools, registering and executing tools, approval-gated execution, and installing skills — through the HTTP API and the CLI
- **[Traceability Doctrine](docs/traceability-doctrine.md)** — the repository-local `ch:trace` contract for board claims: required fields, evidence tiers, witness rules, and close-out requirements
- **[Testing and QA](docs/testing/README.md)** — canonical test plan, machine manifest, quorum verdicts, evidence layout, and executable battery guards
- **[Runbooks](docs/runbooks/)** — operational procedures: deployment, backup/restore, failure-modes, troubleshooting, admin key rotation, and adapter setup

  MCP clients attach to a running `consensus serve` on three surfaces, all JSON-RPC 2.0 (the server listens on `127.0.0.1:8090` by default; worked examples in the guide's §1):

  - **Streamable HTTP** — Authenticate `initialize` using `params._meta.authorization` with an API key. `POST /mcp` with a JSON-RPC request body answers a JSON-RPC response (`application/json`); the `initialize` response carries your session id in the `Mcp-Session-Id` header (send it back on every follow-up call). `GET /mcp` serves the SSE stream for server-initiated messages.
  - **SSE over HTTP** — Authenticate `initialize` using `params._meta.authorization`. `GET /mcp/sse` opens the event stream; its first `endpoint` event carries the POST target (`data: /mcp/message?sessionId=<id>`). POST each JSON-RPC message there with that `sessionId` — a missing one is a 400, a stale one is 410 Gone.
  - **stdio** — `consensus mcp-stdio` speaks JSON-RPC on stdin/stdout (authenticate with `--api-key cs_ak_...` or `CONSENSUS_API_KEY`).

  For Streamable HTTP, set `MCP_API_KEY` on the **client** to your saved bootstrap key and initialize:

  ```bash
  curl -i -X POST http://localhost:8090/mcp \
    -H 'Content-Type: application/json' \
    -d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2024-11-05\",\"capabilities\":{},\"clientInfo\":{\"name\":\"curl\",\"version\":\"1.0\"},\"_meta\":{\"authorization\":\"$MCP_API_KEY\"}}}"
  ```

  The SSE handshake, end to end:

  ```bash
  curl -N http://127.0.0.1:8090/mcp/sse
  # → event: endpoint
  #   data: /mcp/message?sessionId=<YOUR_SESSION_ID>
  ```

- **[Quickstart (cross-platform)](docs/quickstart-cross-platform.md)** — Docker, macOS, Linux, WSL2
- **[Cross-platform gotchas](docs/cross-platform-gotchas.md)** — the footnotes to that quickstart: macOS and Windows (WSL2) specifics, platform-independent traps, and a verification matrix
- **[OpenAPI spec](specs/018-openapi-contract.md)** — the REST contract is served at `/openapi.json` and `/openapi.yaml`, with its Swagger UI at `/doc/api`; the opencode-compatible shim contract is served separately at `/doc` (all are embedded in the binary and available from any working directory and in the Docker image)
- **[Muster client generation](docs/MUSTER.md)** — generate a CLI, MCP server, and Go library from the served spec with [muster](https://github.com/wojons/muster): `openapi-cli generate http://localhost:8090/openapi.json` (no hand-written glue; the muster-facing contract is pinned by tests)
- **[Dogfood reports](docs/dogfood/)** — real-use integration reports (findings + per-item resolution status)
- **[Debugging guide](docs/DEBUGGING.md)** — the pprof debug listener: capturing goroutine/heap/CPU profiles from a running server, plus a wedge playbook

---

## Architecture

```
┌──────────────────────────────────────────────────────────────┐
│                       Consensus                              │
│                                                               │
│  ┌──────────┐   ┌──────────┐   ┌───────────────────────┐    │
│  │ REST API │   │ Harness  │   │ Compression Worker    │    │
│  │ (chi)    │   │ (core    │   │ (vector-validated     │    │
│  │          │   │  loop)   │   │  summarization)       │    │
│  └────┬─────┘   └────┬─────┘   └───────────┬───────────┘    │
│       │               │                     │                │
│       └───────────────┼─────────────────────┘                │
│                       │                                      │
│              ┌────────┴────────┐                             │
│              │  SQLite / PG    │                             │
│              │                 │                             │
│              │  sessions       │  ← agent identity           │
│              │  memory_events  │  ← append-only ledger       │
│              │  event_embeddings ← semantic retrieval        │
│              │  staging_buffer │  ← staged SQL execution     │
│              │  circuit_breakers ← safety limits             │
│              │  compression_queue ← summarization            │
│              │  audit_logs     │  ← full traceability        │
│              └─────────────────┘                             │
└──────────────────────────────────────────────────────────────┘
```

## License

MIT

---

**[Run the demo →](demo/)** &nbsp;|&nbsp; **[Specifications →](specs/)** &nbsp;|&nbsp; **[Deployment →](deploy/)** &nbsp;|&nbsp; **[Cross-Platform Guide →](docs/quickstart-cross-platform.md)**
