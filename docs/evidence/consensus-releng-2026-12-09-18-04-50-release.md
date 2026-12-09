# consensus releng satellite — tick `consensus-releng-2026-12-09-18-04-50`

Lane: `consensus-releng` (verify-only release satellite). Measured by tick
`consensus-releng-2026-12-09-18-04-50` at 2026-12-09T18:15Z.
Product checkout: `/home/kara/totalwindupflightsystems/consensus` (canonical git root; the lane stand-in
`/home/kara/.hermes/stand-in/releng-lane/consensus` carries only `.coding-hermes/board`; it is not a Git root
and is a carrier hint only).
Release-authority remote: `totalwindupflightsystems/consensus` (derived from `git remote get-url origin`,
not from the folder name). Default branch `main`.

## Decision

**NO CUT.** No tag was created or moved, no Release object was created or edited, no artifact was built,
no worker was dispatched, no release-notes file was edited. `v0.2.0` exists neither locally nor on the forge.
The cut stays held by the same four decision gates — owner authorization, a passing candidate-bound live
battery, the owner-gated tier-2 coverage ruling, and notes-consumption wiring — **not** by a red mechanical
preflight, which passed 5/5 on the exact measured tip.

## Cheap-idle gate

Last LEDGER fire: tick `consensus-releng-2026-12-09-16-52-24` (two records under one key; the newer one
supersedes an unverified deferred count). It landed **no carrier** — its digest cited tip `f5bafb4e`,
22 pending, 2 blocked, `README-16` in progress, newest `defer_review_by` 2026-12-21.
Last CARRIER fire: tick `consensus-releng-2026-12-09-15-44-18`, artifact
`docs/evidence/consensus-releng-2026-12-09-15-44-18-release.md` at evidence commit `54e90ce6`, board carrier
`f5bafb4e`, candidate `9d7112e5`.

This tick's digest (one whole-file board read from the fetched `origin/main` tree):

| digest attribute | value | vs previous fire |
|---|---|---|
| origin/main tip | `f4eeb511a060ce2bade23357f765965cc8dbccf3` | moved (+3 commits since the 16-52 fire) |
| pending rows | 24 | +2 (two new QA harness rows) |
| blocked rows | 2 (`RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014`) | identical |
| in-progress claims | `README-16` | identical |
| newest `defer_review_by` | 2026-12-21 (not passed; today 2026-12-09) | identical |
| newest events.jsonl id | 1521 (1531 lines) | +4 |

The digest is NOT identical (tip and row set both moved) and no `defer_review_by` date has passed, so the
full bounded re-verification ran. This tick id appears in no carrier commit (`git log --grep` over
`origin/main`) and in no DuckBrain key under `/releases/consensus`, so this is the first fire of this tick.

Movement `f5bafb4e..f4eeb511` (3 commits, none from this lane):

| commit | subject | class |
|---|---|---|
| `fa1ed20a` | `ops: record consensus sidecar state and worktree cleanup` | ops evidence |
| `50d12626` | `board(qa): file 2 harness rows from consensus-qa-2026-12-09-17-08-27` | board + QA findings |
| `f4eeb511` | `board(ops): re-measure OPS-CONSENSUS-2 sidecar drift at 50d12626` | board + ops evidence |

Product-path delta `f5bafb4e..f4eeb511` (excl. `.coding-hermes`, `releng`, `reports`): **0 paths**.
The same probe over the wider window `9d7112e5..f4eeb511` (excl. board, releng, reports, docs/evidence) is
also **0 paths**, so the completed SHA-bound measurements are carried, not re-derived. A fresh census and a
fresh preflight were taken anyway so the record quotes current numbers instead of stale ones.

## Census (`v0.1.0..f4eeb511`, skill script `conventional-commit-census.py`)

