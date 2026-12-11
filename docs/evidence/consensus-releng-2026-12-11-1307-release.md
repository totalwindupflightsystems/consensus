# consensus v0.2.0 release readiness — NO CUT (s10 root cause measured)

- Tick: `consensus-releng-2026-12-11-13-07-22`
- Measured: 2026-12-11T13:10Z–14:05Z (UTC)
- Repo: `totalwindupflightsystems/consensus` (`git remote -v` origin = `https://github.com/totalwindupflightsystems/consensus.git`, default branch `main` per `git ls-remote --symref origin HEAD`)
- Candidate (authority tip, full SHA): `b075687f4e9beedeadbce914a5bf1e54c703b30b` (`ops: record consensus sidecar state`, 2026-12-11T07:06:33-05:00)
- Prior published digest tip: `d61fc23751f7ae036e00f4603b7ca1719d361b6a` (tick `consensus-releng-2026-12-11-08-55-40`)
- Board: `.coding-hermes/board/tasks.jsonl` at `origin/main`, 614 rows — 588 complete, 20 pending, 2 in_progress (`README-16`, `RELEASE-CONSENSUS-015`), 2 blocked (`RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014`), 2 closed. Newest `defer_review_by` 2026-12-21; no pending defer date has passed.
- Contention preflight: `scripts/contention-census.sh` found no runner owning the checkout; newest wave manifest `consensus-foreman-2026-12-11-02-50-42.json` (mtime 2026-12-10 22:45) names no worktree.
- Pass class: **full verification of a changed digest**, product-path delta zero.

## Decision

**NO CUT.** No tag created or moved, no Release object created or edited, no artifact built for
publication, no worker dispatched. Proposed version remains **v0.2.0** (minor), still *proposed*: no
owner statement names v0.2.0 and a baseline, so `RELEASE-CONSENSUS-014` keeps the authorization
blocker.

## Interval since the prior digest (`d61fc237..b075687f`)

Product-path diff is **empty**:

```
git diff --name-only d61fc237 b075687f -- . ':!.coding-hermes' ':!docs/evidence' ':!reports'
→ (no paths)
```

Full diff is bookkeeping/evidence only: `board/events.jsonl`, `board/tasks.jsonl`,
`docs/evidence/consensus-releng-2026-12-11-08-55-40-release.md`,
`docs/evidence/consensus-releng-2026-12-11-0855/{battery-full-11.log,battery-confirm-s9-s10.log}`.

Hosted CI re-checked at the current tip by exact SHA: run **48779434923** (`ci.yml`, `headSha`
`b075687f…`) conclusion **success**, job census **11 success / 2 skipped / 0 failed** — the same
skipped pair (`GitReins Evaluator (Tier 2)`, `E2E (Real LLM)`, both gated to
`workflow_dispatch`/`schedule`/`pull_request`) that keeps this lane's tier-2 leg absent.

Because no product path moved, the product conclusions of the 08:55 pass are **carried, bound to
`d61fc237`**: census `v0.1.0..d61fc237` (283 non-merge commits, feat 3 / fix 37, 0 breaking markers,
mechanical minor), release-driver dry run 5/5, battery 9/11. They are not re-decided here; the new
measurement below is what this pass adds.

## New measurement 1 — `s10_mcp_tool_call` root cause (product, not harness ordering)

The 08:55 pass left s10's attribution UNVERIFIED (it failed 2/2 with *different* tool-routing errors
and was filed as `RELEASE-CONSENSUS-016`). This pass isolated it.

`bash scripts/e2e/harness-scenarios.sh --scenarios s10` at `b075687f` (isolated worktree
`consensus-wt-releng-1307`, product build inputs identical to the candidate — the only delta is
`docs/release.md` + `scripts/release.sh` + two shell test pins), provider-health OK
(`deepseek-v4-flash` @ `https://api.deepseek.com/v1`):

```
{"scenario":"s10_mcp_tool_call","status":"fail","detail":"MCP result/idle not observed:
 token=SCN-S10-MCP-ECHO status=idle matching_results=0
 sid=a81a95a1-4a84-4e02-b315-5dd757a19a7d; last_tool_error=bash: go_native \"bash\":
 shell: exit code 7: curl: (7) Failed to connect to 127.0.0.1 port 18460 after 0 ms:
 Could not connect to server; no audit_logs.error_message"}
```

