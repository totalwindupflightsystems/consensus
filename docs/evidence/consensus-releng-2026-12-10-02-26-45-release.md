# consensus v0.2.0 release readiness — NO CUT

- Tick: `consensus-releng-2026-12-10-02-26-45`
- Measured at: 2026-12-10T02:26Z (UTC)
- Repo: `totalwindupflightsystems/consensus` (`git remote -v` origin = https://github.com/totalwindupflightsystems/consensus.git)
- Candidate: `103a2d4f58c93cb7b74f2353d2ab80f5641a7471` (local HEAD == `origin/main`, clean tree)
- Prior published digest: `97a8899b351dcc8d98751370e15efdc9045e9259` (tick `consensus-releng-2026-12-10-01-44-05`)

## Decision

**NO CUT.** No tag created or moved, no GitHub Release object created or edited, no artifact
built, no release-notes file edited, no worker dispatched (WAVE_BUDGET 2 unused — every
remaining blocking gate is owner-, dogfood- or QA-lane-owned).

The interval since the prior digest is **carrier-only**: 2 commits (`c54fc22c` evidence
carrier, `103a2d4f` board refresh), product-path delta 0 paths after excluding
`.coding-hermes/` and `docs/evidence/`. Row set identical at the new tip.

## Digest (for the next tick's cheap-idle comparison)

| Field | Value |
|---|---|
| tip | `103a2d4f58c93cb7b74f2353d2ab80f5641a7471` |
| rows | 610 (581 complete / 24 pending / 2 blocked / 1 in_progress / 2 closed) |
| pending | 24 (unchanged set; includes `RELEASE-CONSENSUS-015`) |
| blocked | `RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014` |
| in_progress claim | `README-16` (worker_status pending) |
| newest defer_review_by | 2026-12-21 (not passed) |
| events | 1537 lines, newest numeric event 1527 |

## Semver census

Bundled strict parser `conventional-commit-census.py` over `v0.1.0..103a2d4f`:

```
non_merge_total=239
  chore=41  docs=39  feat=3  fix=33  style=1  test=7
  other_conventional=114  non_conventional=1
  recognized_conventional=124  sum_check=239 (== 239)
breaking_subjects=0  breaking_footers=0
bump_rule=minor
```

Proposed version unchanged at **v0.2.0** (minor). The +2 non-merge commits against the
predecessor's 237 are the predecessor's own two carriers.

## Mechanical preflight (repository's own driver, read-only)

`bash scripts/release.sh --dry-run` from an isolated detached worktree at the exact tip:

```
OK  [1/5] clean tree
OK  [2/5] remote parity 0/0 (HEAD == origin/main at 103a2d4f58c9)
OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])
OK  [4/5] CI green on HEAD (run 48452008965 succeeded for 103a2d4f58c9)
OK  [5/5] tag v0.2.0 is free (no local or origin tag)
exit 0 — no tag created, nothing pushed
```

## Gate table

| Gate | Status | Evidence | Owner |
|---|---|---|---|
| Version prep | PASS | VERSION 0.2.0 == CHANGELOG `[0.2.0]`; prep row `RELEASE-CONSENSUS-013` complete | — |
| Mechanical 5-gate dry run | PASS | 5/5, exit 0 at `103a2d4f` | — |
| Exact-SHA CI | PASS | ci.yml run `48452008965` success on `103a2d4f`; check-run census 13 = 11 success / 2 skipped / 0 failed | — |
| Tag surface free | PASS | remote tags `v0.1.0` only (annotated `9541a9ff` peeling `01487c24`); no local `v0.2.0`; forge holds exactly one Release (v0.1.0, non-draft, non-prerelease, 2026-12-01T20:10:52Z) | — |
| Owner authorization for THIS cut | BLOCKED | whole-file actor census over 1537 event lines returns exactly one owner-class event: 1311 (2026-11-29T23:25:46Z, `owner-rulings-apply`, scoped to `RELEASE-CONSENSUS-3` = the v0.1.0 cut). No v0.2.0 word. | Bane |
| Passing candidate-bound battery | BLOCKED | `SCN-CONSENSUS-037..040` pending, `updated_at` 2026-12-09T03:43Z unchanged; their resolution worktrees at `103a2d4f` are clean (0 dirty files) so no resolution is in flight. Newest candidate-adjacent live battery remains 7 pass / 4 fail at `b47b7d71`, which is an ancestor of the candidate with a 3-path product delta. | QA / dogfood lane |
| Tier-2 verdict, exact-candidate | PARTIAL (ancestor-bound) | verdict `3232417f` reads `passed=true`, `pass_class=judged`, `tier2_skipped=false` at graded commit `8ef869c1`; product delta `8ef869c1..103a2d4f` = 3 paths (`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`) → bound-via-ancestor, not exact-candidate. No `refs/gitreins` ref exists in this clone; the verdict was read from on-disk `.gitreins/history/2026-12-08/3232417f/verdict.json`. | `RELEASE-CONSENSUS-012` (blocked) |
| Curated notes consumed by publish path | BLOCKED | zero hits for the versioned notes artifact across `.goreleaser.yaml`, `.github/workflows/release.yml`, `scripts/release.sh` and `docs/release.md`; GoReleaser generates the body from the commit log (excluding docs/chore/test prefixes), so a cut today would drop `docs/release/v0.2.0-notes.md` and its Known issues section. | `RELEASE-CONSENSUS-015` (pending) |
| Dogfood / deployment freshness | UNVERIFIED | no new battery since 2026-12-09T03:43Z harvest | dogfood lane |

## Not filed on this board: lane admission cadence

Re-measured this pass (carried from the predecessor, still live): the `consensus-releng`
scheduler row carries `cooldown_s=86400` / `admission_mode=cooldown`, yet `ticks` shows
**61 admissions in the trailing 24h** (33 `dry_run`, 23 `committed`, 4 `failed`, 1 running)
against peer lanes on identical cooldown: `consensus-ops` 14, `consensus-pm` 4,
`consensus-foreman` 8. Two self-feeding paths explain it: each fire appends an audit event
on `RELEASE-CONSENSUS-014` (a board wake), and the board never drops below 24 pending rows
(the early path stays eligible). The defect lives in the scheduler admission path —
Bane-owned surface — and a consensus board row would dispatch a worker at code this
repository does not contain. Reported here and in delivery instead of filed.

## Streak

This line has carried NO CUT on every pass since the v0.1.0 cut (2026-12-01). The
`/releases/consensus/` ledger family holds 26 pass records (2026-12-08 onward) and none
authorized a cut. A cut is a tag push on the owner word plus a green five-gate dry run at
the exact tip — never a re-cut of an existing tag.
