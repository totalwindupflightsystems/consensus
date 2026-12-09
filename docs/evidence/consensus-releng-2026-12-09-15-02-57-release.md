# consensus releng satellite — tick `consensus-releng-2026-12-09-15-02-57`

Lane: `consensus-releng` (verify-only release satellite). Measured by tick
`consensus-releng-2026-12-09-15-02-57` at 2026-12-09T15:05Z.
Product checkout: `/home/kara/totalwindupflightsystems/consensus` (canonical git root; the lane stand-in
`/home/kara/.hermes/stand-in/releng-lane/consensus` carries only `.coding-hermes/board` symlinked into it).
Release-authority remote: `totalwindupflightsystems/consensus` (GitHub; derived from `git remote get-url origin`,
not from the folder name). Default branch `main`.

## Decision

**NO CUT.** No tag was created or moved, no Release object was created or edited, no artifact was built,
no worker was dispatched, no release-notes file was edited. `v0.2.0` does not exist locally or on the forge.
The cut stays held by the same four decision gates — owner authorization, a passing candidate-bound live
battery, the owner-gated tier-2 coverage ruling, and notes-consumption wiring — **not** by a red mechanical
preflight, which passed 5/5 on the exact measured tip.

## Cheap-idle gate

Last CARRIER fire: tick `consensus-releng-2026-12-09-14-38-37`, artifact
`docs/evidence/consensus-releng-2026-12-09-14-38-37-release.md`, candidate `1163a8a3`, 22 pending rows,
blocked 2, one in-progress claim (`README-16`), newest `defer_review_by` 2026-12-21.

This tick's digest (one whole-file board read after `git fetch origin main`):

| digest attribute | value | vs previous carrier fire |
|---|---|---|
| origin/main tip | `e3c3c1cebfa39556bee02df908e452c243537938` | moved (+5 commits) |
| pending rows | 22 | identical |
| blocked rows | 2 (`RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014`) | identical |
| in-progress claims | `README-16` | identical |
| newest `defer_review_by` | 2026-12-21 (not passed; today 2026-12-09) | identical |
| newest events.jsonl id | 1515 (1525 lines) | identical |

The tip moved, so the digest is NOT identical on the tip axis and the bounded re-verification ran.
No `defer_review_by` date has passed. This tick id appears in no carrier commit and in no DuckBrain key
(`grep` over `event/` gives zero stems), so this is the first fire of this tick, not a re-fire.

Movement `1163a8a3..e3c3c1ce` (5 commits):

| commit | subject | paths | class |
|---|---|---|---|
| `fe777d64` | `docs(releng): consensus-releng-2026-12-09-14-38-37 readiness refresh — NO CUT carried` | prior artifact | lane evidence |
| `64c2a19a` | `docs(releng): dated correction — mid-pass tip advance 1163a8a3 -> 28a4ac8a (shipped delta 0)` | prior artifact | lane evidence |
| `e0094730` | `docs(releng): correct verdict binding and execution claims` | prior artifact | lane evidence |
| `59fa58e5` | `board(releng): record no-cut evidence for consensus candidate` | board | board |
| `e3c3c1ce` | `chore(board): harvest stranded board rows from tick consensus-releng-2026-12-09-14-38-37 (SCHED-GAP-17041)` | board | board (harvest) |

Product-path delta `1163a8a3..e3c3c1ce` (excl. `.coding-hermes`, `releng`, `reports`, `docs/evidence`):
**1 path — `docs/runbooks/sidecar-liveness.md`**, the ops handoff correction `c72674d5` that the predecessor
fire already folded in its dated-correction section, re-measured here as shipped delta 0:
`grep -rn 'go:embed' cmd/ internal/` (run at this tip) returns exactly one directive,
`internal/migrate/migrate.go:26: //go:embed migrations/*`, so no Markdown under `docs/` can reach the binary.
`.goreleaser.yaml` archives binaries plus `checksums.txt` only; there is no docs payload in the ship set.
Classification: docs-class correction, not product movement → no re-census was owed; a fresh census was taken
anyway (below) so the record quotes a current number instead of a stale one.

## Census (`v0.1.0..e3c3c1ce`, skill script `conventional-commit-census.py`)

```
range=v0.1.0..e3c3c1cebfa39556bee02df908e452c243537938
non_merge_total=210
  feat=3  fix=33  chore=41  docs=26  test=7  style=1
  other_conventional=98  non_conventional=1
  recognized_conventional=111   sum_check=210 (must equal 210)
  unrecognized_types: board=82, evidence=8, ops=5, wip=1, shim=1, audit=1
breaking_subjects=0  breaking_footers=0
bump_rule=minor
```

