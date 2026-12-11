# consensus v0.2.0 release readiness — NO CUT (hosted tier-2 red root-caused on PR #2)

- Tick: `consensus-releng-2026-12-11-13-30-40`
- Measured: 2026-12-11T13:31Z–13:42Z (UTC)
- Repo: `totalwindupflightsystems/consensus` (`git remote -v` origin = `https://github.com/totalwindupflightsystems/consensus.git`; default branch `main` per `git ls-remote --symref origin HEAD` = `ref: refs/heads/main HEAD`, exit 0)
- Candidate (authority tip, full SHA): `1f47205bfb366be47ee3d55994b3c255b24d5492` (`board(releng): correct 015 worker attribution; rebind 016 evidence digest`, 2026-12-11T13:23:34Z)
- Prior published digest: tip `b075687f4e9beedeadbce914a5bf1e54c703b30b` (tick `consensus-releng-2026-12-11-13-07-22`), 20 pending, 2 in_progress (`README-16`, `RELEASE-CONSENSUS-015`)
- Board: `.coding-hermes/board/tasks.jsonl` at `origin/main`, 614 rows — 588 complete, 21 pending, 1 in_progress (`README-16`), 2 blocked (`RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014`), 2 closed. Newest `defer_review_by` 2026-12-21; no defer date has passed. Projection-only read of the whole file; 0 duplicate id lines.
- Contention preflight: `scripts/contention-census.sh` — no cwd owner inside the checkout; the only runner-name matches (`gitreins` pid 2244255 and its shells) resolve `cwd=/home/kara/worktrees/cf-lane/code-factory-releng`, i.e. ambient load in another repository. Newest wave manifest `consensus-foreman-2026-12-11-02-50-42.json` names no worktree.
- Pass class: **bounded carry of a bookkeeping-only digest move**, plus **one new measurement** (hosted tier-2 on a pull_request event).

## Decision

**NO CUT.** No tag created or moved, no Release object created or edited, no artifact built for
publication, no worker dispatched. Proposed version remains **v0.2.0** (minor), still *proposed*:
`RELEASE-CONSENSUS-014` keeps the authorization blocker.

## Interval since the prior digest (`b075687f..1f47205b`)

Four commits, every one this lane's own carrier: `68277582` (evidence artifact), `b5b011f5` (board:
016 audit event + 015 note), `b4bad277` (docs: attribution correction), `1f47205b` (board: 015
attribution correction + 016 evidence rebind).

Product-path diff over the pair is **empty**:

```
git diff --name-only b075687f 1f47205b -- . ':!.coding-hermes' ':!docs/evidence' ':!reports'
→ (no paths)
```

Row axis moved in one place and only in this lane's favour: `RELEASE-CONSENSUS-015` went
`in_progress → pending` (the 11:41 fire was interrupted mid-claim), so pending 20 → 21 and claims
2 → 1. No gate changed.

## Exact-SHA CI at the candidate

`gh run list --commit 1f47205bfb366be47ee3d55994b3c255b24d5492` → run **48791569981** (`CI`, push,
main), conclusion **success**, 2m1s. Job census: **11 success / 2 skipped / 0 failed**; the skipped
pair is the standing `E2E (Real LLM)` and `GitReins Evaluator (Tier 2)` gating (both
`workflow_dispatch`/`schedule`-only on push events). The product candidate is green at its own SHA.

## Release surface (unchanged)

- `git ls-remote --tags origin` → `refs/tags/v0.1.0` annotated `9541a9ff11c71f9bf24a10b314fb4ded43e1e8ac`, peeled `01487c2448ec778d6f7e5832beccf9f2fbb0f341`. No `v0.2.0` anywhere.
- `gh release list --repo totalwindupflightsystems/consensus` → one Release: `v0.1.0`, Latest, published 2026-12-01T20:10:52Z.

## Census `v0.1.0..1f47205b` (re-run, not carried)

