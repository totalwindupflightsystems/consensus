# consensus releng satellite — tick `consensus-releng-2026-12-09-22-41-22`

Lane: `consensus-releng` (verify-only release satellite). Measured by tick
`consensus-releng-2026-12-09-22-41-22` at 2026-12-09T22:46Z–22:55Z.
Product checkout: `/home/kara/totalwindupflightsystems/consensus` (canonical git root; the lane stand-in
`/home/kara/.hermes/stand-in/releng-lane/consensus` carries only a `.coding-hermes/board` symlink into that
checkout, is not a Git root, and is a carrier hint only).
Release-authority remote: `totalwindupflightsystems/consensus` (derived from `git remote get-url origin`,
not from the folder name). Default branch `main` (`git ls-remote --symref origin HEAD` → `refs/heads/main`).

Board reads this pass were taken from the FETCHED tree (`git show origin/main:.coding-hermes/board/…`),
not the working file: the canonical checkout HEAD is `50d12626`, behind `origin/main` by seven commits,
and a verify-only pass must not fast-forward a shared checkout to inspect it.

## Decision

**NO CUT — carried, bounded pass.** No tag was created or moved, no Release object was created or edited,
no artifact was built, no release-notes file was edited, no worker was dispatched, `WAVE_BUDGET` unused.
`v0.2.0` exists neither locally nor on the forge — re-proved live this pass at the exact tip. The cut is
held by the same four decision gates (owner authorization, a passing candidate-bound live battery, the
owner-gated tier-2 coverage ruling, notes-consumption wiring), **not** by a red mechanical preflight, which
printed 5/5 and exited 0 at the exact measured tip `aeaea239`.

## Cheap-idle gate

Previous fire that published a carrier: tick `consensus-releng-2026-12-09-21-28-46`, artifact
`docs/evidence/consensus-releng-2026-12-09-21-28-46-release.md` at evidence commit `aeaea239`, certified
candidate `f4eeb511`. An intervening fire, `consensus-releng-2026-12-09-22-27-15`, minted a ledger record
but **landed no carrier** (see Lineage below); that is carrier debt folded into this pass, not a fire this
pass re-decides.

This tick's digest (one whole-file board read from the fetched `origin/main` tree):