Log: `docs/evidence/consensus-releng-2026-12-11-1307/battery-s10-solo.log`, sha256
`05476ec124d2edc5b5706742965c8ece5db7549c7e0d6637d0f0137521325516`.

**This is not ordering and not model non-compliance.** Running s10 alone removes the s9
server-reboot neighbour, and the model *did* invoke its bash tool; the tool's child simply could not
reach the server. Isolated red/green probe of the shell sandbox (host control listener on
`127.0.0.1:18499`):

```
host control (no sandbox)                                   -> 200
exact product args  bwrap --unshare-all --ro-bind / / …     -> curl exit 7 (refused)
same args + --share-net                                     -> 200
```

Code locus: `internal/tools/native.go:608` (`nativeShell`), whose comment declares *filesystem write*
isolation — "This is filesystem write isolation, not a confidentiality boundary for host reads" —
while the argument list uses `--unshare-all`, which also includes `--unshare-net`. The declared
contract and the enforced contract disagree: the shell has no network at all.

Regression window: the 2026-12-08 battery at `b47b7d71` did **not** list s10 among its failures, and
`b47b7d71` is an ancestor of the containment merge `53e1f6c7`
(`merge: SCN-CONSENSUS-038 — confine native shell writes to the session workspace`, 2026-12-10).
The network severance therefore landed inside `v0.1.0..candidate`, which places s10's failure in the
v0.2.0 window as a product-class regression rather than a standing harness quirk.

Blast radius beyond the battery: any session where the model shells out to curl/wget/go-get/pip
against a local or remote service now fails closed with exit 7. s9's full-run failure
("budget-leg work file missing") is **not** attributed here — it passed in its own confirm run and
stays classified flaky (1 pass / 1 fail on identical bytes).

## New measurement 2 — recovered `RELEASE-CONSENSUS-015` implementation

The cut-contract handoff `/handoff/consensus/foreman/2026-12-11T1205Z` (namespace `consensus`) records
that tick `consensus-foreman-2026-12-11-11-34-15` ran a worker on this row and that the worker left an
uncommitted tree in the shared checkout: `docs/release.md`, `scripts/release.sh`,
`scripts/test-release-tag-collision.sh` modified and `scripts/test-release-notes-gate.sh` untracked —
exactly `RELEASE-CONSENSUS-015`'s scope, which the foreman had set `in_progress`. No wave manifest or
process owned it (`contention-census.sh` clean, worktree sweep clean), so it was orphaned work, not a
live run. (This pass first attributed the tree to releng tick
`consensus-releng-2026-12-11-11-41-30`; the handoff supersedes that — that tick's rows were harvested
by `0ffabffa` but it disclaimed owning the dirty tree, and correction is recorded below.)

Recovered into isolated worktree `consensus-wt-releng-1307` on top of `b075687f` and re-measured:

```
bash scripts/test-release-notes-gate.sh    -> scenarios passed: 5/5   (rc 0)
   notes-missing / notes-stale / notes-present-and-matching / notes-newer / notes-no-version
bash scripts/test-release-tag-collision.sh -> scenarios passed: 4/4   (rc 0)
   local-collision / origin-collision / free-tag-free (OK [6/6]) / lsremote-error
```

Landed as branch **`releng-015-recovery` @ `9160cc60359115e787f2d565f85faf98b171707a`**, pushed, and
opened as **PR #2** (`https://github.com/totalwindupflightsystems/consensus/pull/2`) so the change has
hosted CI and a landing path. It is **not** merged to `main`: this lane is verify-only, and `main`
keeps advertising an unreleased 0.2.0.

Honest limits of that verification: the full happy-path dry run **cannot** be re-proved before
landing, because `release.sh`'s gate order puts remote parity (`HEAD == origin/main`) *before* the new
notes gate, so a branch commit refuses at 2/6 by design. The notes arm is proven by its pin (5/5) and
the tag arm by its pin (4/4), not by a real-tree 6/6 run.

## Gates and blockers