Proposed bump if a cut were authorized: **minor → v0.2.0** (feat=3, fix=33, zero breaking subjects or
footers, structural review clean). The +8 over the predecessor's 202 is entirely bookkeeping
(board 79→82, docs 22→26, chore 40→41: this lane's carriers, the board refresh and the harvest).
No shipped behaviour entered the range this tick; the mechanical `bump_rule=minor` is not itself a semver
decision.

## Mechanical gate state at tip `e3c3c1ce` (repository preflight, dry-run)

Executed the repository's own preflight (`scripts/release.sh --dry-run` — creates no tag, pushes nothing)
from a detached worktree at the exact tip: `/home/kara/.hermes/cache/scratch/consensus-releng-20261209-1502`,
HEAD `e3c3c1ce`, `git status --porcelain` empty. Gate order read from the script before invoking it.

| # | gate | receipt printed by the driver |
|---|---|---|
| 1 | tree clean | `OK  [1/5] clean tree` |
| 2 | remote parity 0/0 | `OK  [2/5] remote parity 0/0 (HEAD == origin/main at e3c3c1cebfa3)` |
| 3 | `VERSION` == newest numeric CHANGELOG heading | `OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])` |
| 4 | CI green on exact HEAD SHA | `OK  [4/5] CI green on HEAD (run 48330718744 succeeded for e3c3c1cebfa3)` |
| 5 | tag collision | `OK  [5/5] tag v0.2.0 is free (no local or origin tag)` |

Final line `Preflight passed for totalwindupflightsystems/consensus @ e3c3c1cebfa3 — release v0.2.0 is ready
to cut.`; captured exit status (`${PIPESTATUS[0]}`) **0**.

Independent receipts, per-SHA (never "latest run on main"):

- Actions run `48330718744` — workflow `CI`, conclusion `success`, `createdAt 2026-12-09T14:59:55Z` on
  `headSha=e3c3c1cebfa39556bee02df908e452c243537938`.
- Check-run census on that exact SHA: **13 total — 11 success, 2 skipped, 0 failed** (the two skips are the
  standing `E2E (Real LLM)` and `GitReins Evaluator (Tier 2)` jobs).
- Forge Release objects: exactly one — `v0.1.0`, non-draft, non-prerelease, published `2026-12-01T20:10:52Z`.
- Remote tags: `v0.1.0` only (annotated object `9541a9ff11c71f9bf24a10b314fb4ded43e1e8ac`, peels
  `01487c2448ec778d6f7e5832beccf9f2fbb0f341`). No `v0.2.0` ref on the forge, none locally.

Mechanically the driver would proceed. The gates below are not expressible in `scripts/release.sh`.

## Holding gates (each re-measured this pass)

**(a) No owner authorization for a v0.2.0 cut.** Whole-file actor census of `events.jsonl` (1525 lines)
returns exactly one owner-class event: id `1311`, actor `owner-rulings-apply`, scoped to
`RELEASE-CONSENSUS-3` (the v0.1.0 cut). Newest events are `1514` and `1515`; neither authorizes a v0.2.0 cut.
The triggering thread carries no owner word.

**(b) Candidate-bound live battery UNMET.** `SCN-CONSENSUS-037` (s2 read_file edit+glob legs), `-038`
(s5 containment escape), `-039` (s9 compaction with empty `summary_text`) and `-040` (s15 task-completion
edits) are all still `pending` with `updated_at` unchanged since the `2026-12-09T03:43Z` harvest. All four
wave worktrees (`/home/kara/worktrees/consensus-SCN-CONSENSUS-037..040`) sit at base `1fede6b0`,
clean, zero commits ahead — no resolution work is in flight. The newest candidate-adjacent live battery
remains the 2026-12-08 `b47b7d71` run at 7 pass / 4 fail; its product-path delta to this tip is re-measured
this pass as the same 3 paths (`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`,
`scripts/check-sidecar-liveness.sh`), so it is candidate-adjacent negative evidence, not a passing gate.

**(c) Tier-2 gate is MIXED and owned by `RELEASE-CONSENSUS-012` (blocked, owner-gated).** Newest GitReins
history directory is `.gitreins/history/2026-12-08/3232417f`: `passed=true`, `pass_class=judged`, graded commit
`8ef869c1`. `git merge-base --is-ancestor 8ef869c1 e3c3c1ce` succeeds, and the product-path delta
`8ef869c1..e3c3c1ce` is the same 3 paths, so the verdict is **BOUND-VIA-ANCESTOR, never exact-candidate**.
No newer history directory exists. The owning row forbids any cut claim of a green tier-2 leg while it is open.

**(d) `RELEASE-CONSENSUS-015` — publish path does not consume the curated notes draft.** Re-proved by direct
grep at this tip: `v0.2.0-notes` appears **0 times** in `.goreleaser.yaml`, `.github/workflows/release.yml`,
`scripts/release.sh` and `docs/release.md`, while `docs/release/v0.2.0-notes.md` exists (6490 bytes,
unchanged since `2026-12-08T06:17Z`). The publish path still builds the body from a prefix-filtered commit log,
so a cut through the documented path today would silently drop the curated notes and its Known issues section.
Worker-executable, owned by the foreman lane; this lane verifies rather than develops.

## Carried findings (inputs unchanged since the predecessor pass)

- Curated draft `docs/release/v0.2.0-notes.md` is stale relative to the tree: it fixes its census at
  `v0.1.0..d9953660` = 159 non-merge / feat=2, while the same range at this tip measures 210 / feat=3.
  Carried on `RELEASE-CONSENSUS-015` as audit event `1514`; no duplicate row filed.
- Repository-owned release tooling, inventoried (not exercised beyond the preflight): `scripts/release.sh`
  (five ordered fail-closed checks), `.github/workflows/release.yml` (tag-triggered `v*`, GoReleaser,
  `contents: write`), `.goreleaser.yaml` (`linux/darwin × amd64/arm64`, `CGO_ENABLED=0`, archives +
  `checksums.txt`), `docs/release.md` (cut procedure and rollback).
- Coworker contention preflight: checkout quiet. `ls -l /proc/*/cwd` filtered to the checkout returned only
  this pass's own transient shells (all gone on re-read); no `release.sh`/test/guard runner owned the tree.
  Newest wave manifest `consensus-foreman-2026-12-09-03-29-35.json` carries 0 workers (mtime
  2026-12-08T22:44 EST) and names no worktree, so no external writer was competing.

## Lane observation (not a product finding, not filed)

Scheduler `ticks` for `consensus-releng`: 2026-12-09 → 28 fires, `$1.60`, 24 commits; 2026-12-08 → 29 fires,
`$6.85`, 13 commits — against a configured `cooldown_s=86400`. This is a cadence observation on an
owner-configured lane; scheduler config is the owner's to change, so no worker row was filed and no existing
row was duplicated. Root cause of the fire rate **UNVERIFIED**.

## Worker dispatch

None. `WAVE_BUDGET` 2 unused: with no owner authorization and no passing candidate-bound battery nothing in
this verify-only lane's remit is dispatchable, and `RELEASE-CONSENSUS-015` belongs to the foreman lane.
Configured seat would have been `gpt-6.1-terra` / `openai-codex`; no worker ran.

## Mutation order

1. Read-only evidence collection at the fetched tip; repository preflight dry-run from the detached worktree
   above (5/5, exit 0). No tag, no release, no build, no notes edit.
2. This artifact committed as the **evidence carrier** (artifact staged by explicit path, board left dirty).
3. Board carrier: single in-place refresh of `RELEASE-CONSENSUS-014` — status stays `blocked`, candidate
   rebind to `e3c3c1ce`, appended dated note. No new row, no duplicate cut row.
4. Push both carriers; read back the pushed refs and the row from the remote committed tree.
5. Durable ledger record `"/releases/consensus/consensus-releng-2026-12-09-15-02-57-pass1"`, domain `event`,
   namespace `consensus`, attributes mirroring the family's richest sibling (`project`, `lane`, `tick`,
   `decision`, `candidate`, `board_carrier`) — **PLANNED at drafting time**, minted only after the carriers
   land and read back. Then delivery to `telegram:-1003310984808:118900` (resolved live from the scheduler
   API row, not from memory).

