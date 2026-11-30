# QA-CONSENSUS-046 — chaos-disconnect graded OK while its suite was RED

Date: 2026-11-30
Evidence: `.coding-hermes/evidence/qa-2026-11-28-1536/` (battery consensus-qa-2026-11-28-15-36-34)
Driver: `~/.hermes/scripts/bunker-qa.sh` (fleet-shared, lives outside this repo)
Verdict rows: cycle1/cycle2 `agent-evidence.jsonl` line 20; summary line 21.

## The defect

The chaos-disconnect cell cuts the network (dead proxy `127.0.0.1:9` + `GOPROXY=off`,
`NETWORK_CUT_APPLIED` marker) and runs the native go suite under the cut. Its grading
ladder ended in a catch-all arm:

```bash
else cell chaos-disconnect OK "chaos-disconnect tests: fails fast on disconnect (rc=\$disc_rc): \$(head -2 \$LOGD/disc.log)"; fi
```

`go test` exits **1** when tests FAIL. Any non-zero rc that survived the infra-refusal
classifiers (empty log, invalid log, 124 hang, 127 command-not-found, build-incomplete,
env-blocked, missing deps, missing runner) landed in this arm and was graded **OK** as
"fails fast on disconnect". The cell's preserved log proves the suite genuinely ran and
failed under the cut:

```
--- FAIL: TestLLMClient_FastFailOnInvalidKey (7.01s)
    fastfail_test.go:44: expected HTTP 401 in error, got: llm: all retries exhausted
      (4 attempts): llm: http request failed: Post "https://api.deepseek.com/v1/chat/completions":
      proxyconnect tcp: dial tcp 127.0.0.1:9: connect: connection refused
FAIL
FAIL    github.com/wojons/consensus/internal/llm    7.311s
FAIL
```

Both cycles recorded `status=OK, detail="fails fast on disconnect (rc=1)"` and the
battery summary printed **"chaos-disconnect OK — NETWORK_CUT_APPLIED, suite green under
the cut"** — a green claim written over a FAIL log.

## The driver fix (bunker-qa.sh, chaos-disconnect final grading arm only)

The final arm now grades FAIL with the failing package, failing test, and suite rc
extracted from the log (`grep -m1 '^FAIL<ws>'` → package, `grep -m1 '^--- FAIL'` → test),
and OK is never emitted for the disconnect cut (rc=0 keeps the existing conservative
INFO arm "passes with network cut (no network dep)"). Diff hunk (context lines show the
preceding ladder arms, unchanged):

```diff
 elif go_suite_env_failure \$LOGD/disc.log; then cell chaos-disconnect INFO "ENV-BLOCKED: the go suite failed because the test host lacks a build tool (\`make\` on JIT agents, measured 2026-09-19) — the disconnect cut was exercised against a broken build, no disconnect finding (rc=\$disc_rc): \$(grep -m1 -E 'exec: .* executable file not found' \$LOGD/disc.log)"
 elif suite_deps_missing \$LOGD/disc.log; then cell chaos-disconnect UNVERIFIED "missing test dependencies — the suite NEVER RAN, so the network cut was never exercised; INFRA-FAIL, not a disconnect result (rc=\$disc_rc): \$(suite_deps_missing_cause \$LOGD/disc.log)"
 elif native_runner_missing \$LOGD/disc.log; then cell chaos-disconnect UNVERIFIED "native runner missing (rc=\$disc_rc) - the suite NEVER RAN, so the network cut was never exercised; INFRA-FAIL, not a disconnect result: \$(native_runner_missing_cause \$LOGD/disc.log)"
-else cell chaos-disconnect OK "chaos-disconnect tests: fails fast on disconnect (rc=\$disc_rc): \$(head -2 \$LOGD/disc.log)"; fi
+else
+  # QA-CONSENSUS-046 (2026-11-30): the old final arm graded ANY non-zero rc as
+  # OK "fails fast on disconnect" — a RED go suite (rc=1) under the cut was read
+  # as the success arm and the summary printed "suite green under the cut" over
+  # a FAIL log (consensus qa-2026-11-28-1536: internal/llm,
+  # TestLLMClient_FastFailOnInvalidKey, suite rc=1). Reaching this arm means the
+  # suite RAN (no infra-refusal classifier above fired) and exited non-zero, so
+  # grade FAIL with the failing package + failing test + suite rc extracted from
+  # the log. OK is not emitted here; rc=0 stays INFO (arm above: suite passes
+  # under the cut = no network dependency).
+  disc_fail_pkg=\$(grep -m1 '^FAIL[[:space:]]' \$LOGD/disc.log 2>/dev/null | awk '{print \$2}')
+  disc_fail_test=\$(grep -m1 '^--- FAIL' \$LOGD/disc.log 2>/dev/null | awk '{print \$3}')
+  cell chaos-disconnect FAIL "suite RED under the cut: failing package \${disc_fail_pkg:-unknown}, failing test \${disc_fail_test:-unknown}, suite rc=\$disc_rc — a non-zero suite exit is a failing suite, not a fast-fail success (QA-CONSENSUS-046): \$(grep -m1 '^--- FAIL' \$LOGD/disc.log 2>/dev/null | head -1)"; fi
```

