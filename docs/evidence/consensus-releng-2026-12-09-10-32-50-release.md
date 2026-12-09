# Consensus release readiness — 2026-12-09-10-32-50 (pass-01)

Decision: **NO CUT**. Candidate (remote tip) `d8a9098ef373d346e91f148ed98c507880d2717b`; shipped tag `v0.1.0` peels to `01487c2448ec778d6f7e5832beccf9f2fbb0f341` on the forge (`git ls-remote --tags`: `v0.1.0` annotated `9541a9ff`, peeled `01487c24`). No tag, no Release object, no artifact build, no release-notes edit, no worker dispatch, no board row filed this pass.

Lane: consensus-releng (verify-only release satellite). Pass ordinal: pass-01 of this tick id; ledger family `/releases/consensus`, namespace `releases` (see Lineage).

## Delta vs the predecessor fire (the only surfaces that could move)

Products paths did not move: `git diff --name-only 46170cab..d8a9098e -- . ':(exclude).coding-hermes' ':(exclude).gitreins' ':(exclude)docs/evidence'` is empty. The tip advanced one bookkeeping commit.

| Surface | Predecessor fire `consensus-releng-2026-12-09-09-59-11` (tip `46170cab`) | This fire (tip `d8a9098e`) | Flipped? |
|---|---|---|---|
| Remote tip | `46170cab8df95449b611210e0b3983b920f1f62e` | `d8a9098ef373d346e91f148ed98c507880d2717b` (`ops: annotate consensus sidecar outage measurement`, board-only) | moved, bookkeeping-only |
| Exact-SHA CI | run `48271692619` success | run `48279576063` success on `d8a9098ef373`; 13 check-runs = 11 success, 2 skipped, 0 failed | re-measured |
| Release driver preflight | 5/5 **carried** from `c1e22739` (not measured at `46170cab`) | 5/5 **freshly measured** at `d8a9098e`, exit 0 captured before any pipe | measured now |
| Census `v0.1.0..tip`, non-merge | 195 | 196 (feat 3 / fix 33 / 0 BREAKING markers) | +1 bookkeeping commit |
| Tag inventory | `v0.2.0` free | `v0.2.0` still free local and origin; only `v0.1.0` exists | no change |
| Forge releases | `v0.1.0` only | `v0.1.0` only, `isDraft=false`, `isPrerelease=false` | no change |
| Blocker (b) owner authorization | absent | still absent (only event 1311, `v0.1.0` scope) | no change |
| Blocker (c) battery resolution | SCN-037..040 pending, no work in flight | identical: pending, worktrees at base `1fede6b0`, clean, 0 commits ahead | no change |
| RELEASE-CONSENSUS-015 liveness | live | still live (defect re-verified this pass) | no change |

## Gates measured live at `d8a9098e`

Clean detached worktree at the exact remote tip, `git status --porcelain` empty:

```
OK  [1/5] clean tree
OK  [2/5] remote parity 0/0 (HEAD == origin/main at d8a9098ef373)
OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])
OK  [4/5] CI green on HEAD (run 48279576063 succeeded for d8a9098ef373)
OK  [5/5] tag v0.2.0 is free (no local or origin tag)
exit 0
```

The repository's own driver was used (`scripts/release.sh --dry-run`, per Bane's release-tooling doctrine); `gh release create` was **not** invoked, because this project publishes through the tag-triggered GoReleaser workflow in `.github/workflows/release.yml`.

Exact-SHA check-run census on `d8a9098ef373d346e91f148ed98c507880d2717b`: 13 runs — 11 success, 2 skipped (`GitReins Evaluator (Tier 2)`, `E2E (Real LLM)`), 0 failed. The two skipped checks are absent, not green; they are event-class-limited by design (`if:` conditions in the workflow sources) and are not counted as evidence of a passing candidate-bound battery.

Version class: 196 non-merge commits since `v0.1.0`, conventional-prefix census feat 3 / fix 33 / docs 21 / chore 39 / test 7 / board 75 / evidence 8 / ops 5 / style 1 / others 4, zero `BREAKING CHANGE` footers and zero `!` subjects. Proposed **minor → v0.2.0**, unchanged. The VERSION stamp and the promoted `[0.2.0]` CHANGELOG heading already agree; the marker scan does not prove source compatibility, only that nothing claims a break.

## Cut contract: unchanged, still blocked on two owner-side preconditions

`RELEASE-CONSENSUS-014` (blocked, P1) remains the single cut contract for v0.2.0 and is refreshed in place by this pass, not duplicated.