`scripts/conventional-commit-census.py . v0.1.0 1f47205b…` → `non_merge_total=295`, buckets
`feat=3, fix=38, docs=50, chore=45, test=7, style=1, other_conventional=150, non_conventional=1`,
`sum_check=295 (must equal 295)` — reconciled, `breaking_subjects=0`, `breaking_footers=0`,
`bump_rule=minor`.

The `fix` bucket is 38 against 37 in the 08:55 census; the +1 is `70b99fde`
(`fix(board): restore releng rows lost during reconciliation`), whose diff is board paths only —
bookkeeping under a `fix:` subject, not shipped behaviour. Product paths are identical to the
08:55 candidate `d61fc237`, so the mechanical **minor → v0.2.0** proposal stands unchanged and no
new feature is in the range.

## Gates holding the cut

| Gate | State at `1f47205b` | Receipt |
|---|---|---|
| Version prep (VERSION / CHANGELOG / notes draft) | PASS (carried, product-identical) | `VERSION` 0.2.0, `CHANGELOG` `## [0.2.0] — 2026-12-08`, `docs/release/v0.2.0-notes.md` present; driver dry run 5/5 at `d61fc237` |
| Exact-SHA hosted CI | PASS — 11 success / 2 skipped / 0 failed | run 48791569981 |
| Hosted tier-2 grading at the candidate | **ABSENT** (job skipped on push) | `ci.yml` `if:` line 245; `RELEASE-CONSENSUS-012` blocked, deferred 2026-12-21 |
| Candidate-bound live battery | **RED 9/11** at `d61fc237`; s10 root-caused to product, s9 flaky 1P/1F | 08:55 battery logs; 13:07 solo s10 log; `RELEASE-CONSENSUS-016` pending |
| Owner authorization naming v0.2.0 + baseline | **ABSENT** | `RELEASE-CONSENSUS-014` (blocked); the only owner-class event on the board is 1311, scoped to the v0.1.0 cut |
| Curated notes consumed by the publish path | **IMPLEMENTED, NOT LANDED** | branch `releng-015-recovery` @ `9160cc60359115e787f2d565f85faf98b171707a`, PR #2 open, `scripts/release.sh` at `origin/main` still has 5 preflight gates, not 6 |

## New measurement — the hosted tier-2 job cannot start on a pull_request, and PR #2 is red because of it

PR #2 (`fix(release): gate the cut on the curated release-notes draft`) reads state **OPEN**,
`mergeable=MERGEABLE`, `mergedAt=null`. Its check rollup is **11 success, 1 skipped, 1 failure**, and
the failure is `GitReins Evaluator (Tier 2)` — run **48790854340**, job **150003222234**, started
13:19:22Z, concluded **failure at 13:19:31Z (9s)**. Step census:

```
Set up job → success;  actions/checkout@v4 → success;  actions/setup-go@v5 → success;
Install GitReins → success;  Run evaluator (all tasks) → FAILURE
```

The failing step's log is a preflight traceback, not an evaluation:

```
File "/home/runner/work/consensus/consensus/.gitreins/eval-runner.py", line 32, in load_tasks
    with open(TASKS_FILE) as f:
FileNotFoundError: [Errno 2] No such file or directory: '/home/runner/consensus/.gitreins/tasks.yaml'
```

Cause, read from the tracked script at `origin/main`:

- `.gitreins/eval-runner.py:26` → `TASKS_FILE = os.path.expanduser("~/consensus/.gitreins/tasks.yaml")`
- `.gitreins/eval-runner.py:27` → `WORKDIR = os.path.expanduser("~/consensus")`

On a GitHub runner `$HOME=/home/runner` while the checkout is
`/home/runner/work/consensus/consensus`, so the hardcoded home path never resolves. The script was
written for a workstation (`~/consensus`) and cannot run in CI at all.

Second leg, from the same job's `env` block: `GITREINS_LLM_API_KEY:` is **empty** (the workflow maps
`secrets.DEEPSEEK_API_KEY`, which is unset for this repository). So even with the path repaired the
job would stop on an unauthenticated provider — the same unfunded-judge condition recorded by
`OPS-CONSENSUS-001` (fleet-wide).