| digest attribute | value | vs previous fire |
|---|---|---|
| origin/main tip | `aeaea239f4e1c6def2ebba2af698119ef32350f0` | moved (+1: this lane's own carrier `aeaea239`) |
| pending rows | 24 | identical set |
| blocked rows | 2 (`RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014`) | identical |
| in-progress claims | 1 (`README-16`, `worker_status=pending`) | identical |
| newest `defer_review_by` | 2026-12-21 (not passed; today 2026-12-09) | identical |
| newest `events.jsonl` id | 1521 (1531 lines) | identical |

Digest NOT identical on the tip axis → the bounded sweep ran. The advance is bookkeeping-only: over the
certified candidate `f4eeb511a060ce2bade23357f765965cc8dbccf3..aeaea239` exactly four paths changed
(`.coding-hermes/board/tasks.jsonl`, three `docs/evidence/*-release.md`), and the product-path delta
excluding `.coding-hermes`, `releng`, `reports` and `docs/evidence` is **0 paths**. No re-census was owed by
delta; one was taken anyway because it is cheap, and it is stated below at the measured tip.

## Carried and fresh measurements

| measurement | value | basis |
|---|---|---|
| candidate / certified product SHA | `f4eeb511a060ce2bade23357f765965cc8dbccf3` | predecessor render 2026-12-09T18:15Z; product delta 0 to this tip |
| census `v0.1.0..aeaea239` (fresh this pass) | 225 non-merge, feat=3, fix=33, 0 breaking subjects/footers; `sum_check=225==225` | `scripts/conventional-commit-census.py` |
| prefix census of that range | board 89 / chore 41 / docs 32 / fix 33 / evidence 8 / test 7 / ops 7 / feat 3 / style 1 / shim 1 / audit 1 / wip 1 / non-conventional 1 | same helper |
| proposed bump if authorized | minor → `v0.2.0` (mechanical `bump_rule` only, not a decision) | 3 feat, 33 fix, 0 breaking |
| `VERSION` | `0.2.0`; newest numeric CHANGELOG heading `[0.2.0]` | driver gate 3 |
| prior live battery | `b47b7d71`, 7 pass / 4 fail, 3-path product delta to this tip | candidate-adjacent negative evidence, not a passing gate |
| tier-2 verdict | `.gitreins/history/2026-12-08/3232417f/verdict.json`: `passed=true`, `pass_class=judged`, `tier2_skipped=false`, graded commit `8ef869c1` | on-disk history read this pass; ancestor of tip, product delta 3 paths → BOUND-VIA-ANCESTOR, not exact-candidate |
| QA battery (own scope, own SHA) | `qa-20261209T174252Z`, tested_sha `f5bafb4e`, 22 cells, product_defects=0, harness rows `QA-CONSENSUS-055` + `QA-CONSENSUS-27-R2` | inherited from audit event 1520 (`consensus-qa-2026-12-09-17-08-27`); harness findings, not a product verdict at the candidate |
| curated notes draft | `docs/release/v0.2.0-notes.md` present, 6490 bytes, last touched 2026-12-08 01:17 | existence check at the tip tree |

## Mechanical gate state at the measured tip `aeaea239` (fresh this pass)

Executed the repository's own preflight driver (`scripts/release.sh`, five ordered fail-closed checks) in
its documented `--dry-run` mode from an isolated detached worktree at the exact tip
(`/home/kara/.hermes/cache/scratch/releng-wt-2241`), clean before the run.

| # | gate | receipt printed by the driver |
|---|---|---|
| 1 | tree clean | `OK  [1/5] clean tree` |
| 2 | remote parity 0/0 | `OK  [2/5] remote parity 0/0 (HEAD == origin/main at aeaea239f4e1)` |
| 3 | `VERSION` == newest numeric CHANGELOG heading | `OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])` |
| 4 | CI green on the exact HEAD SHA | `OK  [4/5] CI green on HEAD (run 48410938236 succeeded for aeaea239f4e1)` |
| 5 | tag collision (local and origin) | `OK  [5/5] tag v0.2.0 is free (no local or origin tag)` |

Closing line: `Preflight passed for totalwindupflightsystems/consensus @ aeaea239f4e1 — release v0.2.0 is
ready to cut.` The driver's own terminal line reads `Dry run: no tag was created and nothing was pushed.`
Wrapper-captured exit status: `RC=0`. Nothing left the box.

Exact-SHA CI (per-SHA, never "latest run on main"): `repos/totalwindupflightsystems/consensus/commits/aeaea239…/check-runs`
→ 13 check-runs: **11 success, 2 skipped** (`E2E (Real LLM)`, `GitReins Evaluator (Tier 2)`), **0 failed**.
Workflow run `48410938236` (`CI`, event `push`, `completed/success`, run_number 1341) on that exact SHA.

## Holds on the cut (all four re-measured unchanged this pass)

| gate | state at `aeaea239` | evidence |
|---|---|---|
| (a) owner authorization for a v0.2.0 cut | **ABSENT** | whole-file `events.jsonl` census (1531 lines, newest id 1521): exactly one owner-class event, id **1311** (`2026-11-29`, `RELEASE-CONSENSUS-3`, authorizing the v0.1.0 cut only). Nothing in 1500..1521 authorizes a v0.2.0 cut; this tick carries no owner word. |
| (b) passing candidate-bound live battery | **ABSENT** | `SCN-CONSENSUS-037/038/039/040` all `pending`, `updated_at` untouched since `2026-12-09T03:43Z`; all four wave worktrees (`/home/kara/worktrees/consensus-SCN-CONSENSUS-03x`) sit at base `1fede6b0`, clean, **0 commits ahead**, no owning process (`/proc/*/cwd` and `pgrep` both empty for them). |
| (c) tier-2 coverage ruling | **OPEN, owner-gated** | owning row `RELEASE-CONSENSUS-012` is `blocked` (owner policy ruling, `updated_at` 2026-12-09T14:23Z). No cut claim of a green tier-2 leg may be made while it is open; the verdict above is BOUND-VIA-ANCESTOR only. |
| (d) notes-consumption wiring | **OPEN** | `RELEASE-CONSENSUS-015` pending. Grep this pass over the four publish surfaces — `.goreleaser.yaml`, `.github/workflows/release.yml`, `scripts/release.sh`, `docs/release.md` — for `v0.2.0-notes`, `release/v0.2.0`, `notes-file`: **0 hits** (rc 1). A cut through the documented path would drop the curated notes and their Known issues section. |

Fresh Known-issues material for the curated notes (filed by the QA lane this window, no duplicate row
opened by this pass): `QA-CONSENSUS-055` (P2, docker cells ungradeable on `bunker-mvp`) and
`QA-CONSENSUS-27-R2` (P3 recur, collect never escalates destroy).

## Release surface (live re-derivation, not quoted from the cut record)

| layer | reading |
|---|---|
| forge Releases | exactly one — `consensus v0.1.0`, tag `v0.1.0`, `Latest`, published `2026-12-01T20:10:52Z` |
| remote tags | `v0.1.0` annotated, peeling `9541a9ff` → commit `01487c24` |
| local tags | `v0.1.0` only |
| `refs/tags/v0.2.0` | absent locally (`git rev-parse -q --verify` non-zero) and on origin (driver gate 5) |

## Contention and write-side preflight

`scripts/contention-census.sh` on the product root: the only cwd owners are this pass's own shell PIDs
(self-excluded census; parent/child of the probe). No guard, test binary, build or judge owns the checkout.
The newest wave manifest (`.coding-hermes/waves/consensus-foreman-2026-12-09-03-29-35.json`, mtime
2026-12-08 22:44) names four SCN worktrees outside the checkout, each proven idle above. The releng
worktrees `consensus-wt-releng-1032/1124/1124-pre/1300` are prior passes' carriers (20–23 commits ahead of
`1fede6b0` = board/evidence carriers), have no owning process, and are not live workers. Ambient load on the
host is a Go test battery in `/home/kara/worktrees/scheduler-deferwake-safe-subset-20261209` — a different
repository; named, not a contention owner.