```
range=v0.1.0..f4eeb511a060ce2bade23357f765965cc8dbccf3
non_merge_total=220
  feat=3  fix=33  chore=41  docs=28  test=7  style=1
  other_conventional=106  non_conventional=1
  recognized_conventional=113   sum_check=220 (must equal 220)
  unrecognized_types: board=88, evidence=8, ops=7, wip=1, shim=1, audit=1
breaking_subjects=0  breaking_footers=0
bump_rule=minor
```

Proposed bump if a cut were authorized: **minor → v0.2.0** (feat=3, fix=33, zero breaking subjects or
footers). The +3 over the predecessor carrier's 217 is entirely bookkeeping (board 85→88, docs 27→28,
ops 6→7). No shipped behaviour entered the range; the mechanical `bump_rule=minor` is not itself a semver
decision, and a major/breaking cut would require explicit owner confirmation regardless.

## Mechanical gate state at tip `f4eeb511` (repository preflight, dry-run)

Executed the repository's own preflight (`scripts/release.sh` in its no-tag, no-push mode) from an isolated
worktree at the exact tip, on scratch branch `releng-probe-20261209-1804`, path
`/home/kara/wt-consensus-releng-1804`, HEAD `f4eeb511`, `git status --porcelain` empty.

| # | gate | receipt printed by the driver |
|---|---|---|
| 1 | tree clean | `OK  [1/5] clean tree` |
| 2 | remote parity 0/0 | `OK  [2/5] remote parity 0/0 (HEAD == origin/main at f4eeb511a060)` |
| 3 | `VERSION` == newest numeric CHANGELOG heading | `OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])` |
| 4 | CI green on exact HEAD SHA | `OK  [4/5] CI green on HEAD (run 48368264325 succeeded for f4eeb511a060)` |
| 5 | tag collision | `OK  [5/5] tag v0.2.0 is free (no local or origin tag)` |

Final line `Preflight passed for totalwindupflightsystems/consensus @ f4eeb511a060 — release v0.2.0 is ready
to cut.`; captured exit status (`${PIPESTATUS[0]}`) **0**. The driver's own closing line confirms
`Dry run: no tag was created and nothing was pushed.` The worktree was verified clean after the run.

Independent receipts, per-SHA (never "latest run on main"):

- Actions run `48368264325` — workflow `CI`, conclusion `success`, `run_attempt` 1, event `push`, createdAt
  `2026-12-09T17:59:02Z`, `head_sha = f4eeb511a060ce2bade23357f765965cc8dbccf3`.
- Check-run census on that exact SHA: **13 total — 11 success, 2 skipped, 0 failed** (the two skips are the
  standing `E2E (Real LLM)` and `GitReins Evaluator (Tier 2)` jobs).
- Forge Release objects: exactly one — `v0.1.0`, non-draft, non-prerelease, published `2026-12-01T20:10:52Z`,
  assets `checksums.txt` + four `consensus_0.1.0_*.tar.gz` archives.
- Remote tags: `v0.1.0` only (annotated object `9541a9ff`, peels `01487c24`). No `v0.2.0` ref on the forge,
  none locally.

Mechanically the driver would proceed. The gates below are not expressible in `scripts/release.sh`.

## Holding gates (each re-measured this pass)

**(a) No owner authorization for a v0.2.0 cut.** Whole-file actor census of `events.jsonl` at the tip
(1531 lines) returns exactly one owner-class event: id `1311`, actor `owner-rulings-apply`, scoped to
`RELEASE-CONSENSUS-3` (the v0.1.0 cut). Newest event is `1521` (consensus-ops, OPS-CONSENSUS-2); nothing in
`1500..1521` authorizes a v0.2.0 cut. The triggering thread carries no owner word.

