# consensus releng satellite — tick `consensus-releng-2026-12-09-21-28-46`

Lane: `consensus-releng` (verify-only release satellite). Measured by tick
`consensus-releng-2026-12-09-21-28-46` at 2026-12-09T21:30Z.
Product checkout: `/home/kara/totalwindupflightsystems/consensus` (canonical git root; the lane stand-in
`/home/kara/.hermes/stand-in/releng-lane/consensus` carries only a `.coding-hermes/board` symlink into that
checkout, is not a Git root, and is a carrier hint only).
Release-authority remote: `totalwindupflightsystems/consensus` (derived from `git remote get-url origin`,
not from the folder name). Default branch `main`.

Board reads this pass were taken from the FETCHED tree (`git show origin/main:.coding-hermes/board/…`),
not the working file: the canonical checkout HEAD is `50d12626`, behind `origin/main` by three commits.

## Decision

**NO CUT — carried, bounded pass.** No tag was created or moved, no Release object was created or edited,
no artifact was built, no release-notes file was edited, no worker was dispatched. `v0.2.0` exists neither
locally nor on the forge. The cut is held by the same four decision gates — owner authorization, a passing
candidate-bound live battery, the owner-gated tier-2 coverage ruling, and notes-consumption wiring — not by
a red mechanical preflight, which passed 5/5 on the exact measured tip `ec123b95`.

## Cheap-idle gate

Previous fire: tick `consensus-releng-2026-12-09-20-13-23`, artifact
`docs/evidence/consensus-releng-2026-12-09-20-13-23-release.md` at evidence commit `1f134715`, certified
candidate `f4eeb511`. (An intervening fire, `19-52-23`, published no carrier; `ec123b95` records that
lineage correction.)

This tick's digest (one whole-file board read from the fetched `origin/main` tree):

