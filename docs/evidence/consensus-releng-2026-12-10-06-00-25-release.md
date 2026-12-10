# consensus v0.2.0 release readiness — NO CUT

- Tick: `consensus-releng-2026-12-10-06-00-25`
- Measured at: 2026-12-10T06:00Z–06:05Z (UTC)
- Repo: `totalwindupflightsystems/consensus` (`git remote -v` origin = https://github.com/totalwindupflightsystems/consensus.git)
- Candidate: `7fcd92386b5a9abeeaa9295bee49831a932b4ad3` (detached worktree `wt-consensus-releng-0600` at `origin/main`; `git status --porcelain` empty)
- Prior published digest: `3f01a281` (tick `consensus-releng-2026-12-10-02-41-53`, board carrier)
- Pass class: **bounded carry sweep** — the digest moved on the tip axis only, by another lane's bookkeeping commit; product tree unchanged.

## Decision

**NO CUT.** No tag object created or moved, no GitHub Release object created or edited, no
artifact built, no release-notes file edited, no worker dispatched (WAVE_BUDGET 2 unused —
every remaining blocking gate is owner-, QA-lane- or foreman-lane-owned, and this lane
verifies rather than develops).

## Interval since the prior digest

```
7fcd9238 2026-12-09 23:22:45 -0500  docs(audit): file README version drift recurrence
```

Sole commit; another lane's (consensus-readme) bookkeeping. Changed paths:

```
.coding-hermes/board/events.jsonl
.coding-hermes/board/tasks.jsonl
.coding-hermes/evidence/readme-20261210/version-probe.txt
```

Product-path delta `3f01a281..7fcd9238` and `9747d9df..7fcd9238` (excluding
`.coding-hermes/`, `.gitreins/`, `docs/evidence/`, `releng/`, `reports/`) = **0 paths**.
No re-census was owed; a fresh census was taken anyway (below). The carried
SHA-bound measurements therefore stand at the new tip.

## Digest (for the next tick's cheap-idle comparison)

| Field | Value |
|---|---|
| tip | `7fcd92386b5a9abeeaa9295bee49831a932b4ad3` |
| rows | 611 (581 complete / 25 pending / 2 blocked / 1 in_progress / 2 closed) |
| pending | 25 (predecessor 24; +`README-4-R2`) |
| blocked | `RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014` |
| in_progress claim | `README-16` (unchanged, `updated_at` 2026-12-06T14:42Z) |
| newest defer_review_by | 2026-12-21 (not passed; today 2026-12-10) |
| events | newest numeric event `1530` (`foreman`, `README-4-R2`) |

## Semver census

Bundled strict parser over `v0.1.0..7fcd9238`:

```
non_merge_total=246
  chore=41  docs=42  feat=3  fix=33  style=1  test=7
  other_conventional=118  non_conventional=1
  recognized_conventional=127  sum_check=246 (== 246)
  unrecognized_types: board=100, evidence=8, ops=7, audit=1, shim=1, wip=1
breaking_subjects=0 []   breaking_footers=0 []
bump_rule=minor
```

Reconciliation against the predecessor (243 non-merge at `9747d9df`): +3 = exactly the
commits since — `cea24478` (docs carrier), `3f01a281` (board carrier), `7fcd9238` (readme
audit). Bucket deltas land in bookkeeping types (docs 40→42, other_conventional 117→118).
**Bump = minor → v0.2.0**, unchanged; this is a mechanical proposal, not an authorization.

## Mechanical preflight (repository's own driver, read-only)

`bash scripts/release.sh --dry-run` from the isolated worktree at the exact tip,
exit status captured before any pipe:

```
EXIT=0
OK  [1/5] clean tree
OK  [2/5] remote parity 0/0 (HEAD == origin/main at 7fcd92386b5a)
OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])
OK  [4/5] CI green on HEAD (run 48471537827 succeeded for 7fcd92386b5a)
OK  [5/5] tag v0.2.0 is free (no local or origin tag)
Dry run: no tag was created and nothing was pushed.
```

5/5 gates pass. The driver's own closing line confirms no tag was created and nothing left
the box.

## Exact-SHA CI

`gh api repos/totalwindupflightsystems/consensus/commits/7fcd9238.../check-runs`:
13 check-runs = **11 success / 2 skipped / 0 failed**. Skips are the standing gaps:
`E2E (Real LLM)` and `GitReins Evaluator (Tier 2)` (hosted tier 2 does not run).
Workflow run `48471537827` (CI) `completed/success` on the same SHA.

## Release surface

- Forge holds exactly one Release: `v0.1.0`, `draft=false`, `prerelease=false`,
  published 2026-12-01T20:10:52Z.
- Remote tags: `v0.1.0` only — annotated `9541a9ff`, peels to `01487c24`.
- `v0.2.0` is free locally and on the forge (dry-run gate 5/5).

## Cut gates

**(a) Owner authorization — UNMET.** Whole-file owner-class actor census over
`events.jsonl` (1539 lines) returns exactly one owner event: id `1311`
(`owner-rulings-apply`, 2026-11-29T23:25:46Z) scoped to `RELEASE-CONSENSUS-3`, the v0.1.0
cut. Newest events are `1529` (this lane, prior fire) and `1530` (`foreman`,
`README-4-R2`); neither authorizes a v0.2.0 cut, and this tick carries no owner word.

**(b) Passing candidate-bound battery — UNMET.** `SCN-CONSENSUS-037..040` remain
`pending` with `updated_at` untouched since the 2026-12-09T03:43Z harvest. The newest
candidate-adjacent live battery remains the 2026-12-08 run at `b47b7d71` (7 pass / 4 fail,
3-path product delta). New measurement this pass: the four resolution worktrees
(`consensus-SCN-CONSENSUS-037..040`) now sit at mainline `103a2d4f` (an ancestor of
`origin/main`), clean, with **zero commits of their own** (62 commits ahead of the wave
base `1fede6b0`, all mainline history) — still no resolution work in flight.

**(c) Tier-2 exact-candidate coverage — OWNED BY `RELEASE-CONSENSUS-012`.** On-disk verdict
`3232417f` reads `passed=true`, `pass_class=judged`, `tier2_skipped=false` at commit
`8ef869c1`. Product-path delta `8ef869c1..7fcd9238` = 3 paths (`docs/runbooks/README.md`,
`docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`), so the verdict is
**BOUND-VIA-ANCESTOR, not exact-candidate**.

**(d) Curated notes consumption — OWNED BY `RELEASE-CONSENSUS-015`.** Zero hits for
`v0.2.0-notes` across `.goreleaser.yaml`, `.github/workflows/release.yml`,
`scripts/release.sh`, `docs/release.md`. The publish path generates the body from the commit
log, so the curated Known-issues section would not survive publication.

## Fresh material for the notes draft's Known-issues section

`README-4-R2` (pending, filed this interval by the readme lane) is real and independently
re-verified here: `README.md:158` states "This README describes `0.1.0`, as recorded in
`VERSION`" while `VERSION` = `0.2.0` and `bin/consensus --version` reports
`consensus version 0.2.0`. The drift lands on the release surface (a published README that
contradicts the version it ships). No duplicate row filed from this lane — `README-4-R2`
owns it.

## Contention census

`contention-census.sh` on the checkout: no runner (guard, test binary, build) owns the
checkout; every cwd hit was this probe's own shell tree. Newest wave manifest
`consensus-foreman-2026-12-09-03-29-35.json` names no worktree. Measurement clean.

## Lane admission cadence (owner config context, not filed on this board)

Read-only from the scheduler's own `ticks` table, trailing 24h:

- `consensus-releng`: 69 ticks, $1.60.
- Other consensus lanes: ops 15, foreman 9 ($90.80), pm 4, readme/qa/perf 1 each.
- The whole **`*-releng` lane family** ran 758 ticks across 18 lanes, $110.58 — 42
  ticks/lane/day against a configured `cooldown_s` of 86400.

So this is a family-wide scheduler admission pattern, not a consensus-releng quirk. The
remedy lives in the scheduler repository, which a consensus board row cannot reach, so it
is reported in delivery and here rather than filed.

## What this pass did not do

No tag, no Release object, no artifact build, no release-notes edit, no worker dispatch.
The cut is one owner ruling plus one passing candidate-bound battery away; then the
repository driver in non-dry mode creates the annotated tag, and the tag push itself
triggers `release.yml` (no `gh release create` beside it).

## Carrier discipline

The repository has no pre-commit hook installed (`core.hooksPath` unset, no `hooks/pre-commit`
in the worktree git dir), so no guard verdict exists for the carrier and none is claimed.
