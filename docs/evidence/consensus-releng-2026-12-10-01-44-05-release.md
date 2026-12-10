# consensus release readiness — tick consensus-releng-2026-12-10-01-44-05

Measured by tick `consensus-releng-2026-12-10-01-44-05` (2026-12-10T01:44Z; lane clock
`date -u`, host zone -05:00 reads 2026-12-09T20:44Z-equivalent).

- **Decision: NO CUT.** No tag created, no tag moved, no GitHub Release object created or
  edited, no artifact built, no release-notes file edited, no worker dispatched
  (WAVE_BUDGET 2 unused — both remaining blocking gates are owner-side).
- **Repo:** `totalwindupflightsystems/consensus` (derived from `git remote -v`, not the
  folder name). Default branch `main`.
- **Candidate (frozen):** `97a8899b351dcc8d98751370e15efdc9045e9259`.
- **Prior published digest:** `1f5752e1` (tick `consensus-releng-2026-12-10-01-26-05`).
- **Mode:** verify-only readiness pass (bounded carry sweep). This lane verifies; it does
  not develop.

## 1. Cheap-idle gate (digest comparison)

`scripts/cheap-idle-digest.py . 1f5752e1 97a8899b` → `CLASS=CARRIER-ONLY`.

| axis | prior (1f5752e1) | tip (97a8899b) | verdict |
|---|---|---|---|
| tip SHA | 1f5752e1 | 97a8899b | **CHANGED** (2 commits) |
| commits in range | — | `64407739` docs(releng) evidence, `97a8899b` board(releng) refresh | bookkeeping |
| product paths | — | 0 | unchanged |
| rows parsed | 610 | 610 | identical |
| pending / blocked / in-progress | 24 / 2 / README-16 | 24 / 2 / README-16 | identical |
| newest pending `defer_review_by` | 2026-12-21 | 2026-12-21 | not passed today (2026-12-10) |
| newest numeric event id | 1527 | 1527 | unchanged |

Raw changed paths over the range: `.coding-hermes/board/events.jsonl`,
`.coding-hermes/board/tasks.jsonl`, `docs/evidence/consensus-releng-2026-12-10-01-26-05-release.md`
— i.e. the predecessor fire's own two carriers. The advance is a self-authored carrier
advance, so it is a CHANGED tip; the bounded carry sweep ran (preflight + exact-SHA CI +
row refresh) rather than a full re-census. A fresh census was taken anyway (§5).

## 2. Contention census (before any expensive probe)

`scripts/contention-census.sh <repo> .coding-hermes/waves`:
- cwd owners inside the checkout: only this pass's own shell PIDs (65552, 65585-65590,
  `/proc/self`). No guard, test binary or build owns the checkout.
- runner matches naming the checkout: none.
- newest wave manifest: `.coding-hermes/waves/consensus-foreman-2026-12-09-03-29-35.json`,
  file mtime `2026-12-08 22:44:48` (AGE read from mtime, not the tick id in the filename),
  `base_sha` 1fede6b0, `status` prepared, names four worktrees.
- Wave worktrees re-verified this pass (no battery-resolution work in flight):
  `consensus-SCN-CONSENSUS-037..040` each at `1fede6b0`, `git status --porcelain` empty,
  `rev-list --count 1fede6b0..HEAD` = 0.

## 3. Mechanical preflight — repository's own driver, at the exact candidate

Ran `scripts/release.sh` in dry-run mode (`--dry-run`) from an isolated detached worktree
at `97a8899b` (`/home/kara/.hermes/cache/scratch/releng-wt-0144`, clean). Exit status
captured before any pipe: **EXIT=0**.

```
OK  [1/5] clean tree
OK  [2/5] remote parity 0/0 (HEAD == origin/main at 97a8899b351d)
OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])
OK  [4/5] CI green on HEAD (run 48449952553 succeeded for 97a8899b351d)
OK  [5/5] tag v0.2.0 is free (no local or origin tag)
Preflight passed for totalwindupflightsystems/consensus @ 97a8899b351d — release v0.2.0 is ready to cut.
Dry run: no tag was created and nothing was pushed.
```

5/5 gates. The driver's own closing line confirms no tag was created and nothing left the
box. (The driver fetches `origin main` as part of gate 2 — a shared-tracking-ref update, not
a publication.)

## 4. CI truth — per-SHA, not the latest run on main

- `ci.yml` success run on the exact candidate: **48449952553** (cited by gate 4 above).
- Check-run census on `97a8899b351dcc8d98751370e15efdc9045e9259`: **13 total = 11 success /
  2 skipped / 0 failed**. Skipped (standing gaps, unchanged): `GitReins Evaluator (Tier 2)`,
  `E2E (Real LLM)`.
- Forge release surface: exactly **one** Release — `v0.1.0`, `isDraft=false`,
  `isPrerelease=false`, published `2026-12-01T20:10:52Z`.
