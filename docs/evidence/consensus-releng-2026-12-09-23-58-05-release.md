# consensus releng satellite — tick `consensus-releng-2026-12-09-23-58-05`

Lane: `consensus-releng` (verify-only release satellite). Measured by tick
`consensus-releng-2026-12-09-23-58-05` at 2026-12-10T00:00Z–00:06Z (UTC; the tick id's
clock component is UTC and agrees with `date -u`).
Product checkout: `/home/kara/totalwindupflightsystems/consensus` (canonical git root). The lane
stand-in `/home/kara/.hermes/stand-in/releng-lane/consensus` is not a Git root; it carries only a
`.coding-hermes/board` symlink into that checkout and is a carrier hint only.
Release-authority remote: `totalwindupflightsystems/consensus` (from `git remote get-url origin`,
not the folder name). Default branch `main` (`git ls-remote --symref origin HEAD` → `refs/heads/main`).

Board reads were taken from the fetched tree (`git show origin/main:.coding-hermes/board/…`).
The canonical checkout HEAD is `50d12626`, behind `origin/main` by two commits; a verify-only pass
must not fast-forward a shared checkout to inspect its newer tip.

## Decision

**NO CUT — carrier-only bounded carry.** No tag was created or moved, no Release object was created
or edited, no artifact was built, no release-notes file was edited, no worker was dispatched,
`WAVE_BUDGET=2` unused (both holding blockers are owner-side, so nothing in this lane's remit is
worker-executable).

The cut is held by the same four decision gates as the previous fire — owner authorization, a
candidate-bound passing live battery, the tier-2 coverage ruling, and notes-consumption wiring —
**not** by a mechanical precondition: the repository's own preflight printed 5/5 and exited 0 at this
exact measured tip.

## Cheap-idle digest

Previous fire that published a carrier: tick `consensus-releng-2026-12-09-22-41-22`, artifact
`docs/evidence/consensus-releng-2026-12-09-22-41-22-release.md` at evidence commit `ea544363`,
board carrier `0e3da9e8`, certified candidate `f4eeb511`.

This tick's digest (one whole-file board read from the fetched `origin/main` tree):