| Gate | State at `b075687f` | Evidence |
|---|---|---|
| Version prep (VERSION / CHANGELOG / notes draft) | PASS (carried, product-identical) | `VERSION` 0.2.0, `CHANGELOG` `[0.2.0]`, `docs/release/v0.2.0-notes.md`; 08:55 dry run 5/5 |
| Exact-SHA hosted CI | PASS — 11 success / 2 skipped | run 48779434923 |
| Hosted tier-2 grading at candidate | **ABSENT** (job skipped, 0 steps) | `ci.yml` `if:`; `RELEASE-CONSENSUS-012` owner-gated, deferred to 2026-12-21 |
| Candidate-bound live battery | **RED 9/11** — s10 now root-caused to product; s9 flaky 1P/1F | this artifact + 08:55 battery logs |
| Repository release driver dry run | PASS 5/5 at candidate (carried) | 08:55 artifact |
| Owner authorization naming v0.2.0 + baseline | **ABSENT** | `RELEASE-CONSENSUS-014`; only the v0.1.0-scoped statement in `RELEASE-CONSENSUS-3` |
| Curated notes consumed by publish path | **IMPLEMENTED, NOT LANDED** | branch `releng-015-recovery` @ `9160cc60`, PR #2, pins 5/5 + 4/4 |

Release surface unchanged: `git ls-remote --tags origin` -> `v0.1.0` only (annotated `9541a9ff`,
peeled `01487c2448ec778d6f7e5832beccf9f2fbb0f341`); `gh release list` -> one Release `v0.1.0`,
`isLatest`, `isDraft=false`, published 2026-12-01T20:10:52Z; no `v0.2.0` tag or Release anywhere.

## Writes this pass

- `docs/evidence/consensus-releng-2026-12-11-1307/` — this artifact + the solo s10 battery log.
- `RELEASE-CONSENSUS-016` — audit event carrying the measured attribution and the fix direction
  (status untouched: the 11/11 goal it names is still unmet).
- `RELEASE-CONSENSUS-015` — note carrying the recovery state, branch SHA and pin results; the row is
  returned to `pending` so a foreman can land and judge it instead of re-implementing it.
- Branch `releng-015-recovery` + PR #2 (preservation + hosted CI), not merged.
- No tag, no Release, no asset, no worker.

## Unverified / carried

- Hosted tier-2 verdict at the candidate: ABSENT (skipped job) — carried, never counted green.
- s9_compaction: 1 pass / 1 fail on identical bytes — flaky, not green.
- Compatibility/API surface review and dependency-advisory audit: carried from
  `RELEASE-CONSENSUS-006`, not re-run; `go.mod` not re-audited.
- The 015 pins prove the shell-level gate arms; they do not prove the post-publish Release-body edit
  against a live Release, which can only be observed after an authorized cut.

## Pass discipline disclosures

- **Cheap-idle digest matched the immediately prior tick.** Tick `consensus-releng-2026-12-11-12-07-44`
  published digest *tip `b075687f`, 20 pending (19 deferred, 016 not deferred), claims `README-16` +
  `RELEASE-CONSENSUS-015`, blocked 012/014, newest defer 2026-12-21* — byte-identical to this pass's
  first-turn digest. The mandated first-turn exit therefore arguably applied. This pass measured the
  board and commit range before reading the ledger digest, so it did not exit; it ran a full sweep.
  That record itself declares "partial sweep … do not treat as complete cheap-idle baseline" (it ran no
  battery and no dry run), which is why the sweep was not treated as a pure carry — but the deviation
  is stated here rather than left implicit. The two new measurements above are the justification that
  the extra pass produced facts, not repetition.
- **Attribution correction.** The first committed version of this artifact (carrier `68277582`, sha256
  `c9776affb2bb1399da52956ec01869c9bdb96c2197b9b2535d1f45719197c481`) named releng tick
  `consensus-releng-2026-12-11-11-41-30` as the source of the orphaned 015 tree. The foreman handoff
  `/handoff/consensus/foreman/2026-12-11T1205Z` supersedes that: the tree came from the worker run by
  tick `consensus-foreman-2026-12-11-11-34-15`. The 015 row note carries the same correction.
- **Board carrier push.** Board commits are landed by this lane directly on `main` (the board is
  append-only JSONL with no PR path); product/tooling changes are not — the 015 change sits on a
  branch and a PR awaiting the owner lane's judge and merge.
