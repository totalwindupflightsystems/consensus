# DF-CONSENSUS-074 — live ten-turn witness (2026-12-02)

Row: DF-CONSENSUS-074 "sqlite database-is-locked on planning path: remove self-contention".
Scope of this witness: the criterion's LIVE arm —

> ten consecutive POST /api/v1/sessions/1/message calls on a fresh sqlite instance each
> return HTTP 200 and `grep -ci 'database is locked'` on the serve log prints 0

The Tier-2 judge (run `job-75891a8d86f5438796ed98cbc56a1a15`) verified every other arm and marked only
this live arm unproven when its iteration cap (120) fired mid-attempt — a budget artifact, not a code
finding. This document supplies the missing witness from a direct foreman run on the merged tree
(af6750db).

## Setup

- Binary: `go build -o <scratch>/consensus ./cmd/consensus` at af6750db (merged main, wave-recovery tick
  2026-12-02-09-14-18).
- Fresh sqlite instance: scratch DB created by first `serve` boot (no pre-existing sessions).
- Provider: documented mock env (`CONSENSUS_LLM_PROVIDER=mock CONSENSUS_MOCK_LLM=1`) — keyless, no
  external LLM calls; the defect under test is store self-contention, not provider behavior.
- Serve log redirected to a file so the grep arm reads the real server log.
- One session created (`cda410b8-8f1b-4941-b19a-8e954714596c`, goal: ten consecutive message turns).

## Verbatim probe output

```
session=cda410b8-8f1b-4941-b19a-8e954714596c
turn=1 http=200
turn=2 http=200
turn=3 http=200
turn=4 http=200
turn=5 http=200
turn=6 http=200
turn=7 http=200
turn=8 http=200
turn=9 http=200
turn=10 http=200
RESULT: 200s=10 non200=0
--- serve log 'database is locked' count ---
0
```

## What the fix does (confirmed by judge run above)

- `BeginWriteTx` = `BEGIN IMMEDIATE` on a dedicated `*sql.Conn` (`internal/db/sqlite/sqlite.go:97-117`) —
  removes the deferred-transaction snapshot upgrade race behind SQLITE_BUSY_SNAPSHOT (517).
- Planning write transaction opens lazily on first WRITE (`internal/harness/planning_tx.go`, `Exec ->
  open(ctx, true)`), so read-only turns no longer hold a write lock.
- `docs/CONFIG.md:225-244` documents WAL + per-connection busy_timeout and states explicitly that
  busy_timeout alone does not cover 517.
- Regression tests: `internal/db/sqlite/sqlite_lock_test.go` (3), `internal/harness/planning_tx_test.go`
  (5), `planning_busy_test.go` — all green on the merged tree
  (`go test -count=1 -short ./internal/harness/ ./internal/db/sqlite/` -> ok).

## Evidence chain

- Worker commit `01a1403c` (army of the fix), product merge `8b705581` (judge cites), merged at tip
  `af6750db` (current main, pushed).
- Judge: `job-75891a8d86f5438796ed98cbc56a1a15`, Tier 1 PASS, all arms graded green except the live arm
  (cap fired at 120.5 iterations while attempting it).
- This direct witness: 10/10 HTTP 200, zero locked-database log lines.
