# consensus v0.2.0 release readiness — NO CUT

- Tick: `consensus-releng-2026-12-11-08-55-40`
- Measured at: 2026-12-11T09:06Z–09:40Z (UTC), read-backs re-checked before delivery
- Repo: `totalwindupflightsystems/consensus` (`git remote -v` origin = `https://github.com/totalwindupflightsystems/consensus.git`, default branch `main`)
- Candidate (authority tip, full SHA): `d61fc23751f7ae036e00f4603b7ca1719d361b6a` (`ops: annotate probe pool owner decision`, 2026-12-11T07:05Z)
- Prior published digest tip: `6845d6d8831c12d8459824149474f469d4b96b35` (tick `consensus-releng-2026-12-10-17-51-16`, bounded carry)
- Board: `.coding-hermes/board/tasks.jsonl`, 613 rows on `origin/main`, 23 non-terminal (21 pending, 1 in_progress `README-16`, 2 blocked `RELEASE-CONSENSUS-012/014`), no pending `defer_review_by` date in the past
- Isolated worktree: `consensus-releng-2026-12-11-0855` (detached at the candidate; `git status --porcelain` = 0 lines at start)
- Pass class: **full verification of a changed digest** — the tip moved over product code this interval, not bookkeeping only

## Decision

**NO CUT.** No tag object created or moved, no GitHub Release object created or edited, no artifact
built, no release-notes file edited, no worker dispatched (WAVE_BUDGET 2 unused — the remaining
blocking gates are owner- and defect-owned, and this lane verifies rather than develops).

Proposed version remains **v0.2.0** (minor). It is *proposed*, not authorized: no owner statement
naming v0.2.0 and a baseline has landed (the 2026-11-29 owner statement quoted in
`RELEASE-CONSENSUS-3` authorized the v0.1.0 cut only).

## Interval since the prior digest (`6845d6d8..d61fc237`)

15 files changed, 1013 insertions(+), 60 deletions(-). Twelve are product/test paths:

```
README.md, docs/TOOLS.md
internal/compression/worker.go            (+ scn031_degenerate_test.go, scn039_test.go, worker_test.go)
internal/harness/planning.go              (+ scn037_prompt_order_test.go)
internal/tools/native.go                  (+ native_symlink_test.go, shell_containment_test.go)
scripts/e2e/harness-scenarios.sh
```

The remainder is board / evidence / ops bookkeeping. Product-relevant commits in the interval:

```
9fe2d8ba fix(tools): confine native file handlers against symlink workspace escapes (SCN-CONSENSUS-041)
53e1f6c7 merge: SCN-CONSENSUS-038 — confine native shell writes to the session workspace
2e23347e fix: order tool-exchange replay before pending instructions in planning context (SCN-CONSENSUS-037)
f5f86298 fix: guard accepted compression summaries — prevent empty compressed memories (SCN-CONSENSUS-039)
d763130b merge: SCN-CONSENSUS-039 ; 52db1fca merge: SCN-CONSENSUS-037
```

## Census — `v0.1.0..d61fc237` (fresh, not carried)

Baseline resolved from the release remote: `origin` tag `v0.1.0` -> object `9541a9ff11c71f9b24a10b314fb4ded43e1e8ac`, peeled
`01487c2448ec778d6f7e5832beccf9f2fbb0f341`, ancestor of `main` proven before use.

```
range=v0.1.0..d61fc237  conventional-commit-census.py  (non-merge)
  non_merge_total=283   sum_check=283
  feat=3   fix=37   chore=42   docs=48   test=7   style=1   other_conventional=144
  non_conventional=1   recognized_conventional=138 (subtotal, not a separate bucket)
  breaking_subjects=0   breaking_footers=0   =>  bump_rule=minor
```

No breaking marker appears in any subject or footer in the range, so the mechanical bump is minor.
Absence of breaking markers is not itself proof of API compatibility; the compatibility surface was
not re-reviewed this pass.

## Mechanical gate — repository release driver, read-only dry run

Run inside the isolated worktree at the exact candidate (`bash scripts/release.sh --dry-run`), exit 0:

```
OK  [1/5] clean tree
OK  [2/5] remote parity 0/0 (HEAD == origin/main at d61fc23751f7)
OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])
OK  [4/5] CI green on HEAD (run 48733549353 succeeded for d61fc23751f7)
OK  [5/5] tag v0.2.0 is free (no local or origin tag)
Dry run: no tag was created and nothing was pushed.
```

## Hosted CI at the candidate

`gh run list --repo totalwindupflightsystems/consensus` -> run **48733549353**, `headSha`
`d61fc23751f7…`, conclusion **success**. Per-job census: **11 success / 2 skipped / 0 failed**.

Skipped by workflow `if:` (both gated to `workflow_dispatch` | `schedule` | pull_request in
`.github/workflows/ci.yml`), so they never execute on a branch or tag push:

- `GitReins Evaluator (Tier 2)` — 0 steps (basis of `RELEASE-CONSENSUS-012`)
- `E2E (Real LLM)` — 0 steps

A skipped required leg is not green. Candidate tier-2 grading remains absent.

## Candidate-bound live scenario battery (new evidence this pass)

`scripts/e2e/harness-scenarios.sh` executed in the isolated worktree at `d61fc237`. Provider-health
preflight returned 200 (`deepseek-v4-flash` @ `https://api.deepseek.com/v1`). Logs are committed:

- `battery-full-11.log` — full 11-scenario run
- `battery-confirm-s9-s10.log` — confirmation run of the two failures, selector `--scenarios s9,s10`