- Remote tags: `v0.1.0` only (annotated object `9541a9ff`, peels to `01487c24`); local
  `v0.1.0` is the same annotated object. `v0.2.0` is free locally and on origin.

## 5. Semver census since the last release

`scripts/conventional-commit-census.py . v0.1.0 97a8899b`:

```
non_merge_total=237      sum_check=237 (must equal 237)
  feat=3   fix=33   chore=41   docs=38   test=7   style=1
  other_conventional=113 (board=95, evidence=8, ops=7, wip=1, shim=1, audit=1)
  non_conventional=1     (c3c0eca1, board-only ops tick subject)
breaking_subjects=0 []    breaking_footers=0 []
bump_rule=minor
```

**Proposed bump: minor → v0.2.0** — unchanged. The +2 against the predecessor's 235 is the
predecessor fire's own two carriers. Judged by changed paths in both directions: every
`feat`/`fix` in this range predates the predecessor's certified candidate, and the
`97a8899b` tip carries zero product-path change, so no new product behaviour enters the
range. `bump_rule` is the helper's mechanical default; the semver conclusion here is
"carry the previously established minor" and no cut is authorized by it.

## 6. Holding gates (all re-measured live this pass, none changed)

**(a) Owner cut authorization for v0.2.0 — NOT ESTABLISHED.**
Whole-file owner-class actor census over `events.jsonl` at the tip (1537 lines) returns
exactly one owner-class event:

| id | actor | type | created_at | task |
|---|---|---|---|---|
| 1311 | owner-rulings-apply | task_updated | 2026-11-29T23:25:46Z | RELEASE-CONSENSUS-3 (the **v0.1.0** cut) |

Newest events are 1522-1527, all this lane's own `audit` events on
RELEASE-CONSENSUS-014; none authorizes a v0.2.0 cut, and this tick's trigger carries no
owner word.

**(b) A passing candidate-bound battery — NOT ESTABLISHED.**
`SCN-CONSENSUS-037..040` are all `pending` with `updated_at` unchanged since the
2026-12-09T03:43:3xZ foreman harvest; all four resolution worktrees stand clean at base
`1fede6b0` with zero commits ahead (§2), so no resolution is in flight. The newest
candidate-adjacent live battery remains the 2026-12-08 run at `b47b7d71`, 7 pass / 4 fail,
whose product-path delta to this tip is 3 paths (measured in prior passes; carried here as
input-identical — the intervening range touches no product path). That is negative evidence
requiring resolution or explicit owner disposition, not a pass.

**(c) Tier-2 coverage — BOUND-VIA-ANCESTOR, not exact-candidate.**
On-disk verdict `.gitreins/history/2026-12-08/3232417f/verdict.json`:
`passed=true`, `pass_class=judged`, `commit=8ef869c1ceb20447299411f9cba4760d75ecdec5`,
`tier2_skipped=false`. Product-path delta `8ef869c1..97a8899b` (excluding `.coding-hermes`,
`.gitreins`, `docs/evidence`, `releng`, `reports`) is **3 paths**:
`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`,
`scripts/check-sidecar-liveness.sh`. Non-zero delta ⇒ ancestor-bound, not exact-candidate.
The coverage debt is owned by blocked **RELEASE-CONSENSUS-012**. (No `refs/gitreins/history`
ref exists in this clone — `git grep` against it fails with *unknown revision*; the on-disk
history directory was read instead, and this is reported as a measurement boundary, not as
absence of a verdict.)

**(d) Curated notes consumption — STILL NOT WIRED (RELEASE-CONSENSUS-015).**
`git grep -c 'v0.2.0-notes'` over the four publish surfaces at the tip
(`.goreleaser.yaml`, `.github/workflows/release.yml`, `scripts/release.sh`, `docs/release.md`)
returns **zero hits**. `.goreleaser.yaml`'s `changelog:` block generates the body from the
commit log excluding `^docs:`, `^chore:`, `^test:` — so the curated draft
`docs/release/v0.2.0-notes.md` (6490 bytes, mtime 2026-12-08) would not reach the published
body. Row RELEASE-CONSENSUS-015 remains `pending` (P3), `updated_at 2026-12-09T09:54:55Z`.

## 7. New measurement this pass — the lane's own admission cadence (mechanism, not vibes)

Prior passes recorded the fire rate as owner-config context without a mechanism. This pass
measured the mechanism in the scheduler's own tables
(`~/.hermes/coding-hermes/scheduler.db`), read-only:

- `projects` row: `consensus-releng`, `cooldown_s=86400`, `admission_mode=cooldown`,
  `enabled=1`.
- `ticks` rows for this project over the window starting 2026-12-09T00:00: **58 admissions**,
  every one carrying `cooldown_remaining_s` in the 85,200-86,300s band — i.e. the scheduler
  recorded that the 86,400s cooldown had **not** elapsed, and admitted the tick anyway.