Scheduler row `namespace_id` reads `releases`; the lane's established decision family lives in namespace
`consensus` (all keys `"/releases/consensus/<tick>-pass1"`, newest in `consensus`; the `releases` bucket holds
only older mirrors up to `10-53-13`). This record follows the established family and names the divergence.

## Rule-fired summary

- Cheap-idle: digest NOT identical (tip moved +5; row set identical) → bounded re-verification ran.
- Bookkeeping/docs-class advance `1163a8a3..e3c3c1ce`: shipped-product delta 0 (single runbook Markdown,
  `go:embed` inventory proving nothing under `docs/` ships) → carried, not re-censused as product movement;
  fresh census taken anyway (210 / feat 3 / fix 33).
- CI truth per-SHA: run `48330718744` on `e3c3c1cebfa39556bee02df908e452c243537938`, 11 success / 2 skipped /
  0 failed. Never "latest run on main".
- Authorization, lane authority and readiness kept separate: four named decision gates hold the cut while the
  mechanical preflight passes, so the record cannot be read as "waiting on permission" alone or as a red gate.
- Verdict read as structured values (`.passed`, `.pass_class`, `.commit`) and labelled BOUND-VIA-ANCESTOR
  with its measured 3-path delta, never as exact-candidate evidence.
- Notes staleness and the unconsumed-notes publish path carried as the existing row's inputs; no duplicate
  row, no relaxed criterion.
- No tag created or moved, no empty carrier, no worker, no re-dispatch.