| digest attribute | value | vs previous fire |
|---|---|---|
| origin/main tip | `0e3da9e8b8df077a5322650e12b93b55e91ab991` | moved (+2: the previous fire's own evidence + board carriers) |
| pending rows | 24 | identical set |
| blocked rows | 2 (`RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014`) | identical |
| in-progress claims | 1 (`README-16`, `worker_status=pending`) | identical |
| newest `defer_review_by` | 2026-12-21 (not passed; today 2026-12-10 UTC) | identical |
| newest `events.jsonl` id | 1522 (1532 lines) | +1 (previous fire's own audit event) |
| board rows parsed | 610 → 610, 0 unparsable, 0 added / 0 removed / 0 status or defer changes | identical |

`scripts/cheap-idle-digest.py` classified the pair `aeaea239..origin/main` as **CARRIER-ONLY**:
product-path delta 0, rows identical, no expired review. The tip did move, and the trigger's digest
definition keys on the `origin/main` SHA itself rather than on a normalized self-authored carrier, so
this pass ran the bounded carry sweep (preflight + exact-SHA CI + row refresh) instead of the
first-turn exit. The advance is bookkeeping-only: `git diff --name-only aeaea239..0e3da9e8` names
exactly `.coding-hermes/board/{events,tasks}.jsonl` and the previous fire's evidence document.

## Carried and fresh measurements

| measurement | value | basis |
|---|---|---|
| certified product SHA | `f4eeb511a060ce2bade23357f765965cc8dbccf3` | predecessor render 2026-12-09T18:15Z; product-path delta to this tip 0 paths |
| product-path delta `f4eeb511..0e3da9e8` (fresh) | **0 paths** (excluding `.coding-hermes`, `releng`, `reports`, `docs/evidence`) | `git diff --name-only` this pass |
| census `v0.1.0..0e3da9e8` (fresh) | 227 non-merge, feat=3, fix=33, 0 breaking subjects, 0 breaking footers; `sum_check=227==227` | `scripts/conventional-commit-census.py` |
| prefix census of that range | board 90 / chore 39 / docs 21+ / evidence 8 / ops 7 / fix 33 / test 7 / feat 3 / style 1 / shim 1 / audit 1 / wip 1 / non-conventional 1 | same helper |
| proposed bump if authorized | minor → `v0.2.0` (mechanical `bump_rule` only, not a decision) | 3 feat, 33 fix, 0 breaking |
| `VERSION` / newest CHANGELOG heading | `0.2.0` / `[0.2.0]` | driver gate 3 |
| prior live battery | `b47b7d71`, 7 pass / 4 fail, 3-path product delta to this tip | candidate-adjacent negative evidence, not a passing gate |
| tier-2 verdict | `.gitreins/history/2026-12-08/3232417f/verdict.json`: `passed=true`, `pass_class=judged`, `tier2_skipped=false`, graded commit `8ef869c1` | on-disk history; ancestor of tip with product delta → BOUND-VIA-ANCESTOR, not exact-candidate |
| curated notes draft | `docs/release/v0.2.0-notes.md`, 6490 bytes, present at the tip | existence check in the measured tree |
| forge releases / tags | exactly one Release (`v0.1.0`, 2026-12-01T20:10:52Z); remote tags `v0.1.0` only | `gh release list`, `git ls-remote --tags` |

The census delta of +2 against the predecessor's 225 is exactly the predecessor fire's two
bookkeeping carriers; no product commit entered the range.

## Mechanical gate state at the measured tip `0e3da9e8` (fresh this pass)

Executed the repository's own preflight driver (`scripts/release.sh`, five ordered fail-closed checks)
in its documented `--dry-run` mode from an isolated detached worktree at the exact tip
(`/home/kara/.hermes/cache/scratch/releng-wt-2358`, `git status --porcelain` empty before the run).

| # | gate | receipt printed by the driver |
|---|---|---|
| 1 | tree clean | `OK  [1/5] clean tree` |
| 2 | remote parity 0/0 | `OK  [2/5] remote parity 0/0 (HEAD == origin/main at 0e3da9e8b8df)` |
| 3 | `VERSION` == newest numeric CHANGELOG heading | `OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])` |
| 4 | CI green on the exact HEAD SHA | `OK  [4/5] CI green on HEAD (run 48424697518 succeeded for 0e3da9e8b8df)` |
| 5 | tag collision (local and origin) | `OK  [5/5] tag v0.2.0 is free (no local or origin tag)` |

Closing line: `Preflight passed for totalwindupflightsystems/consensus @ 0e3da9e8b8df — release v0.2.0
is ready to cut.` The driver's own terminal line reads `Dry run: no tag was created and nothing was
pushed.` Wrapper-captured exit status `RC=0`, taken from the driver, not from a pipe.

Exact-SHA check-run census on `0e3da9e8b8df077a5322650e12b93b55e91ab991` (13 runs): 11 success
(Build & Test, all four cross-builds, GolangCI-Lint, Docker Build & Push, Postgres Integration,
GitReins Guard Tier 1, GoReleaser Config), 2 skipped (E2E Real LLM, GitReins Evaluator Tier 2 — the
expected board-only shape), **0 failed**.

## Holding gates (re-measured at this tip, unchanged)

**(a) Owner cut authorization — ABSENT.** A whole-file actor census of `events.jsonl` (1532 lines) for
owner-class actors returns exactly one event: id 1311, 2026-11-29T23:25:46Z, actor
`owner-rulings-apply`, scoped to `RELEASE-CONSENSUS-3` (the v0.1.0 cut). Newest event is 1522 (this
lane's own predecessor audit event); nothing in the range authorizes a v0.2.0 cut, and this tick
carries no owner word.

**(b) Candidate-bound passing live battery — UNMET.** `SCN-CONSENSUS-037..040` all remain `pending`
with `updated_at` untouched since the 2026-12-09T03:43Z harvest, and all four battery-resolution
worktrees (`/home/kara/worktrees/consensus-SCN-CONSENSUS-037..040`) stand at base
`1fede6b03a6e6faa6a9cfb57dbda49a6d68aba9c`, clean, 0 commits ahead — no resolution work is in flight.
The newest candidate-equivalent live battery remains the 2026-12-08 `b47b7d71` run at 7 pass / 4 fail,
whose product-path delta to this tip is 3 paths (`docs/runbooks/README.md`,
`docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`) — negative evidence, and not
even byte-candidate-bound.

**(c) Tier-2 coverage ruling — owner-gated, blocked.** Verdict `3232417f` is the only PASS on disk
(`pass_class=judged`), graded at `8ef869c1`, an ancestor with a non-empty product delta; it is
BOUND-VIA-ANCESTOR, not exact-candidate. Its coverage debt is owned by blocked `RELEASE-CONSENSUS-012`.

**(d) Curated-notes consumption — unwired.** An exact grep over the publish path at this tip returns
**0 hits** for the notes artifact across `.goreleaser.yaml`, `.github/workflows/release.yml`,
`scripts/release.sh` and `docs/release.md`. The tag-triggered body is auto-generated from the commit
log, so the curated `Known issues` section would not survive publication. Owned by
`RELEASE-CONSENSUS-015` (pending).

## Lineage

Eighth fire in the 15:44Z–00:06Z window (predecessors: 15-44-18, 18-04-50, 19-52-23 carrier-less,
20-13-23, 21-28-46, 22-27-15 ledger-only, 22-41-22). The previous fire published its artifact
(`ea544363`) and board carrier (`0e3da9e8`) and delivered; this pass re-derived its readings live at
`0e3da9e8` rather than quoting them.

Lane cadence remains far above the configured 86400s cooldown (eight fires in ~8.4 hours). That is
owner-configured surface behavior; it is recorded here as context and was deliberately not filed as
worker work.

## Mutations this pass (planned at draft time)

- Evidence artifact (this file) committed alone and pushed to `origin/main`.
- Board carrier: row `RELEASE-CONSENSUS-014` note refresh plus one audit event, committed separately
  after the artifact push and read back from the remote tree.
- DuckBrain ledger record under namespace `consensus`.
- Delivery of the decision and evidence table to the lane thread.

Nothing else was written to the product tree. No worker was dispatched.