**(b) Candidate-bound live battery UNMET.** `SCN-CONSENSUS-037` (s2 read_file edit+glob legs), `-038`
(s5 containment escape), `-039` (s9 compaction, empty `summary_text`) and `-040` (s15 task-completion edits)
are all still `pending` with `updated_at` unchanged since the `2026-12-09T03:43Z` harvest. All four wave
worktrees (`/home/kara/worktrees/consensus-SCN-CONSENSUS-037..040`) sit at base `1fede6b0`, clean, zero
commits ahead — no resolution work is in flight. The newest candidate-adjacent live battery remains the
2026-12-08 `b47b7d71` run at 7 pass / 4 fail (`docs/evidence/scn-hardening-2026-12-08-openrouter-failover-run.md`);
its product-path delta to this tip re-measures as the same 3 paths (`docs/runbooks/README.md`,
`docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`), so it is candidate-adjacent
negative evidence, not a passing gate.

**(c) Tier-2 gate is MIXED and owned by `RELEASE-CONSENSUS-012` (blocked, owner-gated).** Newest GitReins
history directory is `.gitreins/history/2026-12-08/3232417f`: `passed=true`, `pass_class=judged`,
`tier2_skipped=false`, graded commit `8ef869c1`. `git merge-base --is-ancestor 8ef869c1 f4eeb511` succeeds
(rc 0) and the product-path delta across the pair is the same 3 paths, so the verdict is
**BOUND-VIA-ANCESTOR, never exact-candidate**. Store note: this checkout has **no `refs/gitreins/history`
ref** (`git for-each-ref refs/gitreins/history` is empty), so the on-disk `.gitreins/history` tree
(88 directories) is the only store; the 12-08 verdict was read from it directly. No newer verdict exists.

**(d) `RELEASE-CONSENSUS-015` — publish path does not consume the curated notes draft.** Re-proved by direct
grep at this tip: `v0.2.0-notes` appears **0 times** in `.goreleaser.yaml`, `.github/workflows/release.yml`,
`scripts/release.sh` and `docs/release.md`, while `docs/release/v0.2.0-notes.md` exists (6490 bytes, last
touched `70150d95`, 2026-12-08). The publish path still builds the body from a prefix-filtered commit log, so
a cut through the documented path today would silently drop the curated notes and their Known issues section.
Worker-executable, owned by the foreman lane; this lane verifies rather than develops.

## Fresh material for the notes' Known issues section (new this window)

The two rows filed by `50d12626` (events `1518`-`1520`, created `2026-12-09T17:51:13Z`) are new since the
predecessor pass and belong in the curated draft's Known issues section once a cut is authorized:

| row | sev | finding |
|---|---|---|
| `QA-CONSENSUS-055` | P2 | docker-backed battery cells are ungradeable on bunker-mvp (rootless dockerd cannot create cgroup scopes), so `docker_build` and `ci-pass` grade FAIL and `ci-act` UNVERIFIED while native `go test ./...` is green |
| `QA-CONSENSUS-27-R2` | P3 (recur) | `collect` abandons a finished battery agent: destroy is retried 3x but never escalated to `--force`, so a leftover agent-owned notty sshd holds the slot to TTL |

Both are harness-toolchain findings, not product drift; `QA-CONSENSUS-055` also corroborates the standing
classification that a battery cell FAIL can be a toolchain artifact rather than a candidate defect. No new
row was filed by this lane for either.

## Carried findings (inputs unchanged since the predecessor pass)

- Curated draft `docs/release/v0.2.0-notes.md` is stale relative to the tree: it fixes its census at
  `v0.1.0..d9953660` = 159 non-merge / feat=2, while the same range at this tip measures 220 / feat=3.
  Carried on `RELEASE-CONSENSUS-015` as audit event `1514`; no duplicate row filed.
- Repository-owned release tooling, inventoried (not exercised beyond the preflight): `scripts/release.sh`
  (five ordered fail-closed checks), `.github/workflows/release.yml` (tag-triggered `v*`, GoReleaser,
  `contents: write`), `.goreleaser.yaml` (`linux/darwin × amd64/arm64`, `CGO_ENABLED=0`, archives +
  `checksums.txt`), `docs/release.md` (cut procedure and rollback).