## Lineage

- Fire ordinal: this is a **reconciliation fire** in a hot window, not a first pass. The family is
  `/releases/consensus/<tick>-pass1` in namespace `consensus` (newest shape); older fires used
  `/releng/ticks/<tick>/pass-01`. The immediately preceding fire,
  `consensus-releng-2026-12-09-22-27-15`, minted `/releases/consensus/consensus-releng-2026-12-09-22-27-15-pass1`
  (decision `NO_CUT`, tip `aeaea239`, CI run `48410938236`, product delta 0) and then **stopped before
  delivery**: no artifact commit, no board note, no event, `Delivery pending` in its own record. The prior
  fire to publish a carrier is `21-28-46` (`aeaea239`). This pass re-derives every reading it needs live
  rather than quoting that record, and records the carrier debt here so the next fire does not read the
  key as a landed pass.
- The lane is firing far above its configured cadence (seven fires in the 15:44Z–22:41Z window against a
  86400 s cooldown). That is recorded as **owner-configuration context**, not filed as worker work and not
  acted on from this pass.

## Mutations of this pass, in order

1. This evidence artifact committed and **pushed** from the isolated worktree at the tip.
2. `RELEASE-CONSENSUS-014` refreshed in place: status stays `blocked`, `blocked_reason` rewritten with this
   pass's measurements rebound to `aeaea239`, `foreman_note` appended (append-only; the earlier passes'
   blocks are preserved at the head).
3. One `audit` event appended on `RELEASE-CONSENSUS-014` carrying this artifact's path and sha256.
4. Board carrier committed and pushed; row and artifact read back **from `origin/main`**.
5. One DuckBrain ledger record minted under `/releases/consensus/consensus-releng-2026-12-09-22-41-22-pass1`
   after the carriers land, then read back.
6. Delivery of the decision + evidence table to the `consensus-releng` thread.

No row was created, no duplicate cut row filed, no reviewer-visible status was promoted, no tag or Release
was created.