- **(a) version prep — SATISFIED.** `RELEASE-CONSENSUS-013` complete (board event 1499), prep commit `70150d95`, judge run `3232417f` overall PASS `pass_class=judged`.
- **(b) owner authorization for a *v0.2.0* cut — ABSENT.** Whole-file actor census of `.coding-hermes/board/events.jsonl` returns exactly one owner-class event: id 1311, `2026-11-29 23:25:46`, actor `owner-rulings-apply`, scoped to `RELEASE-CONSENSUS-3` (the v0.1.0 cut). Newest events are 1504–1511 (ops annotations, SCN-037..040 filings, OPS-CONSENSUS-3 dispatch) and authorize nothing. This tick carries no owner word.
- **(c) a PASSING candidate-bound battery — UNMET.** `SCN-CONSENSUS-037`..`040` all remain `pending` (untouched since the 2026-12-09T03:43Z harvest). The battery-resolution wave `consensus-foreman-2026-12-09-03-29-35` is still `status: prepared` with four worker worktrees at base `1fede6b0`, each clean and 0 commits ahead — no resolution work is in flight. The newest candidate-equivalent live battery remains the 2026-12-08 run at `b47b7d71`: 7 pass / 4 fail (s2 read_file edit+glob legs missing, s5 workspace containment escape with `is_error=0`, s9 compaction accepted with empty `summary_text`, s15 task-completion edits missing; s2/s9/s15 carried a provider-route confound). Product-path delta `b47b7d71..d8a9098e` is 3 paths — `docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh` — so even that negative evidence is not byte-candidate-bound, and no run binds the candidate positively.

## Publication-path caveat carried forward (RELEASE-CONSENSUS-015)

Re-verified live at this tip, not carried as prose: neither `.github/workflows/release.yml` nor `.goreleaser.yaml` nor `scripts/release.sh` references `docs/release/v0.2.0-notes.md`; `.goreleaser.yaml:27-33` generates the body from the commit log while excluding `^docs:`, `^chore:`, `^test:`; the only `notes` hit in `docs/release.md` (line 34) is the BREAKING-marker sentence, not the versioned file. The draft `docs/release/v0.2.0-notes.md` (6490 bytes, with the mandatory Known issues section) therefore cannot reach the Release body through the documented path. `RELEASE-CONSENSUS-015` (pending, P3) is worker-executable and should land before the cut; this lane verifies and does not develop, so it was not dispatched here.

## Findings measured and deliberately NOT filed

- **Stranded local carrier.** The canonical checkout `/home/kara/totalwindupflightsystems/consensus` has diverged: local `main` is 1 ahead / 6 behind origin, carrying unpushed `a72d5c35` (`chore(board): harvest stranded board rows from tick consensus-pm-2026-12-09-09-45-34`, 2026-12-09 09:57:06Z). Its sole change is a bookkeeping restamp of `RELEASE-CONSENSUS-015.updated_at` (`06:52:46Z` → `09:54:55Z`); row content is otherwise identical to origin's copy, so its substance is already published. Preserved, not pushed: another lane's commit is not this pass's to publish.
- **Worktree churn.** A clean detached worktree created at `d8a9098e` for the gate run was reaped by the worktree-hygiene cron mid-pass; readings from it were taken before removal and were re-taken in a fresh worktree at the same SHA for this artifact. No measurement depends on the reaped tree.
- **Wave hygiene.** `consensus-foreman-2026-12-09-03-29-35` is a `prepared` wave with zero landed commits since 03:44Z. Its four worktrees are clean and unreferenced by any live process; the stalled close-out belongs to the foreman lane, not this one. No row filed (the wave is already tracked by SCN-037..040).
- **Ambient lanes.** `consensus-ops` dispatched one worker on `OPS-CONSENSUS-3` (event 1511, 07:23Z) and a scheduler `go test` battery is running in another repository. Neither owns this checkout; the canonical tree stayed clean throughout.

## Mutations performed by this pass

1. Evidence artifact (this file) committed on top of origin tip `d8a9098e`.
2. `RELEASE-CONSENSUS-014`: appended pass note, refreshed `blocked_reason` (candidate SHA, fresh receipts), status left `blocked`.
3. Both committed in one carrier and pushed to `origin/main`.
4. DuckBrain ledger record minted **after** the push, under `/releases/consensus/consensus-releng-2026-12-09-10-32-50-pass1` (namespace `releases`, domain `event`).

No tag was created, no tag was moved, no Release object was edited, no product file was touched.

## Lineage

Ledger enumeration over `/releases/consensus` (namespace `releases`, shard `event/2026-12/0001.jsonl` and `.keys/keys.json`, not `current.jsonl` alone) lists keys for 2026-12-09 at 00-33-13, 01-07-24, 01-37-21, 01-50-44, 02-10-30, 02-53-41, 03-06-31, 04-29-46 (+`-correction`), 04-39-56, 04-52-33, 05-21-09, 05-48-57, 06-17-29, 06-39-10, 07-06-44, 07-41-46, 08-06-15, 08-24-26, 08-52-43, 09-07-15 (+`-delivery`), 09-22-05 (+`-correction`) and **09-59-11** — all `-pass1`. No key names `consensus-releng-2026-12-09-10-32-50`, no commit on any ref names it, and the forge published nothing inside this tick's window, so this is the first fire of this tick, pass-01. Predecessor ledged pass: `consensus-releng-2026-12-09-09-59-11-pass1` (tip `46170cab`, carry-only, no artifact, no board write).

Digest of record for cheap-idle on the next fire: tip `d8a9098e`, 23 pending rows, newest `defer_review_by` `2026-12-21` (OPS-CONSENSUS-2 / REVIEW-CONSENSUS-9), 1 in-progress claim (`README-16`, since 2026-12-06T14:42Z), 1 blocked (`RELEASE-CONSENSUS-014`).