- `admit_reason` distribution for those 58: **`early` = 49**, **`resume:board_wake` = 9**
  (most recent: `2026-12-09T20:44:05-05:00`, `resume:board_wake`,
  `cooldown_remaining_s=86131`).
- `cost_usd` is recorded as `0.0` on every one of those ticks — the spend is real but this
  column carries no telemetry for the lane (billing lands elsewhere), so tick-count is the
  only honest cost proxy here.
- Peer comparison, same window, same kind of row:
  `consensus-ops` 13 (86400s), `consensus-pm` 4 (86400s), `consensus-qa` 1 (43200s),
  `consensus-foreman` 7 (3600s, `tasks`). This lane runs 4.5x the ops lane and 15x the pm
  lane at an identical configured cooldown.

Two admission paths are permanently armed for this lane and both are self-feeding: (i) every
fire appends an `audit` event to RELEASE-CONSENSUS-014, which is exactly a board wake
(`resume:board_wake`), and (ii) the board never drops below 24 pending rows, so the
pending-work `early` path stays eligible. Net effect: a verify-only lane whose answer has
been NO CUT on every fire burns ~58 sessions/day against an 86400s cooldown.

**Deliberately NOT filed as a row on this board.** The defect lives in the scheduler
admission path, not in the consensus product; a consensus row would dispatch a worker at
code this repository does not contain, and the scheduler is Bane-owned config (no curator
patches). Reported to the delivery thread instead, with the table above as the receipt.

## 8. Fresh material for the curated notes' mandatory Known-issues section

Open findings measured at the tip (no new rows filed — these already exist and belong to
their owners):

| id | status | priority | subject |
|---|---|---|---|
| QA-CONSENSUS-055 | pending | P2 | docker-backed cells ungradeable on bunker-mvp |
| QA-CONSENSUS-27-R2 | pending | P3 | collect abandons a finished battery agent; destroy retried |
| QA-CONSENSUS-040/041/043/048/052/053/031/036/037/038 | pending | P3 | harness-cell defects (lint, ci-pass, docker-deploy, chaos-shutdown, ui-probe) |
| OPS-CONSENSUS-2 | pending | P2 | sidecar redeploy: live artifact bcf2338 stale vs main |
| OPS-CONSENSUS-3 | pending | P2 | no scheduled detector for deployed-sidecar liveness |
| RELEASE-CONSENSUS-012 | blocked | P3 | tier-2 coverage-ungraded leg (owner ruling) |
| README-16 | in_progress | P4 | README demo command fails at tip (0 tokens) |
| SCN-CONSENSUS-037..040 | pending | P2 | four live scenario failures from the 2026-12-08 battery |

## 9. Observations not filed

- **Scratch worktree accumulation (lane hygiene, not product).** This checkout's worktree
  list carries ~20 detached scratch worktrees from earlier releng and foreman fires
  (`releng-wt-*`, `consensus-wt-releng-*`, `consensus-releng-*` under
  `~/.hermes/cache/scratch/`). A verify-only pass must not reap worktrees that another
  lane's manifest may still name, and `worktree-hygiene` (cron `9a718ab9e0d4`) owns reaping;
  the count is recorded here so the trend is visible.
- **Local `main` is behind origin** in the canonical checkout (local HEAD `50d12626`,
  `origin/main` `97a8899b`); no local-ahead commits this pass, so nothing of this lane's is
  stranded. All writes below happen in an isolated worktree at the fetched tip.

## 10. Mutation order actually performed (disclosed)

1. Read-only measurements above (no writes) — census, contentions, preflight, CI, forge,
   scheduler tables.
2. Commit this artifact from an isolated worktree at `97a8899b`; push to `main`; read back
   from the remote committed tree.
3. Refresh RELEASE-CONSENSUS-014 in place (`candidate` rebind + appended note) in a second
   carrier; push; read back the remote row.
4. Mint the DuckBrain ledger record under `/releases/consensus/...` with the carrier SHAs
   and this artifact's sha256; read back.
5. Deliver to the lane thread.

Nothing in steps 2-5 creates a tag, a Release object, an artifact build, or a worker.

## 11. Rule-fired lines

- *"a self-authored carrier advance is a CHANGED tip"* — bounded carry sweep ran rather than
  an early exit.
- *"CI truth is per-SHA, never the latest run on main"* — run 48449952553 bound to
  `97a8899b351d...`, all 13 check-runs enumerated.
- *"a count that MOVES between passes carries its measurement basis"* — census +2 reconciled
  as the predecessor's own two carriers.
- *"an empty candidate verdict does not establish absence"* — the missing
  `refs/gitreins/history` ref is reported as a measurement boundary; the on-disk verdict
  `3232417f` was read directly.
- *"report incomplete work as unfinished"* — this artifact, its carrier push, the row
  refresh, the ledger record and the delivery are planned writes until each readback lands;
  see §10 for the order and the row note for the landed SHAs.
