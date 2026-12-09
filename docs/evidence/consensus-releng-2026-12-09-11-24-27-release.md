# consensus releng satellite — 2026-12-09T11:24:27 tick

Lane: `consensus-releng` (verify-only release satellite).
Product checkout: `/home/kara/totalwindupflightsystems/consensus` (canonical git root; the lane stand-in
`/home/kara/.hermes/stand-in/releng-lane/consensus` carries only `.coding-hermes/board` symlinked into it).
Release authority remote: `totalwindupflightsystems/consensus` (GitHub; derived from `git remote get-url origin`, not the folder name).
Default branch: `main`.

## Decision

**NO CUT.** No tag was created or moved, no Release object was created or edited, no artifact was built,
no worker was dispatched, no release-notes file was edited. The three holding gates are unchanged from the
two preceding passes, plus one NEW measured finding about the curated notes draft (below).

## Cheap-idle gate

Previous published digest (tick `consensus-releng-2026-12-09-10-53-13`): candidate `96212d05`,
23 pending rows, newest `defer_review_by` 2026-12-21, one in-progress claim (`README-16`).

This tick's digest after `git fetch`:

| digest attribute | value | vs previous |
|---|---|---|
| origin/main tip | `b84ea8cf218042ee8217430594d2b6cb55164dcf` | moved (+1 commit) |
| pending rows | 23 | identical |
| in-progress claims | `README-16` | identical |
| newest `defer_review_by` | 2026-12-21 (not passed; today 2026-12-09) | identical |
| newest events.jsonl id | 1512 | identical |

