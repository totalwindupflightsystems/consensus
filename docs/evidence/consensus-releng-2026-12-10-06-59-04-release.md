# consensus v0.2.0 release readiness — NO CUT

- Tick: `consensus-releng-2026-12-10-06-59-04`
- Measured at: 2026-12-10T07:00Z–07:10Z (UTC)
- Repo: `totalwindupflightsystems/consensus` (`git remote -v` origin = https://github.com/totalwindupflightsystems/consensus.git)
- Candidate: `0779300be9a0ee24a1e9cbba256d35750c160813` (authority tip on `origin/main`; isolated carrier worktree `consensus-releng-20261210-0659` on scratch branch `releng-carrier-2026-12-10-0659`, `git status --porcelain` empty at start)
- Prior published digest: `7fcd9238` (tick `consensus-releng-2026-12-10-06-00-25`, board carrier `0779300b`, artifact `5527a40d`)
- Pass class: **bounded carry sweep** — digest moved on the tip axis only, by the predecessor fire's own two bookkeeping carriers; product tree unchanged.

## Decision

**NO CUT.** No tag object created or moved, no GitHub Release object created or edited, no
artifact built, no release-notes file edited, no worker dispatched (WAVE_BUDGET 2 unused —
every remaining blocking gate is owner-, QA-lane- or foreman-lane-owned, and this lane
verifies rather than develops).

## Interval since the prior digest

```
0779300b 2026-12-10T06:04:33Z  board(releng): refresh RELEASE-CONSENSUS-014 — consensus-releng-2026-12-10-06-00-25 NO CUT carry
5527a40d 2026-12-10T06:03:36Z  docs(releng): consensus-releng-2026-12-10-06-00-25 readiness refresh — NO CUT carried
```

Sole two commits, both this lane's predecessor carriers. Changed paths over
`7fcd9238..0779300b`:

```
.coding-hermes/board/events.jsonl
.coding-hermes/board/tasks.jsonl
docs/evidence/consensus-releng-2026-12-10-06-00-25-release.md
```

Product-path delta (excluding `.coding-hermes/`, `.gitreins/`, `docs/evidence/`, `releng/`,
`reports/`) = **0 paths**. `7fcd9238` is a strict ancestor of `0779300b`. No re-census was
owed; a fresh one was taken anyway (below).

## Digest (for the next tick's cheap-idle comparison)

| Field | Value |
|---|---|
| tip | `0779300be9a0ee24a1e9cbba256d35750c160813` |
| rows | 611 (581 complete / 25 pending / 2 blocked / 1 in_progress / 2 closed) |
| pending | 25 (unchanged; `README-4-R2` still pending, `updated_at` 2026-12-10T04:21Z) |
| blocked | `RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014` |
| in_progress claim | `README-16` (unchanged, `updated_at` 2026-12-06T14:42Z) |
| newest defer_review_by | 2026-12-21 (not passed; today 2026-12-10) |
| events | 1541 lines; newest numeric id `1531` (`consensus-releng`, `RELEASE-CONSENSUS-014`) |

## Semver census

Bundled strict parser over `v0.1.0..0779300b`:

```
non_merge_total=248
  chore=41  docs=43  feat=3  fix=33  style=1  test=7
  other_conventional=119  non_conventional=1
  recognized_conventional=128  sum_check=248 (== 248)
  unrecognized_types: board=101, evidence=8, ops=7, wip=1, shim=1, audit=1
breaking_subjects=0 []   breaking_footers=0 []
bump_rule=minor
```

Reconciliation against the predecessor (246 non-merge at `7fcd9238`): +2 = exactly
`5527a40d` (docs carrier) and `0779300b` (board carrier). Bucket deltas land in bookkeeping
types (docs 42→43, board 100→101). **Bump = minor → v0.2.0**, unchanged; mechanical
proposal, not an authorization. The single `non_conventional` subject is the historical
`c3c0eca1` board-only ops tick, not a new entry.

## Mechanical preflight (repository's own driver, read-only, at the exact tip)

`bash scripts/release.sh --dry-run` from the isolated detached worktree
`wt-consensus-releng-0600` at `0779300b`, exit status captured directly (no pipe):

```
EXIT=0
OK  [1/5] clean tree
OK  [2/5] remote parity 0/0 (HEAD == origin/main at 0779300be9a0)
OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])
OK  [4/5] CI green on HEAD (run 48484456902 succeeded for 0779300be9a0)
OK  [5/5] tag v0.2.0 is free (no local or origin tag)
Dry run: no tag was created and nothing was pushed.
```

5/5 gates pass; the driver's own closing line confirms no tag and no push. The driver was
not invoked in non-dry mode.

## Exact-SHA CI

`gh api repos/totalwindupflightsystems/consensus/commits/0779300b.../check-runs`:
13 check-runs = **11 success / 2 skipped / 0 failed**. Skips are the standing gaps:
`E2E (Real LLM)` and `GitReins Evaluator (Tier 2)` (hosted tier 2 does not run).
CI workflow run `48484456902` `completed/success` at 2026-12-10T06:04:51Z on the same SHA.

## Release surface

- Forge holds exactly one Release: `v0.1.0`, `isDraft=false`, `isPrerelease=false`,
  published 2026-12-01T20:10:52Z.
- Remote tags: `v0.1.0` only — annotated `9541a9ff`, peels to `01487c24`.
- `v0.2.0` is free locally and on the forge (driver gate 5/5, `git ls-remote --tags`).

## Cut gates

**(a) Owner authorization — UNMET.** Whole-file owner-class actor census over
`events.jsonl` (1541 lines) returns exactly one owner event: id `1311`
(`owner-rulings-apply`, 2026-11-29T23:25:46Z) scoped to `RELEASE-CONSENSUS-3`, the v0.1.0
cut. Newest events are `1530` (`foreman`, `README-4-R2`) and `1531` (this lane's
predecessor); neither authorizes a v0.2.0 cut, and this tick carries no owner word.

**(b) Passing candidate-bound battery — UNMET.** `SCN-CONSENSUS-037..040` remain `pending`
with `updated_at` untouched since the 2026-12-09T03:43Z harvest. Re-measured this pass:
the four resolution worktrees (`/home/kara/worktrees/consensus-SCN-CONSENSUS-037..040`)
all sit at `103a2d4f` (an ancestor of `origin/main`), clean, with **0 commits of their own**
(`git rev-list --count origin/main..HEAD` = 0 for each) — still no resolution work in
flight. The newest candidate-adjacent live battery remains the 2026-12-08 run at
`b47b7d71` (7 pass / 4 fail) with a 3-path product delta, so even the negative evidence is
not byte-candidate-bound.

**(c) Tier-2 exact-candidate coverage — OWNED BY `RELEASE-CONSENSUS-012`.** On-disk verdict
`.gitreins/history/2026-12-08/3232417f/verdict.json` reads `passed=true`,
`pass_class=judged`, `tier2_skipped=false` at commit `8ef869c1`. `8ef869c1` is an ancestor
of the tip and the product-path delta `8ef869c1..0779300b` = 3 paths
(`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`,
`scripts/check-sidecar-liveness.sh`), so the verdict is **BOUND-VIA-ANCESTOR, not
exact-candidate**.

**(d) Curated notes consumption — OWNED BY `RELEASE-CONSENSUS-015`.** Zero hits for
`v0.2.0-notes` across `.goreleaser.yaml`, `.github/workflows/release.yml`,
`scripts/release.sh`, `docs/release.md` (grep exit 1). The publish path generates the body
from the commit log, so a curated Known-issues section would not survive publication.

## Notes-material growth (feeding gate d)

The GoReleaser changelog block counts every non-`docs:`/`chore:`/`test:` subject as a
release-notes bullet on a **static product tree**. This lane alone landed 42 carrier
commits in the trailing 24h, and the repository took 61 commits in that window
(`board=` and `evidence=` subjects are classified `other_conventional`, which GoReleaser
does not filter). On an unchanged product the notes body therefore grows monotonically.
Material for `RELEASE-CONSENSUS-015`; no duplicate row filed.

## Lane admission cadence (owner config context, not filed on this board)

First-hand from git over `origin/main` in the trailing 24h (basis: committer epoch ≥
`now−86400`, measured 2026-12-10T07:05Z): 61 commits total, of which 42 name this lane and
span 19 distinct `consensus-releng` tick ids; other lanes in the same window: ops 15,
readme 1, pm 2, qa 1, review 2. The lane's configured `cooldown_s` is 86400, so admission
runs far above its configured cadence. The predecessor's scheduler-table read (69 ticks /
$1.60 in 24h, and 758 ticks across the 18-lane `*-releng` family) agrees on the shape: this
is a family-wide scheduler admission pattern, not a consensus-releng quirk. The remedy
lives in the scheduler repository, which a consensus board row cannot reach, so it is
reported here and in delivery rather than filed. A plausible self-feeding loop — each fire
appends a board event (a board wake) while the board never drops below 25 pending rows —
is stated as a hypothesis; it was not instrumented this pass.

