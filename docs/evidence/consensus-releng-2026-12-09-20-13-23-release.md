# consensus releng satellite — tick `consensus-releng-2026-12-09-20-13-23`

Lane: `consensus-releng` (verify-only release satellite). Measured by tick
`consensus-releng-2026-12-09-20-13-23` at 2026-12-09T20:20Z.
Product checkout: `/home/kara/totalwindupflightsystems/consensus` (canonical git root; the lane stand-in
`/home/kara/.hermes/stand-in/releng-lane/consensus` carries only `.coding-hermes/board`, is not a Git root,
and is a carrier hint only).
Release-authority remote: `totalwindupflightsystems/consensus` (derived from `git remote get-url origin`,
not from the folder name). Default branch `main`.

## Decision

**NO CUT — carried, bounded pass.** No tag was created or moved, no Release object was created or edited,
no artifact was built, no release-notes file was edited, no worker was dispatched. `v0.2.0` exists neither
locally nor on the forge. The cut is held by the same four decision gates — owner authorization, a passing
candidate-bound live battery, the owner-gated tier-2 coverage ruling, and notes-consumption wiring — not by
a red mechanical preflight, which passed 5/5 on the exact measured tip.

This pass landed **one carrier: this evidence artifact**. It deliberately did **not** re-stamp
`RELEASE-CONSENSUS-014`: the product tree is byte-identical to the predecessor pass's binding two hours ago,
every gate re-measures unchanged, and the only tip movement is this lane's own bookkeeping. A second note
would be churn on a 51 KB append-only field and would not change any gate a foreman reads. Rationale is
recorded under "Why no board re-stamp" below so the omission is a decision, not a gap.

## Cheap-idle gate

Previous fire: tick `consensus-releng-2026-12-09-18-04-50`, artifact
`docs/evidence/consensus-releng-2026-12-09-18-04-50-release.md` at evidence commit `bf895fcb`, board carrier
`b49d3c8b`, certified candidate `f4eeb511`.

This tick's digest (one whole-file board read from the fetched `origin/main` tree):

