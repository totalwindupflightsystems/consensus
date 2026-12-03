# DOC-28 — re-evaluation of DOC-26 and DOC-27 against live HEAD

Tick: `consensus-foreman-2026-12-03-11-14-11`
Base: `origin/main` @ `4d957a09` (worktree `consensus-DOC-28`, branch `wt/DOC-28`)
Method: each dependency row's own acceptance command was re-executed at this HEAD
(stock tree, no product edits). Verdict per finding is backed by the recorded
command output below.

## Board integrity

```
$ boardctl -C . validate --fail-on dangling-dep
RESULT: OK (803 warning(s))
exit 0
```

Both dependency rows are present and dependency-resolvable; DOC-26 and DOC-27 are
`complete`, so DOC-28's `depends_on` edge is satisfied.

## DOC-26 — migration/troubleshooting runbooks cite removed CLI verbs

**Verdict: AMENDED, with one residual CURRENT defect.**

The runbooks were rewritten to the shipped verbs and the live binary accepts them.
Evidence (built from this HEAD: `CGO_ENABLED=0 go build -o … ./cmd/consensus`):

```
$ consensus migrate --help
Available Commands:
  create      Create a new migration file
  rollback    Rollback the last migration
  run         Run all pending migrations
  version     Show current schema version
Flags:
      --db-url string   Database URL for direct migration (e.g. sqlite://dev.db)
```

Documented direct-DB invocations in `docs/runbooks/deployment.md:68-83` and
`docs/runbooks/troubleshooting.md:147-153` were executed against a throwaway
SQLite database, including the `--server` preflight bypass:

```
$ consensus migrate version --server http://127.0.0.1:19999 --db-url sqlite://…/probe.db
Schema version: 0
Pending: 36
exit 0

$ consensus migrate run --server http://127.0.0.1:19999 --db-url sqlite://…/probe.db
Applied 36 migration(s):
  - 001_initial_schema.sql
  … (36 files)
exit 0
```

No documented command in that path returned an unknown flag or a server-preflight
failure. `migrate rollback --help` also lists `--db-url` and `--server`.

**Residual CURRENT defect (new, precise):** `docs/runbooks/deployment.md:107`
says "`consensus migrate status` reports per-version checksum classifications",
but `status` is not a `migrate` subcommand at this HEAD — the binary treats the
token as the parent `migrate` command and tries the server:

```
$ consensus migrate status
consensus: cannot connect to Consensus server at http://localhost:8090 — is it running?
  (dial tcp 127.0.0.1:8090: connect: connection refused)
```

The checksum-classification table that follows that sentence has no verb that
prints it. This is a documentation defect of the same class DOC-26 targeted, so
it is recorded here as CURRENT rather than silently inherited.

## DOC-27 — H3 integration doc contradicted the shipped adapter

**Verdict: STALE (already fixed) — verified by the row's own verify commands and by
source.**

Row verify commands, run at this HEAD:

```
$ grep -n 'H3 is a library, not mounted' docs/INTEGRATION.md            -> no match, exit 1
$ grep -n 'next step and will make the H3 endpoints' docs/INTEGRATION.md -> no match, exit 1
$ grep -n 'H3 is a library, not mounted' skills/consensus-usage/SKILL.md -> no match, exit 1
$ grep -c '/v1/sessions/' docs/INTEGRATION.md                            -> 1
```

Source proof that the mount the doc now describes is the shipped one:

```
cmd/consensus/main.go:508:  h3Srv := h3.NewServer(database, h3.NewServiceAdapter(apiSrv.Service(), database))
internal/shim/h3/server.go:253: // NewServer creates an H3 protocol shim server.
internal/shim/h3/server.go:266: s.mux.HandleFunc("/v1/sessions/", s.handleSessionGet)
internal/shim/h3/service_adapter.go:5: // (shim/h3 ← api).
```

`docs/INTEGRATION.md:335` names the `/v1/sessions/` route family, which the
mounted H3 server serves from `internal/shim/h3/server.go`. No contradiction
remains between the integration doc and the shipped mount.

## Summary

| Finding | Verdict | Evidence |
| --- | --- | --- |
| DOC-26 (stale migration verbs / `--db`) | AMENDED — verbs fixed and executed green; **one residual CURRENT at deployment.md:107 (`migrate status` does not exist)** | binary `--help`, live `migrate version`/`migrate run` against throwaway SQLite (rc 0), `migrate status` probe |
| DOC-27 (H3 not-mounted claims) | STALE — already fixed | 4 verify greps (3 × exit 1, 1 count = 1) + mount proof at `cmd/consensus/main.go:508`, `internal/shim/h3/server.go:266` |

Follow-up for the next tick: file a one-line doc row for
`docs/runbooks/deployment.md:107` (`migrate status` → the verb that actually prints
checksum classifications, or drop the sentence and the table's lead-in).