- Coworker contention preflight (`contention-census.sh`): checkout quiet. Only this pass's own shells held
  the checkout cwd; no release/test/guard runner matched. Newest wave manifest
  `consensus-foreman-2026-12-09-03-29-35.json` names no worktree (mtime 2026-12-08T22:44 EST).
- Canonical checkout state: `main...origin/main [behind 1]`, left-right count `1 0`, no local-ahead
  commits, no untracked residue. Nothing of this lane's was pushed or discarded from it; all writes for
  this pass are made in the isolated worktree and published as a fast-forward.

## Lane observation (not a product finding, not filed)

Scheduler `ticks` for `consensus-releng` keep firing far above the configured `cooldown_s=86400` (this is
the fourth fire in the 15:44Z→18:05Z window alone). The `ticks.commits`/`files_changed` counters for those
fires read 0 while their carriers landed, so tick accounting under-reports lane work. Scheduler surface,
owner-configured; no product row filed and no existing row duplicated. Root cause **UNVERIFIED**.

## Worker dispatch

None. `WAVE_BUDGET` 2 unused: with no owner authorization and no passing candidate-bound battery nothing in
this verify-only lane's remit is dispatchable, and `RELEASE-CONSENSUS-015` belongs to the foreman lane.
Configured seat would have been `gpt-6.1-terra` / `openai-codex`; no worker ran.

## Mutation order

1. Read-only evidence collection at the fetched tip; repository preflight in no-tag/no-push mode from the
   isolated worktree above (5/5, exit 0). No tag, no release, no build, no notes edit.
2. This artifact committed as the **evidence carrier** (artifact staged by explicit path, board left dirty).
3. Board carrier: single in-place refresh of `RELEASE-CONSENSUS-014` — status stays `blocked`, candidate
   rebound to `f4eeb511`, `blocked_reason` replaced with this pass's measurements, dated note appended;
   the writer's own audit event follows. No new row, no duplicate cut row.
4. Push both carriers; read back the pushed refs and the row from the remote committed tree.
5. Durable ledger record `"/releases/consensus/consensus-releng-2026-12-09-18-04-50-pass1"`, domain `event`,
   namespace `consensus`, attributes mirroring the family's richest sibling (`project`, `lane`, `tick`,
   `decision`, `candidate`, `board_carrier`) — **planned at drafting time**, minted only after the carriers
   land and read back. Then delivery to the lane's `deliver` target as resolved live from the scheduler
   API row `consensus-releng` (`telegram:...:118900`), not from memory.

Scheduler row `namespace_id` reads `releases`; the lane's established decision family lives in namespace
`consensus` (keys `/releases/consensus/<tick>-pass1`). This record follows the established family and names
the divergence.

## Rule-fired summary

- Cheap-idle: digest NOT identical (tip +3 commits, +2 pending rows) → bounded re-verification ran; no
  `defer_review_by` date passed.
- Bookkeeping-only advance `f5bafb4e..f4eeb511` (and `9d7112e5..f4eeb511`): shipped-product delta 0 →
  measurements carried; fresh census (220 / feat 3 / fix 33, sum-verified) and fresh preflight taken anyway.
- CI truth per-SHA: run `48368264325` on `f4eeb511a060ce2bade23357f765965cc8dbccf3`, attempt 1,
  11 success / 2 skipped / 0 failed. Never "latest run on main".
- Authorization, lane authority and readiness kept separate: four named decision gates hold the cut while the
  mechanical preflight passes, so the record cannot be read as "waiting on permission" alone or as a red gate.
- Verdict read as structured values (`.passed`, `.pass_class`, `.commit`, `.tier2_skipped`) from the only
  store that holds it (disk; the history ref is absent) and labelled BOUND-VIA-ANCESTOR with its measured
  3-path delta, never as exact-candidate evidence.
- Notes staleness and the unconsumed-notes publish path carried as the existing row's inputs; the two new
  harness rows are named as fresh Known-issues material instead of opening duplicate rows.
- No tag created or moved, no empty carrier, no worker, no re-dispatch.