| digest attribute | value | vs previous fire |
|---|---|---|
| origin/main tip | `b49d3c8b56675149c44876089dc425fd38564283` | moved (+2: both this lane's own carriers) |
| pending rows | 24 | identical |
| blocked rows | 2 (`RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014`) | identical |
| in-progress claims | 1 (`README-16`, `worker_status=pending`) | identical |
| newest `defer_review_by` | 2026-12-21 (not passed; today 2026-12-09) | identical |
| newest events.jsonl id | 1521 (1531 lines) | identical |

The digest was **not** identical on the tip axis only, so the bounded re-verification ran; the row set, the
claims and every defer date are unchanged. This tick id appears in no carrier commit and in no DuckBrain key
under `/releases/consensus`, so this is the first fire of this tick.

Movement `f4eeb511..b49d3c8b` — both commits are this lane's own predecessor:

| commit | subject | class |
|---|---|---|
| `bf895fcb` | `docs(releng): consensus-releng-2026-12-09-18-04-50 readiness refresh — NO CUT carried` | evidence only |
| `b49d3c8b` | `board(releng): refresh RELEASE-CONSENSUS-014 — … NO CUT carry` | board only |

Product-path delta over `f4eeb511a060ce2bade23357f765965cc8dbccf3..b49d3c8b`, excluding `.coding-hermes`,
`releng`, `reports` and `docs/evidence`: **0 paths**. The full changed-path list is exactly
`.coding-hermes/board/tasks.jsonl` and `docs/evidence/consensus-releng-2026-12-09-18-04-50-release.md`.
Exclusions re-derived from the last evidence commit's real paths (`git log -1 --name-only bf895fcb`), not
assumed from a directory shape.

## Carried measurements (product tree unchanged)

| measurement | certified value | basis |
|---|---|---|
| candidate / certified product SHA | `f4eeb511a060ce2bade23357f765965cc8dbccf3` | predecessor render at 2026-12-09T18:15Z; product delta 0 to today's tip |
| census `v0.1.0..f4eeb511` | 220 non-merge, feat=3, fix=33, 0 breaking subjects/footers, sum-check 220==220 | skill helper `conventional-commit-census.py`; carried on an unchanged product tree, not re-run |
| proposed bump if authorized | minor → v0.2.0 (mechanical `bump_rule` only, not a decision) | carried; the range's product content did not change |
| prior live battery | `b47b7d71`, 7 pass / 4 fail, 3-path product delta to the candidate | negative evidence, not a passing gate |

A fresh census is not owed here: the shipped-product delta from the certified candidate to today's tip is
zero, and no shipped path entered the range. Quoting a re-run of the same range would be a duplicate
measurement, not a fresh one.

## Mechanical gate state at today's tip `b49d3c8b` (fresh this pass)

Executed the repository's own preflight driver (`scripts/release.sh`, five ordered fail-closed checks) in
its no-tag/no-push mode from an isolated worktree at the exact tip, on scratch branch
`releng-probe-20261209-2013`, path `/home/kara/wt-consensus-releng-2013`, HEAD `b49d3c8b`,
`git status --porcelain` empty before and after the run.

| # | gate | receipt printed by the driver |
|---|---|---|
| 1 | tree clean | `OK  [1/5] clean tree` |
| 2 | remote parity 0/0 | `OK  [2/5] remote parity 0/0 (HEAD == origin/main at b49d3c8b5667)` |
| 3 | `VERSION` == newest numeric CHANGELOG heading | `OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])` |
| 4 | CI green on exact HEAD SHA | `OK  [4/5] CI green on HEAD (run 48371903399 succeeded for b49d3c8b5667)` |
| 5 | tag collision | `OK  [5/5] tag v0.2.0 is free (no local or origin tag)` |

Final line `Preflight passed for totalwindupflightsystems/consensus @ b49d3c8b5667 — release v0.2.0 is ready
to cut.`; captured exit status (`${PIPESTATUS[0]}`/`$?` on the script itself, no truncating pipe) **0**. The
driver's own closing line confirms `Dry run: no tag was created and nothing was pushed.`

Independent receipts, per-SHA (never "latest run on main"):

- Carrier tip `b49d3c8b`: Actions run `48371903399`, workflow `CI`, conclusion `success`, createdAt
  `2026-12-09T18:16:58Z`; check-run census **13 total — 11 success, 2 skipped, 0 failed**.
- Certified candidate `f4eeb511`: Actions run `48368264325`, conclusion `success`, attempt 1; check-run
  census **13 total — 11 success, 2 skipped, 0 failed**.
- The two standing skips are `E2E (Real LLM)` and `GitReins Evaluator (Tier 2)`.
- Forge Release objects: exactly one — `v0.1.0`, `Latest`, published `2026-12-01T20:10:52Z`.
- Remote tags: `v0.1.0` only (annotated object `9541a9ff`, peels `01487c24`). No `v0.2.0` ref on the forge,
  none locally.

Mechanically the driver would proceed. The gates below are not expressible in `scripts/release.sh`.

## Holding gates (each re-measured this pass at `b49d3c8b`)

**(a) No owner authorization for a v0.2.0 cut — UNCHANGED.** Whole-file actor census of `events.jsonl` at
the tip (1531 lines, newest id `1521`, unchanged since the predecessor pass) returns exactly one
owner-class event: id `1311`, actor `owner-rulings-apply`, scoped to `RELEASE-CONSENSUS-3` (the v0.1.0 cut).
Nothing in `1500..1521` authorizes a v0.2.0 cut. The triggering thread carries no owner word.

**(b) Candidate-bound live battery — UNMET, UNCHANGED.** `SCN-CONSENSUS-037`, `-038`, `-039`, `-040` are all
still `pending` with `updated_at` untouched since the `2026-12-09T03:43Z` harvest. All four wave worktrees
(`/home/kara/worktrees/consensus-SCN-CONSENSUS-037..040`) sit at base `1fede6b0`, clean, `rev-list --count`
**0** ahead — no resolution work is in flight. The newest candidate-adjacent live battery remains the
2026-12-08 `b47b7d71` run at 7 pass / 4 fail, with a 3-path product delta to the candidate
(`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`): it is
candidate-adjacent negative evidence, not a passing gate.

**(c) Tier-2 gate is MIXED and owned by `RELEASE-CONSENSUS-012` (blocked, owner-gated) — UNCHANGED.** The
newest GitReins history directory is still `.gitreins/history/2026-12-08/3232417f`: `passed=true`,
`pass_class=judged`, `tier2_skipped=false`, graded commit `8ef869c1`, which is an ancestor of the candidate
with a 3-path product delta — therefore **BOUND-VIA-ANCESTOR, never exact-candidate**. Store note: this
checkout has **no `refs/gitreins/history` ref** (`git for-each-ref refs/gitreins/history` empty), so the
on-disk `.gitreins/history` tree is the only store. No newer verdict exists.

**(d) `RELEASE-CONSENSUS-015` — publish path does not consume the curated notes draft — UNCHANGED.**
Re-proved by direct count at this tip: `v0.2.0-notes` appears **0 times** in each of `.goreleaser.yaml`,
`.github/workflows/release.yml`, `scripts/release.sh` and `docs/release.md` (`grep -c` per file, all 0,
aggregate rc 1), while `docs/release/v0.2.0-notes.md` exists (6490 bytes, last touched `70150d95`,
2026-12-08). A cut through the documented path today would silently drop the curated notes and their Known
issues section. Worker-executable, owned by the foreman lane; this lane verifies rather than develops.

## Known-issues material for the curated draft (unchanged since 17:51Z)

| row | sev | finding |
|---|---|---|
| `QA-CONSENSUS-055` | P2 | docker-backed battery cells ungradeable on bunker-mvp (rootless dockerd cannot create cgroup scopes), so `docker_build` and `ci-pass` grade FAIL while native `go test ./...` is green |
| `QA-CONSENSUS-27-R2` | P3 (recur) | `collect` abandons a finished battery agent: destroy retried 3x, never escalated to `--force`, leftover agent-owned notty sshd holds the slot to TTL |

Both remain `pending`, both are harness-toolchain findings rather than product drift, and both are already
named in the predecessor artifact. No new Known-issues material entered this window; no duplicate row filed.

## Why no board re-stamp

`RELEASE-CONSENSUS-014` is bound to candidate `f4eeb511` with `blocked_reason` measured at 2026-12-09T18:15Z.
This pass re-measured every one of those gates and found them identical, on a product tree that is
byte-identical to that binding (delta 0 over `f4eeb511..b49d3c8b`). The 51 KB `foreman_note` is append-only;
adding a sixth note in a two-hour window that changed nothing is churn, not evidence, and the row already
carries the exact gate state a foreman reads. The durable record for this fire is this artifact plus the
DuckBrain ledger entry, which name both the certified candidate (`f4eeb511`) and today's tip (`b49d3c8b`).
If a later pass finds a material delta, it refreshes the row in place — this artifact is not, and must not be
read as, a row refresh.

## Lane observation (not a product finding, not filed)

`consensus-releng` continues to fire far above its configured `cooldown_s=86400`: this is the sixth fire in
the 15:44Z→20:20Z window alone. Scheduler surface, owner-configured; root cause **UNVERIFIED**; no product
row filed and no existing row duplicated. This pass was kept proportionate to the zero product delta for
exactly this reason.

## Worker dispatch

None. `WAVE_BUDGET` 2 unused: with no owner authorization and no passing candidate-bound battery, nothing in
this verify-only lane's remit is dispatchable, and `RELEASE-CONSENSUS-015` belongs to the foreman lane.
Configured seat would have been `gpt-6.1-terra` / `openai-codex`; no worker ran.

## Mutation order

1. Read-only evidence collection at the fetched tip; `contention-census.sh` showed the checkout quiet (only
   this pass's own short-lived shells held the cwd; the named runner match set was empty; newest wave
   manifest `monitoring-foreman-2026-10-29-02-32-06.json` names no worktree).
2. Repository preflight in no-tag/no-push mode from the isolated worktree above (5/5, exit 0). No tag, no
   release, no build, no notes edit.
3. This artifact committed as the sole carrier from that worktree.
4. Push and read back; then the durable ledger record
   `/releases/consensus/consensus-releng-2026-12-09-20-13-23-pass1`, domain `event`, namespace `consensus`,
   attributes mirroring the family — **planned at drafting time**, minted only after the carrier lands.
5. Delivery to the lane's `deliver` target as resolved live from the scheduler API row `consensus-releng`
   (`telegram:-1003310984808:118900`), not from memory.

Scheduler row `namespace_id` reads `releases`; the lane's established decision family lives in namespace
`consensus` (keys `/releases/consensus/<tick>-pass1`). This record follows the established family and names
the divergence.

## Rule-fired summary

- Cheap-idle: digest NOT identical on the tip axis only (both advancing commits are this lane's own
  carriers) → bounded re-verification ran; pivot-row set, claims and every `defer_review_by` unchanged.
- Bookkeeping-only advance `f4eeb511..b49d3c8b`: shipped-product delta 0 → measurements carried, no
  duplicate census, no duplicate decision.
- CI truth per-SHA on BOTH the candidate and the carrier, never "latest run on main".
- Authorization, lane authority and readiness kept separate: four named decision gates hold the cut while the
  mechanical preflight passes 5/5, so the record cannot be read as "waiting on permission" alone or as a red
  gate.
- Verdict read as structured values (`.passed`, `.pass_class`, `.commit`, `.tier2_skipped`) from the only
  store that holds it (disk; the history ref is absent) and labelled BOUND-VIA-ANCESTOR, never
  exact-candidate.
- No tag created or moved, no empty carrier, no worker, no re-dispatch, no board re-stamp.

## Lineage correction (dated 2026-12-09T20:35Z, same tick, follow-up carrier)

The "Previous fire" line above names `consensus-releng-2026-12-09-18-04-50`. Enumerating the decision-key
family **after** publishing this artifact (`/releases/consensus/consensus-releng-*-pass1` over the namespace's
month partitions) shows one **intervening carrier-less fire**: tick
`consensus-releng-2026-12-09-19-52-23`, key
`/releases/consensus/consensus-releng-2026-12-09-19-52-23-pass1`, id
`d3cb0d2f-51d5-45b7-9d1c-2f47c5706990`, author `foreman-status@duckbrain.local`, minted
`2026-12-09T20:01:51Z`, with **no carrier commit** on `origin/main` (the tip was still `b49d3c8b` when this
pass fetched). It is the immediate predecessor; `18-04-50` is the predecessor **carrier** fire. Order of
operations was wrong in this pass: the family is enumerated *before* the artifact is drafted, not after.

That sibling is **corroboration, not duplication**: it measured the same tip `b49d3c8b`, the same digest
(24 pending / 2 blocked / `README-16` in progress / newest `defer_review_by` 2026-12-21), the same CI run
`48371903399` (11 success / 2 skipped), and the same 5/5 no-tag preflight. It additionally took a fresh
census at that tip: **222** non-merge over `v0.1.0..b49d3c8b`.

This pass re-derived that census independently rather than quoting it — skill helper
`conventional-commit-census.py` at `b49d3c8b`:

```
range=v0.1.0..b49d3c8b56675149c44876089dc425fd38564283
non_merge_total=222
  chore=41  docs=29  feat=3  fix=33  non_conventional=1  other_conventional=107  style=1  test=7
  recognized_conventional=114
  sum_check=222 (must equal 222)
  unrecognized_types: board=89, evidence=8, ops=7, wip=1, shim=1, audit=1
breaking_subjects=0  breaking_footers=0
bump_rule=minor
```

The carried 220 is the census at the **certified candidate** `f4eeb511`; the range end at today's tip measures
**222**. The +2 is exactly the two bookkeeping commits that separate them (`bf895fcb` evidence, `b49d3c8b`
board) — no shipped behaviour entered the range, so the proposed bump stays minor → v0.2.0 and remains a
mechanical proposal, not a decision. Both numbers are stated here so neither can be quoted out of context.

The correction changes no gate and no decision: NO CUT stands on the same four gates.

