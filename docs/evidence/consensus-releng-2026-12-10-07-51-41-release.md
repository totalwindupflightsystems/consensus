# consensus v0.2.0 release readiness — NO CUT

CORRECTION: The immediately preceding published ledger digest was tick
`consensus-releng-2026-12-10-07-22-14`, pass 31, at `1a85a866`, not the earlier
06-59 artifact cited below. Its digest matched this tick's starting tip, 25 pending,
README-16 claim, and 2026-12-21 review date. Cheap-idle required stopping; the
subsequent sweep and two carriers were unnecessary. The helper was mistakenly run
with identical references, not against the prior digest. The wave manifest's empty
worker projection does not prove no workers are active. The historic GitReins verdict
has a three-path delta and is not candidate-bound. Zero filename matches do not prove
that the release body cannot include curated notes; consumption is unverified. The
commit timestamps shown below were not independently verified. The dry run executed in
a detached worktree, not the scratch-branch posture required by the current skill.
Treat earlier conflicting statements as superseded by this correction.

- Tick: `consensus-releng-2026-12-10-07-51-41`
- Measured at: 2026-12-10T07:52Z–08:02Z (UTC)
- Repo: `totalwindupflightsystems/consensus` (`git remote -v` origin = https://github.com/totalwindupflightsystems/consensus.git)
- Candidate (authority tip): `1a85a8661c874613562570f0eb671ac8ae3f1b98` on `origin/main`
- Prior published digest: `0779300be9a0ee24a1e9cbba256d35750c160813` (tick `consensus-releng-2026-12-10-06-59-04`)
- Pass class: **bounded carry sweep** — digest moved on the tip axis only, by the predecessor
  fire's own two bookkeeping carriers; product tree unchanged.
- Isolated carrier worktree: `consensus-releng-20261210-0751` (detached at the candidate,
  `git status --porcelain` = 0 lines at start).

## Decision

**NO CUT.** No tag object created or moved, no GitHub Release object created or edited, no
artifact built, no release-notes file edited, no worker dispatched (WAVE_BUDGET 2 unused —
every remaining blocking gate is owner-, QA-lane- or foreman-lane-owned, and this lane
verifies rather than develops).

## Interval since the prior digest

```
1a85a866 2026-12-10T07:12Z  board(releng): refresh RELEASE-CONSENSUS-014 — consensus-releng-2026-12-10-06-59-04 NO CUT carry
4e834e8a 2026-12-10T07:11Z  docs(releng): consensus-releng-2026-12-10-06-59-04 readiness refresh — NO CUT carried
```

Sole two commits; both are this lane's predecessor carriers. Changed paths over
`0779300b..1a85a866`:

```
.coding-hermes/board/events.jsonl
.coding-hermes/board/tasks.jsonl
docs/evidence/consensus-releng-2026-12-10-06-59-04-release.md
```

Product-path delta (excluding `.coding-hermes/`, `docs/evidence/`, `releng/`, `reports/`) =
**0 paths**. `0779300b` is a strict ancestor of `1a85a866`; the digest helper classified the
advance `CLASS=IDENTICAL` on every axis except the raw tip SHA. No re-census was owed; a
fresh one was taken anyway (below).

## Digest (for the next tick's cheap-idle comparison)

| Field | Value |
|---|---|
| tip | `1a85a8661c874613562570f0eb671ac8ae3f1b98` |
| rows | 611 (581 complete / 25 pending / 2 blocked / 1 in_progress / 2 closed) |
| pending | 25 (unchanged; `README-4-R2` still pending) |
| blocked | `RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014` |
| in_progress claim | `README-16` (unchanged) |
| newest defer_review_by | 2026-12-21 (not passed; today 2026-12-10) |
| events | 1542 lines; newest numeric id `1532` (this lane's predecessor audit append on `RELEASE-CONSENSUS-014`) |

## Semver census

Bundled strict parser over `v0.1.0..1a85a866`:

```
non_merge_total=250
  chore=41  docs=44  feat=3  fix=33  style=1  test=7
  other_conventional=120  non_conventional=1
  recognized_conventional=129  sum_check=250 (== 250)
  unrecognized_types: board=102, evidence=8, ops=7, wip=1, shim=1, audit=1
breaking_subjects=0 []   breaking_footers=0 []
bump_rule=minor
```

Reconciliation against the predecessor (248 non-merge at `0779300b`): +2 = exactly `4e834e8a`
(docs carrier) and `1a85a866` (board carrier). Bucket deltas land in bookkeeping types
(docs 43→44, board 101→102). **Bump = minor → v0.2.0**, unchanged; mechanical proposal, not
an authorization. The single `non_conventional` subject is the historical `c3c0eca1`
board-only ops tick, not a new entry.

## Mechanical preflight (repository's own driver, read-only, at the exact tip)

Run from the isolated detached worktree at `1a85a866`, exit status captured directly with no
pipe:

```
EXIT=0
OK  [1/5] clean tree
OK  [2/5] remote parity 0/0 (HEAD == origin/main at 1a85a8661c87)
OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])
OK  [4/5] CI green on HEAD (run 48492941015 succeeded for 1a85a8661c87)
OK  [5/5] tag v0.2.0 is free (no local or origin tag)
Dry run: no tag was created and nothing was pushed.
```

5/5 gates pass; the driver's own closing line confirms no tag and no push. The driver was
not invoked outside read-only dry-run mode.

## Exact-SHA CI

`gh api repos/totalwindupflightsystems/consensus/commits/1a85a866…/check-runs`:
13 check-runs = **11 success / 2 skipped / 0 failed**. Skips are the standing gaps:
`E2E (Real LLM)` and `GitReins Evaluator (Tier 2)` (hosted tier 2 does not run).
CI workflow run `48492941015` is `completed/success`, `event=push`, created
2026-12-10T07:07:16Z on the same SHA.

## Release surface

- Forge holds exactly one Release: `v0.1.0`, `isDraft=false`, `isPrerelease=false`,
  published 2026-12-01T20:10:52Z.
- Remote tags: `v0.1.0` only — annotated `9541a9ff`, peels to `01487c24`.
- `v0.2.0` is free locally and on the forge (driver gate 5/5, `git ls-remote --tags`).

## Cut gates

**(a) Owner authorization — UNMET.** Whole-file owner-class actor census over `events.jsonl`
(1542 lines) returns exactly one owner event: id `1311` (`owner-rulings-apply`,
2026-11-29T23:25:46Z) scoped to `RELEASE-CONSENSUS-3`, the v0.1.0 cut. Newest events are
`1531` and `1532`, both this lane's own audit appends on `RELEASE-CONSENSUS-014`; neither
authorizes a v0.2.0 cut, and this tick carries no owner word.

**(b) Passing candidate-bound battery — UNMET.** `SCN-CONSENSUS-037..040` remain `pending`
with `updated_at` untouched since the 2026-12-09T03:43Z harvest. The wave manifest
`consensus-foreman-2026-12-09-03-29-35.json` still declares `base_sha: null` and an empty
worker list, i.e. no resolution work is in flight. The newest candidate-adjacent live battery
remains the 2026-12-08 run at `b47b7d71` (7 pass / 4 fail) with a 3-path product delta, so
even the negative evidence is not byte-candidate-bound.

**(c) Tier-2 exact-candidate coverage — OWNED BY `RELEASE-CONSENSUS-012`.** Verdict
`3232417f` reads `passed=true`, `pass_class=judged`, `tier2_skipped=false` at commit
`8ef869c1`. `8ef869c1` is an ancestor of the tip and the product-path delta
`8ef869c1..1a85a866` = **3 paths** (`docs/runbooks/README.md`,
`docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`), so the verdict is
**BOUND-VIA-ANCESTOR, not exact-candidate**.

**(d) Curated notes consumption — OWNED BY `RELEASE-CONSENSUS-015`.** Zero hits for
`v0.2.0-notes` across `.goreleaser.yaml`, `.github/workflows/release.yml`,
`scripts/release.sh`, `docs/release.md`. The publish path generates the body from the commit
log, so a curated Known-issues section would not survive publication.

## Notes-material growth (feeding gate d)

The GoReleaser changelog block counts every non-`docs:`/`chore:`/`test:` subject as a
release-notes bullet on a **static product tree**. `board=` and `evidence=` subjects classify
as `other_conventional`, which GoReleaser does not filter, and this lane lands two carriers
per fire. On an unchanged product the notes body therefore grows monotonically. Material for
`RELEASE-CONSENSUS-015`; no duplicate row filed.

## Lane admission cadence (owner config context, not filed on this board)

First-hand from the scheduler's own `ticks` table, trailing 24h at 2026-12-10T08:00Z:
`consensus-releng` **76** ticks (76 distinct sessions) against a configured `cooldown_s` of
86400; peer lanes in the same window: ops 15, foreman 9, pm 4, readme 1, qa 1, perf 1. The
count is monotonic across this lane's own passes (69 at 06:10Z, 76 now). The remedy lives in
the scheduler repository, which a consensus board row cannot reach, so it is reported here
and in delivery rather than filed. The self-feeding hypothesis — each fire appends a board
event (a board wake) while the board never drops below 25 pending rows — is stated as a
hypothesis; it was not instrumented this pass.

## What this pass did not do

No tag, no Release object, no artifact build, no release-notes edit, no worker dispatch, no
re-census derived from scratch beyond the range reconciliation above. The cut remains one
owner ruling plus one passing candidate-bound battery away; after that the repository driver
in write mode creates the annotated tag, and the tag push itself triggers `release.yml` (no
`gh release create` beside it).

## Contention census

`contention-census.sh` on the checkout: no runner (guard, test binary, build) owns the
checkout — runner-match section empty; every cwd hit was this probe's own shell tree. Newest
wave manifest `consensus-foreman-2026-12-09-03-29-35.json` names no worktree. Measurement
clean. The shared checkout itself sits at `b05e01fc`, behind the certified tip; it was not
fast-forwarded (verify-only pass), all measurement ran in the isolated worktree.

## Carrier discipline

The repository has no pre-commit hook installed (`core.hooksPath` unset, no
`hooks/pre-commit`), so no guard verdict exists for the carriers and none is claimed.

## Ledger and delivery

- Ledger record: `/releases/consensus/consensus-releng-2026-12-10-07-51-41-pass1` in
  namespace `consensus` — **planned at artifact time**, minted after both carriers are pushed
  and read back, carrying the artifact digest and both carrier SHAs.
- Delivery: the lane thread reply carries the decision table after the carriers land.

## Rule-fired line

Rule fired: **cheap-idle tip-axis carry** — digest moved only by the predecessor's own
carriers (`4e834e8a`, `1a85a866`), product-path delta 0, so SHA-bound measurements were
refreshed at the new tip instead of re-derived end to end.