The tip move is bookkeeping-only and is this lane's OWN predecessor carrier:
`git diff --name-only 96212d05 b84ea8cf` = `.coding-hermes/board/tasks.jsonl` +
`docs/evidence/consensus-releng-2026-12-09-10-53-13-release.md`. Product-source delta across the pair: **0 paths**
(`git diff --name-only 96212d05 b84ea8cf -- . ':(exclude).coding-hermes' ':(exclude).gitreins'` returns only the
lane's own evidence document). Because the "same tip" half of the cheap-idle test fails, the bounded
re-verification ran rather than a full sweep: repo identity, census, per-SHA CI, owner-authorization census,
candidate-battery row state, and the publish-path input identity of `RELEASE-CONSENSUS-015`.

## Census (`v0.1.0..origin/main`, skill script `scripts/conventional-commit-census.py`)

```
range=v0.1.0..origin/main
non_merge_total=198
  feat=3  fix=33  chore=39  docs=21  test=7  style=1
  other_conventional=93  non_conventional=1
breaking_subjects=0  breaking_footers=0
bump_rule=minor
```

Proposed bump if a cut were authorized: **minor → v0.2.0** (3 feat, 33 fix, no breaking subject or footer).
The same bump is already carried by the cut-contract row and by the in-tree version surfaces below.

## Repository-owned release tooling (inventoried, not invoked)

- `scripts/release.sh` — repo preflight; five ordered fail-closed checks read from the script header:
  (1) tree clean, (2) remote parity 0/0, (3) `VERSION` equals the newest numeric `CHANGELOG.md` heading,
  (4) CI green on the exact HEAD SHA, (5) tag collision on both local and origin. It never creates or pushes
  tags in `--dry-run`; the non-dry-run form creates only the local annotated tag.
- `.github/workflows/release.yml` — tag-triggered (`v*`), runs GoReleaser with the `contents: write` scope;
  the tag guard is gated off under `act`, and publishing is only exercised by a real tag push.
- `.goreleaser.yaml` — build matrix `linux/darwin × amd64/arm64`, `CGO_ENABLED=0`, archives + `checksums.txt`,
  and a changelog generated from the commit log that EXCLUDES `^docs:`, `^chore:`, `^test:`.
- `docs/release.md` — cut procedure and rollback.
- `docs/release/v0.2.0-notes.md` — curated draft (see the new finding).

## Mechanical gate state at tip `b84ea8cf` (driver dry-run executed read-only)

Executed the repository's own preflight in its dry-run mode from a detached worktree at the tip
(`/home/kara/consensus-wt-releng-1124-pre`, HEAD `b84ea8cf`). It printed `OK [1/5]` through `OK [5/5]`,
then `Preflight passed for totalwindupflightsystems/consensus @ b84ea8cf2180 — release v0.2.0 is ready to cut`,
and exited 0. Its dry-run created no tag and pushed nothing.

| # | gate | receipt printed by the driver |
|---|---|---|
| 1 | tree clean | `OK [1/5] clean tree` |
| 2 | remote parity 0/0 | `OK [2/5] remote parity 0/0 (HEAD == origin/main at b84ea8cf2180)` |
| 3 | `VERSION` == newest numeric CHANGELOG heading | `OK [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])` |
| 4 | CI green on exact HEAD SHA | `OK [4/5] CI green on HEAD (run 48286812178 succeeded for b84ea8cf2180)` — independent read of Actions run `48286812178` (workflow `CI`, `success`, 2m6s) agrees |
| 5 | tag collision | `OK [5/5] tag v0.2.0 is free (no local or origin tag)`; the only Release object is `consensus v0.1.0` (2026-12-01T20:10:52Z) |

The shared checkout itself reads ahead 1 / behind 8 on `main` (see stranded carrier); the dry-run ran in the
detached tip worktree, so its parity check describes the candidate tree, not the shared working copy.

Mechanically the driver would proceed. It is the lane's decision gates below — not a red preflight — that hold
the cut, and none of them is expressible in `scripts/release.sh`.

## Holding gates (unchanged, each re-measured this pass)

**(a) No owner authorization for v0.2.0.** Whole-file actor census of `events.jsonl` (1512 lines) returns exactly
one owner-class event, id `1311` (actor `owner-rulings-apply`, scoped to `RELEASE-CONSENSUS-3` = the v0.1.0 cut).
The newest event is `1512`, this lane's predecessor row refresh. Nothing in the log authorizes a v0.2.0 cut, and
this tick's triggering thread carries no owner word.

**(b) Candidate-bound live battery UNMET.** `SCN-CONSENSUS-037` (s2 read_file edit+glob legs), `-038` (s5
containment escape with `is_error=0`), `-039` (s9 compaction with empty summary), `-040` (s15 task-completion
edits) are all pending with `updated_at` unchanged since the 2026-12-09T03:43Z harvest. All four wave worktrees
(`/home/kara/worktrees/consensus-SCN-CONSENSUS-037..040`, branch family `wt/SCN-CONSENSUS-*`) sit at base
`1fede6b0`, clean, zero commits — no resolution work is in flight. The newest candidate-equivalent live battery
remains the 2026-12-08 `b47b7d71` run at 7 pass / 4 fail, whose product-path delta against this tip is 3 paths
(`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`); nothing
binds the candidate positively, so an exact-candidate gate is absent, not green.

**(c) `RELEASE-CONSENSUS-015` — publish path does not consume the curated notes draft.** Re-proved by input
identity: `96212d05..b84ea8cf` touches none of `.github/workflows/release.yml`, `.goreleaser.yaml`,
`scripts/release.sh`, `docs/release.md` or `docs/release/v0.2.0-notes.md`. At this tip the publish path still
generates its body from the commit log (`.goreleaser.yaml` changelog filters) and neither the workflow nor the
preflight references `docs/release/v0.2.0-notes.md`.

## NEW finding this pass: the curated notes draft is stale relative to the tip

`docs/release/v0.2.0-notes.md` fixes its census at range `v0.1.0..d9953660` — **159 non-merge commits, feat=2,
fix=33**. Measured at this tip the same range is **198 non-merge, feat=3, fix=33**
(`git rev-list --no-merges --count v0.1.0..b84ea8cf`). `d9953660` is an ancestor of the tip, so the draft is a
strict subset, not a divergence.

The 39-commit delta contains exactly ONE shipped-product commit: `7acf985f` (2026-12-09)
`feat(ops): add sidecar liveness probe + runbook (OPS-CONSENSUS-3)`, moving
`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`. Every other
commit in the delta is bookkeeping/evidence/release-surface (`CHANGELOG.md`, `VERSION`, the notes file, board and
evidence carriers).

Consequence: even if the publish path DID consume the draft, the body would not describe a shipped feature at the
tag target, and the draft's "Census at cut time" block would print figures that no longer reconcile
(159 vs 198 non-merge, 2 vs 3 feat). This is fresh material for `RELEASE-CONSENSUS-015` and for the draft's
mandatory Known issues section; it is carried as an audit event on that row, not as a duplicate row.

## Stranded local carrier (preserved, not pushed)

The canonical checkout reads `ahead 1, behind 8` on `main`, carrying unpushed `a72d5c35`
(`chore(board): harvest stranded board rows from tick consensus-pm-2026-12-09-09-45-34 (SCHED-GAP-17041)`)
whose substance is already published upstream by later carriers. A verify-only pass must not fast-forward a
shared checkout merely to inspect its newer tip and must not push another lane's work, so it is preserved as-is.

## Mutation order actually executed

1. Read-only evidence collection at the fetched tip, including the repository's own preflight in dry-run mode
   from a detached worktree at the tip (5/5, exit 0); no tag, no release, no build, no notes edit.
2. This artifact written and committed from a detached worktree at `b84ea8cf`; that commit is the evidence carrier.
3. Board write (single `RELEASE-CONSENSUS-014` refresh: status stays `blocked`, candidate re-bound in
   `blocked_reason`, appended note) plus one audit event on `RELEASE-CONSENSUS-015`, in a separate board carrier
   commit, staged by explicit pathspec.
4. Push; verify the pushed refs and per-SHA CI on the carriers.
5. This lane's durable record, then delivery.

## Rule-fired summary

- Cheap-idle: digest NOT identical (tip moved), bounded re-verification run; row set, claim set and newest
  `defer_review_by` unchanged.
- Bookkeeping-only advance after judging: `96212d05..b84ea8cf` product-path delta 0 → reported as
  bookkeeping-only, not carried into the cut decision as product movement.
- CI truth per-SHA (`48286812178` on `b84ea8cf`), never "latest run on main".
- Separate authorization from readiness: the blockers are named; the real block is absent owner authorization
  plus an unbound candidate battery, not "waiting on permission" alone and not a red gate.
- Notes-artifact staleness reported as input for its own row; no tag, no empty carrier, no re-dispatch.
