# consensus v0.2.0 release readiness — NO CUT

- Tick: `consensus-releng-2026-12-10-02-41-53`
- Measured at: 2026-12-10T02:41Z–02:55Z (UTC)
- Repo: `totalwindupflightsystems/consensus` (`git remote -v` origin = https://github.com/totalwindupflightsystems/consensus.git)
- Candidate: `9747d9df6b9a1a42d17a4de49cb37d5bd8e7634f` (detached worktree at `origin/main`, `git status --porcelain` empty)
- Prior published digest: `b05e01fcebe05f4a4485b1d680884ca8d138d503` (tick `consensus-releng-2026-12-10-02-26-45`)
- Pass class: **bounded carry sweep** (digest tip axis moved by a SIBLING lane's bookkeeping commits; product tree unchanged)

## Decision

**NO CUT.** No tag object created or moved, no GitHub Release object created or edited, no
artifact built, no release-notes file edited, no worker dispatched (WAVE_BUDGET 2 unused —
every remaining blocking gate is owner-, QA-lane- or foreman-lane-owned).

The interval since the prior digest is **carrier-only and not this lane's**:

```
9747d9df 2026-12-09 21:40:45 -0500  board(ops): record consensus sidecar outage observation
aa3b423c 2026-12-09 21:34:38 -0500  board(ops): re-measure OPS-CONSENSUS-2 at 103a2d4f — RED held, 625 behind
```

Both are `consensus-ops` board bookkeeping (`.coding-hermes/board/tasks.jsonl` only; the
second also adds event 1528). Product-path delta `b05e01fc..9747d9df` after excluding
`.coding-hermes/` and `docs/evidence/` = **0 paths**. Row axis identical: 610 rows, no row
added or removed, no status change, no `defer_review_by` change. Event lines 1537 → 1538.

## Digest (for the next tick's cheap-idle comparison)

| Field | Value |
|---|---|
| tip | `9747d9df6b9a1a42d17a4de49cb37d5bd8e7634f` |
| rows | 610 (581 complete / 24 pending / 2 blocked / 1 in_progress / 2 closed) |
| pending | 24 (unchanged set; includes `RELEASE-CONSENSUS-015`) |
| blocked | `RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014` |
| in_progress claim | `README-16` (`worker_status` pending, `updated_at` 2026-12-06T14:42Z) |
| newest defer_review_by | 2026-12-21 (not passed; today 2026-12-10) |
| events | 1538 lines, newest numeric event 1528 (`consensus-ops` audit on `OPS-CONSENSUS-2`) |

## Semver census

Bundled strict parser over `v0.1.0..9747d9df`:

```
non_merge_total=243
  chore=41  docs=40  feat=3  fix=33  style=1  test=7
  other_conventional=117  non_conventional=1
  recognized_conventional=125  sum_check=243 (== 243)
breaking_subjects=0 []   breaking_footers=0 []
bump_rule=minor
```

Reconciliation against the predecessor (239 non-merge at `103a2d4f`): +4 = exactly the four
commits since — `6688c7dc` (docs carrier), `b05e01fc` (board carrier), `aa3b423c`, `9747d9df`
(ops board). Bucket deltas land in bookkeeping types (docs 39→40, other_conventional
114→117 = `board` subjects). No product path entered the range, so the mechanical
**minor → v0.2.0** proposal is unchanged; the census number is carried at the new tip, not
re-derived as a product claim.

## Mechanical preflight (repository's own driver, read-only)

`bash scripts/release.sh --dry-run` from an isolated detached worktree at the exact tip:

```
OK  [1/5] clean tree
OK  [2/5] remote parity 0/0 (HEAD == origin/main at 9747d9df6b9a)
OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])
OK  [4/5] CI green on HEAD (run 48458459457 succeeded for 9747d9df6b9a)
OK  [5/5] tag v0.2.0 is free (no local or origin tag)
exit 0 — no tag created, nothing pushed
```

Contention preflight: `contention-census.sh` against the checkout returned no runner PIDs
(only this probe's own shells); newest wave manifest is `consensus-foreman-2026-12-09-03-29-35.json`
(mtime 2026-12-08 22:44, base_sha `-`, names no worktree) — no worker owns this tree.

## Gate table

| Gate | Status | Evidence | Owner |
|---|---|---|---|
| Version prep | PASS | VERSION 0.2.0 == CHANGELOG `[0.2.0]`; prep row `RELEASE-CONSENSUS-013` complete | — |
| Mechanical 5-gate dry run | PASS | 5/5, exit 0 at `9747d9df` | — |
| Exact-SHA CI | PASS | ci.yml run `48458459457` success on `9747d9df`; check-run census 13 = 11 success / 2 skipped (`E2E (Real LLM)`, `GitReins Evaluator (Tier 2)`) / 0 failed | — |
| Tag surface free | PASS | remote tags `v0.1.0` only (annotated `9541a9ff`, peeling `01487c24`); no local `v0.2.0`; forge holds exactly one Release (v0.1.0, non-draft, non-prerelease, 2026-12-01T20:10:52Z) | — |
| Owner authorization for THIS cut | BLOCKED | whole-file owner-class actor census over 1538 event lines returns exactly one: 1311 (`owner-rulings-apply`, 2026-11-29T23:25:46Z) scoped to `RELEASE-CONSENSUS-3` (the v0.1.0 cut). No v0.2.0 word. | Bane |
| Passing candidate-bound battery | BLOCKED | `SCN-CONSENSUS-037..040` pending with `updated_at` 2026-12-09T03:43Z unchanged; no battery newer than the 2026-12-09T03:43Z harvest | QA / dogfood lane |
| Tier-2 verdict, exact-candidate | PARTIAL (ancestor-bound) | verdict `3232417f` reads `passed=true`, `pass_class=judged`, `tier2_skipped=false` at graded commit `8ef869c1`; `8ef869c1..9747d9df` is ancestor-bound with a 3-path product delta (`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`) plus bookkeeping paths → not exact-candidate | `RELEASE-CONSENSUS-012` (blocked) |
| Curated notes consumed by publish path | BLOCKED | `docs/release/v0.2.0-notes.md` exists; zero hits for a notes artifact across `.goreleaser.yaml`, `.github/workflows/release.yml`, `scripts/release.sh`, `docs/release.md`. GoReleaser still generates the body from the commit log. | `RELEASE-CONSENSUS-015` (pending) |
| Dogfood / deployment freshness | UNVERIFIED | no new battery since the 2026-12-09T03:43Z harvest | dogfood lane |

## Not filed on this board: lane admission cadence (re-measured live, read-only)

Read from the running scheduler's own database (`/home/kara/.hermes/coding-hermes/scheduler.db`)
and the projects table, not from a log tail:

- `consensus-releng` row: `cooldown_s=86400`, `admission_mode=cooldown`.
- Ticks in the trailing 24h: **62** for `consensus-releng` (1 currently running) against
  `consensus-ops` 15, `consensus-foreman` 8, `consensus-pm` 4, `consensus-qa` 1 — peers on the
  same or stricter cooldown.
- The count is MONOTONIC across this lane's own passes: 58 (01:44Z pass) → 61 (02:26Z pass)
  → 62 (this pass, 02:41Z). This lane fires roughly every 15 minutes on a 24-hour cooldown.

Two self-feeding paths remain the explanation: each fire appends an audit event on
`RELEASE-CONSENSUS-014` (a board wake), and the board never drops below 24 pending rows (the
early-admission path stays eligible). The defect is in the scheduler's admission path — a
surface this repository does not contain, so a consensus board row would dispatch a worker at
code that is not here. Reported here and in delivery instead of filed. Escalation-worthy:
the lane is consuming ~4x its nearest peer's tick budget on a product tree that has not moved
since 2026-12-01.

## Churn cost on the notes gate

Every pass of this lane lands two commits (evidence artifact + board carrier), and every
commit is a bullet in the GoReleaser notes window (`git log <tag>..HEAD`). Gate (d) therefore
grows by ~2 bullets per pass on a STATIC product: 243 non-merge commits now, of which 99 carry
a `board` subject and 8 an `evidence` subject. That is a finding the owning row
(`RELEASE-CONSENSUS-015`) should carry — the curated notes draft is the remedy for exactly
this noise.

## Streak

NO CUT on every pass since the v0.1.0 cut (2026-12-01). The `/releases/consensus/` ledger
family held 26 pass records at the predecessor's measurement and none authorized a cut; this
pass mints pass record 27 (plus its delivery sibling). A cut requires the owner word plus a
green five-gate dry run at the exact tip — never a re-cut of an existing tag.

## Carrier binding

Authored before its own commit exists, so the carrier SHA, the remote readback, and the
carrier's own CI receipt are recorded in the DuckBrain ledger record
`/releases/consensus/consensus-releng-2026-12-10-02-41-53-pass1` (and its `-delivery` sibling),
minted after the push. This artifact's own sha256 and the board carrier are named there.