## What this pass did not do

No tag, no Release object, no artifact build, no release-notes edit, no worker dispatch,
no re-census derived from scratch beyond the range reconciliation above. The cut remains
one owner ruling plus one passing candidate-bound battery away; after that the repository
driver in non-dry mode creates the annotated tag, and the tag push itself triggers
`release.yml` (no `gh release create` beside it).

## Contention census

`contention-census.sh` on the checkout: no runner (guard, test binary, build) owns the
checkout — runner-match section empty; every cwd hit was this probe's own shell tree.
Newest wave manifest `consensus-foreman-2026-12-09-03-29-35.json` names no worktree.
Measurement clean.

## Carrier discipline

The repository has no pre-commit hook installed (`core.hooksPath` unset, no
`hooks/pre-commit`), so no guard verdict exists for the carriers and none is claimed.

## Ledger and delivery

- Ledger record: `/releases/consensus/consensus-releng-2026-12-10-06-59-04-pass1` in
  namespace `consensus` — **planned at artifact time**, minted after both carriers are
  pushed and read back, carrying the artifact digest and both carrier SHAs.
- Delivery: the lane thread reply carries the decision table after the carriers land.

## Rule-fired line

Rule fired: **cheap-idle tip-axis carry** — digest moved only by the predecessor's own
carriers (`5527a40d`, `0779300b`), product-path delta 0, so SHA-bound measurements were
refreshed at the new tip instead of re-derived end to end.