| digest attribute | value | vs previous fire |
|---|---|---|
| origin/main tip | `ec123b95ff83ba190fd2100f1995b5d3f1535abc` | moved (+2: both this lane's own carriers) |
| pending rows | 24 | identical set (byte-identical board file) |
| blocked rows | 2 (`RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014`) | identical |
| in-progress claims | 1 (`README-16`, `worker_status=pending`) | identical |
| newest `defer_review_by` | 2026-12-21 (not passed; today 2026-12-09) | identical |
| newest `events.jsonl` id | 1521 (1531 lines) | identical |

Digest NOT identical on the tip axis → the bounded sweep ran. It is a bookkeeping-only advance: over
`b49d3c8b..ec123b95` exactly one path changed, and over the certified candidate `f4eeb511..ec123b95` exactly
three paths changed, none of them shipped.

| commit | subject | class |
|---|---|---|
| `1f134715` | `docs(releng): consensus-releng-2026-12-09-20-13-23 readiness refresh — NO CUT carried` | evidence only |
| `ec123b95` | `docs(releng): correct lineage — intervening carrier-less fire 19-52-23` | evidence only |

Product-path delta over `f4eeb511a060ce2bade23357f765965cc8dbccf3..ec123b95`, excluding `.coding-hermes`,
`releng`, `reports` and `docs/evidence`: **0 paths**. Full changed-path list:

```
.coding-hermes/board/tasks.jsonl
docs/evidence/consensus-releng-2026-12-09-18-04-50-release.md
docs/evidence/consensus-releng-2026-12-09-20-13-23-release.md
```

## Carried and fresh measurements

| measurement | value | basis |
|---|---|---|
| candidate / certified product SHA | `f4eeb511a060ce2bade23357f765965cc8dbccf3` | predecessor render at 2026-12-09T18:15Z; product delta 0 to today's tip |
| census `v0.1.0..ec123b95` (fresh this pass) | 224 non-merge, feat=3, fix=33, 0 breaking subjects/footers | `git log --no-merges v0.1.0..ec123b95`; the +4 over the predecessor's 220 is bookkeeping, consistent with the 0 product-path delta |
| prefix census of that range | board 89 / chore 41 / fix 33 / docs 31 / evidence 8 / test 7 / ops 7 / feat 3 / style 1 / shim 1 / audit 1 / wip 1 | same log, prefix projection |
| proposed bump if authorized | minor → v0.2.0 (mechanical `bump_rule` only, not a decision) | 3 feat, 33 fix, 0 breaking |
| `VERSION` | `0.2.0`; newest CHANGELOG heading `[0.2.0]` | driver gate 3 |
| prior live battery | `b47b7d71`, 7 pass / 4 fail, 3-path product delta to the candidate | negative evidence, not a passing gate |
| QA battery (own scope, own SHA) | `qa-20261209T174252Z`, tested_sha `f5bafb4e`, 22 cells, product_defects=0, harness rows `QA-CONSENSUS-055` + `QA-CONSENSUS-27-R2`, evidence sha256 `2febdf61…` | event 1520, `consensus-qa-2026-12-09-17-08-27`; harness findings, not a product verdict at the candidate |

## Mechanical gate state at today's tip `ec123b95` (fresh this pass)

Executed the repository's own preflight driver (`scripts/release.sh`, five ordered fail-closed checks) in
its no-tag/no-push mode from an isolated detached worktree at the exact tip
(`/home/kara/.hermes/cache/scratch/releng-wt-2128`), clean before the run.

| # | gate | receipt printed by the driver |
|---|---|---|
| 1 | tree clean | `OK  [1/5] clean tree` |
| 2 | remote parity 0/0 | `OK  [2/5] remote parity 0/0 (HEAD == origin/main at ec123b95ff83)` |
| 3 | `VERSION` == newest numeric CHANGELOG heading | `OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])` |
| 4 | CI green on exact HEAD SHA | `OK  [4/5] CI green on HEAD (run 48396446206 succeeded for ec123b95ff83)` |
| 5 | tag collision | `OK  [5/5] tag v0.2.0 is free (no local or origin tag)` |

Final line `Preflight passed for totalwindupflightsystems/consensus @ ec123b95ff83 — release v0.2.0 is ready
to cut.`; captured exit status (`${PIPESTATUS[0]}`, no truncating pipe) **0**. The driver's own closing line:
`Dry run: no tag was created and nothing was pushed.`

Independent receipts, per-SHA (never "latest run on main"):

- Carrier tip `ec123b95`: Actions run `48396446206`, workflow `CI`, conclusion `success`, createdAt
  `2026-12-09T20:20:06Z`; check-run census **13 total — 11 success, 2 skipped, 0 failed**.
- Certified candidate `f4eeb511`: Actions run `48368264325`, conclusion `success`, attempt 1; check-run
  census **13 total — 11 success, 2 skipped, 0 failed**.
- The two standing skips are `E2E (Real LLM)` and `GitReins Evaluator (Tier 2)`.
- Forge Release objects: exactly one — `v0.1.0`, `Latest`, published `2026-12-01T20:10:52Z`.
- Remote tags: `v0.1.0` only (annotated object `9541a9ff`, peel `01487c24`). No `v0.2.0` ref on the forge,
  none locally (`git tag` = `v0.1.0`).

Mechanically the driver would proceed. The gates below are not expressible in `scripts/release.sh`.

## Holding gates (each re-measured this pass at `ec123b95`)

**(a) No owner authorization for a v0.2.0 cut — UNCHANGED.** Whole-file census of `events.jsonl` at the tip
(1531 lines, newest id `1521`) returns exactly one owner-class event: id `1311`, actor
`owner-rulings-apply`, `task_updated` on `RELEASE-CONSENSUS-3`, detail "OWNER-AUTHORIZED TO CUT 2026-11-29"
— the v0.1.0 cut. Nothing in `1500..1521` authorizes a v0.2.0 cut; the surviving events in that band are
`OPS-CONSENSUS-2/3` audits, the QA row creation pair, and releng audits of `SCN-CONSENSUS-037`.

**(b) Candidate-bound live battery — UNMET, UNCHANGED.** `SCN-CONSENSUS-037` (s2), `-038` (s5), `-039` (s9)
and `-040` (s15) are all still `pending`, `updated_at` untouched since the `2026-12-09T03:43Z` harvest. The
newest candidate-adjacent live battery remains the 2026-12-08 `b47b7d71` run at 7 pass / 4 fail, with the
same 3-path product delta to the candidate (`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`,
`scripts/check-sidecar-liveness.sh`): candidate-adjacent negative evidence, not a passing gate.

**(c) Tier-2 gate is MIXED and owned by `RELEASE-CONSENSUS-012` (blocked, owner-gated) — UNCHANGED.** The
newest GitReins history directory is still `.gitreins/history/2026-12-08/3232417f`: `passed=true`,
`pass_class=judged`, `tier2_skipped=false`, graded commit `8ef869c1`, an ancestor of the candidate with a
3-path product delta — therefore **BOUND-VIA-ANCESTOR, never exact-candidate**. Store note: this checkout has
**no `refs/gitreins/history` ref**, so the on-disk `.gitreins/history` tree is the only store. No newer
verdict exists; the product tree did not move this pass.

**(d) `RELEASE-CONSENSUS-015` — publish path does not consume the curated notes draft — UNCHANGED.**
Re-proved at this tip: `v0.2.0-notes` appears **0 times** in each of `.goreleaser.yaml`,
`.github/workflows/release.yml`, `scripts/release.sh` and `docs/release.md`, while
`docs/release/v0.2.0-notes.md` exists (6490 bytes). A cut through the documented path today would silently
drop the curated notes and their Known issues section. Worker-executable, foreman-owned; this lane verifies
rather than develops.

## Known-issues material for the curated draft (unchanged since 17:51Z)

| row | sev | finding |
|---|---|---|
| `QA-CONSENSUS-055` | P2 | docker-backed battery cells ungradeable on bunker-mvp (rootless dockerd cannot create cgroup scopes), so `docker_build` and `ci-pass` grade FAIL while native `go test ./...` is green |
| `QA-CONSENSUS-27-R2` | P3 (recur) | `collect` abandons a finished battery agent: destroy retried 3x, never escalated to `--force`, leftover agent-owned notty sshd holds the slot to TTL |

Both remain `pending`, both are harness-toolchain findings rather than product drift, and both are already
named in the predecessor artifact. No new Known-issues material entered this window; no duplicate row filed.

## Why no board re-stamp

`RELEASE-CONSENSUS-014` is bound to candidate `f4eeb511` with `blocked_reason` measured at 2026-12-09T18:15Z
(`updated_at` 2026-12-09T18:16:38Z). Every structured binding — candidate SHA, the four gate states, the
tier-2 verdict pointer, `status=blocked` — re-measures identical on a product tree byte-identical to that
binding. Only the tip axis moved, and only by this lane's own evidence commits. The 51 KB `foreman_note` is
append-only; a note that says "nothing changed, again" is churn on the field a foreman reads, not evidence.
The durable record for this fire is this artifact plus the ledger entry, which name both the certified
candidate (`f4eeb511`) and today's tip (`ec123b95`). If a later pass finds a material delta, it refreshes the
row in place; this artifact is not, and must not be read as, a row refresh.

## Lane observation (not a product finding, not filed)

`consensus-releng` continues to fire far above its configured `cooldown_s=86400`: this is the seventh fire in
the 15:44Z→21:30Z window. Scheduler surface, owner-configured; root cause **UNVERIFIED**; no product row
filed and no existing row duplicated.

## Worker dispatch

None. `WAVE_BUDGET` 2 unused: with no owner authorization and no passing candidate-bound battery, nothing in
this verify-only lane's remit is dispatchable, and `RELEASE-CONSENSUS-015` belongs to the foreman lane.
Configured seat would have been `gpt-6.1-terra` / `openai-codex`; no worker ran.

## Mutation order

1. Digest from the fetched tree: tip, all 24 pending ids with deferred dates, 2 blocked, 1 in-progress
   claim, newest `defer_review_by`, newest event id.
2. Read-only evidence collection at the fetched tip (movement log, product-path delta, tag/Release state,
   exact-SHA check-runs, owner-event census, gate rows, census).
3. Repository preflight in no-tag/no-push mode from the isolated detached worktree `releng-wt-2128` at
   `ec123b95` (5/5, exit 0). No tag, no release, no build, no notes edit.
4. This artifact committed as the sole carrier from that worktree, pushed to `main`, and read back.
5. Ledger record `/releases/consensus/consensus-releng-2026-12-09-21-28-46-pass1`, domain `event`, namespace
   `consensus` — minted only after the carrier lands; its `carrier` attribute takes the full 40-character SHA.
6. Delivery to the lane's `deliver` target as resolved live from the scheduler row `consensus-releng`
   (`telegram:-1003310984808:118900`, `deliver_mode=link` — the scheduler posts this tick's final response,
   so no second explicit send is issued).

## Rule-fired summary

- Cheap-idle: digest NOT identical on the tip axis only (both advancing commits are this lane's own
  carriers) → bounded sweep ran; pending set, claims and every `defer_review_by` unchanged.
- Bookkeeping-only advance `f4eeb511..ec123b95`: shipped-product delta 0 → measurements carried, census
  re-taken once for freshness and reported with its bookkeeping delta.
- CI truth per-SHA on BOTH the candidate and the carrier, never "latest run on main".
- Authorization, lane authority and readiness kept separate: four named decision gates hold the cut while the
  mechanical preflight passes 5/5.
- Verdict read as structured values from the only store that holds it (disk) and labelled
  BOUND-VIA-ANCESTOR, never exact-candidate.
- No tag created or moved, no empty carrier, no worker, no re-dispatch, no board re-stamp.