Why earlier passes never saw this: the job's `if:` only admits `workflow_dispatch`, `schedule`, and
non-closed `pull_request` events, so on every push to `main` it reads **skipped** — green-looking by
absence. The first PR this repo has opened since that job existed is #2, and it is red for a reason
that has nothing to do with its diff.

Consequences for the cut:

1. **No pull_request to this repository can ever be fully green** while the job stays in that
   condition. That is a standing gate defect, not a per-PR one.
2. It blocks the landing path of `RELEASE-CONSENSUS-015` — the notes-consumption gate the cut needs —
   because a maintainer merging PR #2 has to override a red required-or-not check.
3. It does **not** make the product candidate red: the push-event run at the candidate SHA is green
   with that job skipped, and nothing here is evidence about product code.

Filed as `RELEASE-CONSENSUS-017` (P2, bug) with the fix direction stated in words, not as a command.

## Writes this pass

- This artifact (evidence carrier, below).
- `RELEASE-CONSENSUS-017` — the hosted tier-2 preflight defect above, with the two receipts.
- `RELEASE-CONSENSUS-014` — one short append-only note rebinding the candidate to `1f47205b` and
  carrying the new tier-2 finding; status stays `blocked`, no gate is lifted.
- No tag, no Release, no build, no notes edit, no worker.

## Unverified / carried

- Hosted tier-2 **product grading** at the candidate: still ABSENT. The failure measured here is a
  CI-harness preflight failure before any grading; it neither proves nor disproves criteria coverage.
  `RELEASE-CONSENSUS-012` keeps that debt.
- Candidate-bound live battery: carried RED (9/11) from the 08:55 run at `d61fc237`, product-identical
  to this tip. Not re-run: the battery is the expensive gate and zero product paths moved.
- Repository release-driver dry run: carried 5/5 at `d61fc237`. Not re-run for the same reason; the
  driver and its inputs are byte-identical in the candidate tree.
- Compatibility/API review and dependency-advisory audit: carried from `RELEASE-CONSENSUS-006`; `go.mod`
  not re-audited.

## Pass discipline disclosures

- **Cheap-idle.** The digest was **not** identical: the tip advanced `b075687f → 1f47205b` by this
  lane's own four carriers and `RELEASE-CONSENSUS-015` dropped its claim. Because every axis that
  moved is bookkeeping, the pass ran as a **bounded carry** — it did not re-run the battery, the
  driver probe, or the tier-2 search, and it minted one artifact only because it carries a new
  measurement. If the next fire sees the same tip after only these carriers, the mandated first-turn
  exit applies and nothing should be minted.
- **Shared checkout not fast-forwarded.** The controller checkout sits at `aae6efd6` (0 ahead / 7
  behind `origin/main`); verify-only passes do not advance it. All reads and writes ran in the
  isolated worktree `/home/kara/consensus-wt-releng-1330` detached at the candidate.
- **Orphan dirty tree still present, and still owned by nobody here.** The shared checkout carries
  `docs/release.md`, `scripts/release.sh`, `scripts/test-release-tag-collision.sh` modified plus
  `scripts/test-release-notes-gate.sh` untracked. Measured this pass: `git diff --stat
  origin/releng-015-recovery -- <those three paths>` returns **no output**, i.e. the working copy is
  byte-identical to the preserved branch. It is not committed or pushed by this lane; landing it is
  the foreman lane's step through PR #2.
- **Container surface.** `ci.yml` pushes `ghcr.io` images with `latest` enabled **only** on push to
  `main` (docker step `if:` requires `github.event_name == 'push' && github.ref == 'refs/heads/main'`).
  So a `latest` image tracks `main` while the release of record is still `v0.1.0`; the deployed
  sidecar's lag is owned by `OPS-CONSENSUS-002`. Recorded as an observation, not filed again.