```
full run (11):   s1 PASS  s2 PASS  s3 PASS  s4 PASS  s5 PASS  s6 PASS
                 s8 PASS  s9 FAIL  s10 FAIL  s13 PASS  s15 PASS      => 9/11 pass
confirm run (2): s9 PASS  s10 FAIL                                   => 1/2 pass
```

Reading the two failures against the 2026-12-08 battery recorded in `RELEASE-CONSENSUS-014`
(4/11 red: s2, s5, s9, s15 at `b47b7d71`):

- **s2_read_file, s5_containment, s15_task_completion now PASS** — the SCN-CONSENSUS-037/038/040
  fixes are verified live at this candidate, not merely closed on the board.
- **s9_compaction** — FAIL in the full run at leg 2 ("session idle but the budget-leg work file is
  missing or wrong"), PASS in the confirmation run including leg 3 (compaction ran live: queue item
  completed, summarizer `deepseek-v4-flash` via the local embeddings stand-in). One pass / one fail on
  identical code = flake, load- or model-compliance-sensitive. Not deterministic; not a green gate.
- **s10_mcp_tool_call** — FAIL in both runs (2/2), with *different* tool-routing errors:
  - full run: `bash: go_native "bash": shell: exit code 7: curl: (7) Failed to connect to 127.0.0.1 port 18460`
  - confirm run: `get_session_status: tool "get_session_status" is not registered or enabled`
  - both runs: `matching_results=0` — the `SCN-S10-MCP-ECHO` token never reached the MCP result table.
  - Attribution (product vs harness/model-compliance) is **UNVERIFIED**. The scenario asks the model to
    run a bash script that calls `${BASE}/mcp`; the model instead invoked a tool name directly in one
    run and hit a dead server in the other. The 2026-12-08 battery did not list s10 among its four
    failures, so the regression window lies inside `v0.1.0..d61fc237`, but no commit is implicated here.

Gate (c) of the cut contract is therefore **measurably red at the candidate**: 9/11 with one
deterministic failure. That is better than the carried "4/11 failed" record and still not a pass.

## Release surface

- `git ls-remote --tags origin` -> `v0.1.0` only (`9541a9ff`, peeled `01487c24`); no `v0.2.0` anywhere.
- `gh release list --json tagName,name,isLatest` -> one Release, `v0.1.0`, `isLatest=true`.
- `VERSION` = `0.2.0`; `CHANGELOG.md` newest heading `[0.2.0] — 2026-12-08`; curated draft
  `docs/release/v0.2.0-notes.md` present. Version prep was completed by `RELEASE-CONSENSUS-013`, and
  `main` has been advertising an unreleased 0.2.0 since 2026-12-08 — the known cost of stamping ahead
  of an authorized cut, not a new finding.
- Publisher: `.github/workflows/release.yml` on `v*` tag push -> GoReleaser (`.goreleaser.yaml`), so the
  tag push *is* the publication action; `gh release create` must not be run for the same version.
- `RELEASE-CONSENSUS-015` premise re-verified at this tree: no step consumes
  `docs/release/v0.2.0-notes.md`; GoReleaser generates the body from commits. The sanctioned remediation
  after a green release run is `gh release edit v0.2.0 --title <t> --notes-file <curated>.md` on the same
  Release object (single publication stands).

## Gates and blockers

| Gate | State at `d61fc237` | Evidence |
|---|---|---|
| Version prep (VERSION / CHANGELOG / notes draft) | PASS | dry-run gate 3/5; `RELEASE-CONSENSUS-013` complete |
| Exact-SHA hosted CI | PASS (11 success) | run 48733549353 |
| Hosted tier-2 grading at candidate | **ABSENT** (job skipped, 0 steps) | `ci.yml` `if:` block; `RELEASE-CONSENSUS-012` remains blocked |
| Candidate-bound live battery | **RED 9/11** (s10 2/2, s9 1/2) | committed battery logs |
| Repository release driver dry run | PASS 5/5, tag free | this artifact |
| Owner authorization naming v0.2.0 + baseline | **ABSENT** | `RELEASE-CONSENSUS-014`; only v0.1.0-scoped owner statement on record |
| Curated notes consumed by publish path | **ABSENT** (mitigation available) | `RELEASE-CONSENSUS-015` |

## Writes this pass

- `docs/evidence/consensus-releng-2026-12-11-0855/` (this file + two battery logs), committed with the
  board refresh.
- `RELEASE-CONSENSUS-014` refreshed in place (candidate, battery result, blocker states) — no duplicate
  cut row.
- `RELEASE-CONSENSUS-015` refreshed with the re-verified premise; stays pending.
- `RELEASE-CONSENSUS-016` filed: reproduce and attribute the s10 failure, then drive the battery to a
  green candidate-bound run. This is the only item standing between gate (c) and a pass, apart from the
  owner word.
- No worker dispatched; the s10 attribution task is board-handed, not self-dispatched, because the lane
  is verify-only and WAVE_BUDGET was not needed for measurement.

## Unverified / carried

- Hosted tier-2 verdict at the candidate: ABSENT (skipped job), not carried as green.
- Local GitReins verdicts: nearest bindings are ancestors (`9fe2d8ba` pass_class=degraded ×3 runs,
  `b7a7a881` degraded, `d763130b` degraded, `53e1f6c7` judged NOT_VERIFIABLE for SCN-CONSENSUS-038).
  No verdict carries `d61fc237`; none of these is release-wide.
- Compatibility/API surface review and dependency-advisory audit: carried from `RELEASE-CONSENSUS-006`
  and not re-run this pass; `go.mod` was not re-audited.
- s10 root cause: UNVERIFIED (product vs harness/model routing) — filed as `RELEASE-CONSENSUS-016`.
