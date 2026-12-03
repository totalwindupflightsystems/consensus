# Deployment Runbook

**Purpose**: Deploy the Consensus binary and apply database migrations.
**Severity**: Normal (planned maintenance)
**Estimated Time**: 10-15 minutes

---

## Prerequisites

- Go 1.25+ toolchain (or pre-built binary)
- Database connection (PostgreSQL 16+ or SQLite 3.x)
- Network access to the database endpoint
- `CONSENSUS_API_KEY` (admin scope) for health checks

---

## Step 1: Build the Binary

```bash
# Build with embedded migrations
make build

# Verify binary
./bin/consensus version
# Expected output: Consensus v0.1.0 (or current version)
```

### Build Options

```bash
# Cross-compile for different platform
GOOS=linux GOARCH=amd64 make build

# Build without CGO (default for production Docker images)
CGO_ENABLED=0 go build -o bin/consensus ./cmd/consensus

# Build with specific Go version
go version  # must be 1.25+
```

---

## Step 2: Database Migration

Consensus automatically applies schema migrations on startup (auto-migrate mode). You can also run migrations manually:

### Option A: Auto-Migrate (Recommended)

Start the server — migrations run automatically:

```bash
./bin/consensus serve --db-url postgres://user:pass@host:5432/consensus
```

The server logs confirm:
```
consensus: schema migrations applied
consensus: starting  addr=0.0.0.0:8090
```

### Option B: Manual Migration

Run migrations independently before starting the server:

```bash
# Check current migration status
./bin/consensus migrate version --db-url postgres://user:***@host:5432/consensus

# Apply all pending migrations
./bin/consensus migrate run --db-url postgres://user:***@host:5432/consensus

# Rollback last migration (emergency only)
./bin/consensus migrate rollback --db-url postgres://user:pass@host:5432/consensus
```

#### Direct-DB migration when port 8090 is occupied

The CLI preflights the implicit Consensus server at port 8090 before running most commands. If that port is occupied by a non-Consensus service, pass a harmless, non-listening custom server URL to bypass that identity probe. The URL is not contacted for a direct `--db-url` migration; the migration still runs against the database URL:

```bash
./bin/consensus migrate version --server http://127.0.0.1:19999 --db-url sqlite:///tmp/consensus.db
./bin/consensus migrate rollback --server http://127.0.0.1:19999 --db-url sqlite:///tmp/consensus.db
```

You can use the equivalent `CONSENSUS_SERVER=http://127.0.0.1:19999` environment variable instead of `--server`.

### Migration checksum status and legacy upgrades

Migration records are stored in `schema_versions`. Current checksums are
SHA-256 hashes of the embedded migration SQL. Older installations used the
SQL byte length encoded as hexadecimal. The compatibility check accepts a
nonempty hexadecimal value of at most five characters as a legacy checksum,
even when it differs from the length of the current SQL: the earlier SQL may
have had a different length.

This is an **assumption, not proof**. A short hexadecimal value could instead
be corrupted or manually changed; neither its format nor a matching length
proves which SQL was historically applied. Normalizing it to the hash of the
current embedded SQL chooses upgrade availability over detecting all historical
drift. After normalization, the hash is a baseline for detecting subsequent
changes, not evidence that the current SQL was originally executed. Audit the
ledger and compare trusted backups or deployment records before accepting this
trade-off, especially for installations where the migration history is unclear.
Do not simply overwrite a suspected mismatch to make an upgrade proceed.

`consensus migrate version --db-url <database-url>` prints the schema version and
a per-version checksum classification line for every applied migration — the same
classification the server computes at boot. (`migrate` has no `status`
subcommand; its verbs are `run`, `version`, `rollback`, and `create`.)

| Classification | Meaning | Operator action |
| --- | --- | --- |
| `content-hash match` | A recorded content hash matches the embedded SQL; this is not independent proof of historical execution. | Continue normal checks. |
| `legacy-normalized` | A short legacy-format checksum was accepted under the assumption above and normalized to the current content hash. Its legacy origin must remain persistently identifiable after normalization and later restarts. | Review the original value and supporting records; retain the provenance for audit. |
| `genuine drift` | A nonempty recorded checksum is neither the current content hash nor an accepted legacy-format value, with a matching embedded migration. An applied version missing from both backends is separately reported as drift. | Investigate against trusted migration history and backups before applying pending migrations. |

A short checksum awaiting an upgrade is shown as `legacy-pending normalization`;
an empty checksum is shown as `checksum missing`, not as a match. Normalization
records the old and new checksums in `migration_checksum_normalizations` in the
same transaction as the rewrite, and logs `version`, `old_checksum`, and
`new_content_hash`. Past normalizations made before this audit table existed
cannot be reconstructed. A migration belonging to the other backend is excluded
from checksum comparison and the missing-file drift check. The runner blocks
applying pending migrations when drift is detected.

### Migration Safety

- Version-tracked in `schema_versions`
- Down migrations are destructive — test in staging first
- Back up the database and preserve migration provenance before upgrading.

---

## Step 3: Health Check

After startup, verify the server is healthy:

```bash
# Health endpoint (no auth required)
curl http://localhost:8090/api/v1/health

# Expected response: {"status":"ok","version":"0.1.0","uptime_seconds":...}

# Check with admin key
curl -H "Authorization: Bearer $CONSENSUS_API_KEY" http://localhost:8090/api/v1/sessions

# Expected response: {"sessions":[],"total":0}  (or session list)
```

### Health Check Indicators

| Check | Command | Expected |
|-------|---------|----------|
| Server running | `curl localhost:8090/api/v1/health` | HTTP 200, `status: ok` |
| DB connected | Health check includes DB | `database: connected` |
| Schema current | `./bin/consensus migrate version` | `Schema version: N` (latest) |
| Bootstrap key | Server stdout at startup | `Admin key: cs_ak_...` |
| LLM configured | Server logs | `consensus: starting` |

---

## Step 4: Verify Core Functionality

```bash
# 1. Create a test session
SESSION=$(curl -s -X POST http://localhost:8090/api/v1/sessions \
  -H "Authorization: Bearer $CONSENSUS_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"agent_name":"test-verify","goal":"smoke test"}')
echo "$SESSION" | head -c 200

# 2. List sessions
curl -s http://localhost:8090/api/v1/sessions \
  -H "Authorization: Bearer $CONSENSUS_API_KEY"

# 3. Check metrics
curl -s http://localhost:8090/api/v1/metrics \
  -H "Authorization: Bearer $CONSENSUS_API_KEY"
```

---

## Rollback

```bash
# 1. Stop the server
kill <PID>  # or systemctl stop consensus

# 2. Rollback the binary
cp bin/consensus.prev bin/consensus  # if you kept a backup

# 3. Rollback database (if schema changed)
./bin/consensus migrate rollback --db-url postgres://user:pass@host:5432/consensus

# 4. Restart
./bin/consensus serve --db-url postgres://user:pass@host:5432/consensus
```

---

## Verification

- [ ] Binary compiles: `make build`
- [ ] Migrations apply: `./bin/consensus migrate version --db-url postgres://user:***@host:5432/consensus`
- [ ] Server starts: `curl localhost:8090/api/v1/health` → 200
- [ ] Auth works: `curl` with API key → sessions list
- [ ] Bootstrap key printed on first startup

> **Trace**: `axiom:trace work_item=WI-019 spec=specs/009-deployment.md,specs/016-cli-interface.md doc=docs/runbooks/deployment.md`