(`\$` forms are the generator-heredoc escapes of the generated agent script; the rendered
agent-side code is the de-escaped form.)

## Verification

`bash -n` on bunker-qa.sh and on the rendered grading fragment: both pass.

Grading demonstration — the PRESERVED c1 log (recorded rc=1 per
cycle1-agent-evidence.jsonl line 20) fed through the fixed grading path extracted live
from the patched script (infra-classifier functions in their real bodies; cut-execution
leg NOT run; `cell()` stubbed to print the verdict row):

```
=== case: PRESERVED c1 log — go suite RED under the cut (disc_rc=1) ===
cell chaos-disconnect status=FAIL detail=suite RED under the cut: failing package github.com/wojons/consensus/internal/llm, failing test TestLLMClient_FastFailOnInvalidKey, suite rc=1 — a non-zero suite exit is a failing suite, not a fast-fail success (QA-CONSENSUS-046): --- FAIL: TestLLMClient_FastFailOnInvalidKey (7.01s)

=== case: green control — suite passes under the cut (disc_rc=0) ===
cell chaos-disconnect status=INFO detail=passes with network cut (no network dep)

=== case: non-go rc=2 log — no FAIL lines to attribute (disc_rc=2) ===
cell chaos-disconnect status=FAIL detail=suite RED under the cut: failing package unknown, failing test unknown, suite rc=2 — a non-zero suite exit is a failing suite, not a fast-fail success (QA-CONSENSUS-046):
```

- Preserved FAIL log → **FAIL** with package `github.com/wojons/consensus/internal/llm`,
  test `TestLLMClient_FastFailOnInvalidKey`, rc=1 (was: OK "fails fast").
- Green control stays INFO — the fix does not over-fire on a passing suite.
- A non-zero rc with no attributable FAIL lines still grades FAIL with `unknown`
  attribution — it never fabricates a package/test name, and never claims green.

## Scope and residuals

- NO corrected full cell/battery run was performed. The disconnect cut executes only
  inside the generated `qa-run.sh` shipped to a JIT bunker agent; bunker-qa.sh exposes no
  per-cell standalone entrypoint (`run|launch|collect` only), so a corrected cell run
  would mean spawning a fresh agent and re-running the battery against a different tree
  than the one the 2026-11-28 evidence was recorded at. Per the work order this was not
  forced; the grading-function demonstration above is the proof. The next scheduled
  consensus QA battery will exercise the fixed grading live.
- The two false-OK evidence rows (cycle1/cycle2 jsonl line 20) are preserved unedited;
  `battery-summary.txt` carries the corrected FAIL verdict plus a dated CORRECTION note
  (original grading preserved in that file's git history).
