# SCN-CONSENSUS-028 — quote-safe memory_state_change commit path

Row: SCN-CONSENSUS-028 (P1) — s5_containment repeatedly died with
`commit: memory state changes: memory_state_change "INSERT INTO audit_logs …"` when the model
monologue carried an apostrophe.

## Symptom (measured)

`docs/testing/scn-025-s2-flake.md` window tables: s5 in 5 of 17 post-fix runs, three of them
with the identical commit error. The failing statement is model-authored SQL: the planning
prompt tells the model that `memory_state_changes` entries are **full SQL statements**
(`internal/harness/planning.go:1894`), so a monologue like `It wasn't authorized` terminates
the string literal early and the whole commit fails.

Path: `internal/harness/planning.go` ActionCommit → `applyMemoryStateChanges` →
`executeStatement` (`internal/harness/executor.go`), and the same loop in
`internal/harness/executor.go` for `output.MemoryStateChanges`.

## Root cause

`executeStatement` executed the model-authored statement verbatim. `WriteAuditLog`
(`internal/harness/audit.go:55`) already binds parameters and was **not** involved; the defect
is in the model-SQL execution path, not the harness-constructed INSERT.

## Fix

`internal/harness/executor.go` (commit a84fc3f4):

- New `repairUnescapedQuotes(stmt)` scanner doubles apostrophes that appear inside a SQL string
  literal but cannot terminate it, recognises pre-escaped `''` pairs and empty literals, and
  leaves them alone.
- Repair runs **only after an execution failure** — well-formed SQL is byte-identical to
  before — and the repaired statement is re-validated against the same tier policy
  (`security.EnforceTieredPolicy`) before a single retry, so containment/trust classification is
  not weakened. If the retry also fails, the ORIGINAL error is reported.

## Regression tests (all PASS, quoted)

```
=== RUN   TestSCN028_Premise_BrokenInsertFailsRaw
--- PASS: TestSCN028_Premise_BrokenInsertFailsRaw (0.02s)
=== RUN   TestSCN028_ApostropheMemoryStateChangeCommitsCleanly
--- PASS: TestSCN028_ApostropheMemoryStateChangeCommitsCleanly (0.02s)
=== RUN   TestSCN028_ApostropheMemoryStateChangeViaExecutorPath
--- PASS: TestSCN028_ApostropheMemoryStateChangeViaExecutorPath (0.02s)
```

The premise test proves the raw unescaped INSERT still fails (the bug is real); the other two
commit an apostrophe-containing memory_state_change through both execution paths and read the
audit row back.

## Live window (row AC arm 1)

3 consecutive scenario-scoped runs at the fix tree a84fc3f4, fresh ports:

| # | port | command | result |
|---|------|---------|--------|
| 1 | 20911 | `PORT=20911 bash scripts/e2e/harness-scenarios.sh --scenarios s5_containment --auto-approve` | s5_containment=PASS, failures: 0, rc=0 |
| 2 | 20912 | `PORT=20912 …` | s5_containment=PASS, failures: 0, rc=0 |
| 3 | 20913 | `PORT=20913 …` | s5_containment=PASS, failures: 0, rc=0 |

Run summaries captured 2026-11-29 19:33–19:39 UTC (see the tick evidence capture
`~/.hermes/cache/scratch/scn028-run1..3.log`); each log ends with the summary block quoted above.

## Gates at the fix tree

- `go build ./...` rc=0
- `go vet ./...` rc=0
- `gofmt -l` on the two changed files: empty
- `go test -short -count=1 ./...` rc=0

## Attribution notes

- Worker seat: requested glm-5.3-flash @ opencode-go-2; opencode-go-2 failed at session.create
  three times, the worker ran on zai-glm-default, and after a provider HTTP 500 it continued on
  the deepseek-flash @ deepseek-foreman fallback. The code and tests above were produced on that
  fallback seat; the foreman independently re-ran build/vet/gofmt/tests and the live window.
- s5 remains a live-model scenario; 3/3 greens here plus the deterministic regression tests are
  the evidence, not a claim of statistical immunity.
