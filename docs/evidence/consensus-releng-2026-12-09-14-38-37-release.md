# consensus releng satellite — tick `consensus-releng-2026-12-09-14-38-37`

Lane: `consensus-releng` (verify-only release satellite). Measured by tick `consensus-releng-2026-12-09-14-38-37`.
Product checkout: `/home/kara/totalwindupflightsystems/consensus` (canonical git root; the lane stand-in
`/home/kara/.hermes/stand-in/releng-lane/consensus` carries only `.coding-hermes/board` symlinked into it).
Release authority remote: `totalwindupflightsystems/consensus` (GitHub; derived from `git remote get-url origin`,
not from the folder name). Default branch: `main` (resolved via `git ls-remote --symref` / tracking ref).

## Decision

**NO CUT.** No tag was created or moved, no Release object was created or edited, no artifact was built,
no worker was dispatched, no release-notes file was edited, no v0.2.0 tag exists locally or on the forge.
The cut remains held by decision gates (owner authorization, candidate-bound battery, tier-2 MIXED owner
ruling, notes-consumption wiring) — **not** by a red mechanical preflight, which passed 5/5 at this tip.

## Cheap-idle gate

Last CARRIER fire: tick `consensus-releng-2026-12-09-11-24-27`, candidate `b84ea8cf`, 23 pending rows,
one in-progress claim (`README-16`), newest `defer_review_by` 2026-12-21.
Last LEDGER-ONLY fire: tick `consensus-releng-2026-12-09-13-00-42` (key
`/releases/consensus/consensus-releng-2026-12-09-13-00-42-pass1`, namespace `consensus`, written 2026-12-09T13:10:03Z),
which measured tip `f3be83fd`, 23 pending, and committed nothing.

This tick's digest after `git fetch origin main`:

| digest attribute | value | vs previous carrier fire |
|---|---|---|
| origin/main tip | `1163a8a3ded37f658af6da000c0c180285e9b84a` | moved (+3 commits) |
| pending rows | 22 | **-1** (`RELEASE-CONSENSUS-012` parked to `blocked`) |
| blocked rows | 2 (`RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014`) | +1 |
| in-progress claims | `README-16` | identical |
| newest `defer_review_by` | 2026-12-21 (not passed; today 2026-12-09) | identical |
| newest events.jsonl id | 1514 (1524 lines) | +2 |

The digest is NOT identical on both axes that matter (tip moved, row set changed), so the bounded
re-verification ran.

Movement `b84ea8cf..1163a8a3`:

| commit | subject | class |
|---|---|---|
| `354d85db` | `chore(board): harvest stranded board rows from tick consensus-pm-2026-12-09-09-45-34` | board/evidence only |
| `1163a8a3` | `board(consensus): PM dispatchability repair — park owner-gated RELEASE-012, add runnable arms to 012/014` | board only |

Product-path delta across the pair: **0 paths**
(`git diff --name-only b84ea8cf 1163a8a3 -- . ':!.coding-hermes' ':!releng' ':!reports' ':!docs/evidence'` →
empty). The only changed paths are `.coding-hermes/board/tasks.jsonl`, `.coding-hermes/board/events.jsonl`
and the predecessor evidence document. No re-census was owed; a fresh census was taken anyway (below).

Row-level changes in that delta (read from the committed tree, not from prose):

- `RELEASE-CONSENSUS-012` (`pending` → `blocked`): owner-gated tier-2 coverage finding, parked by the PM
  14-13-19 tick with an owner + unblock action, and given a runnable acceptance arm
  (`jq` over owner-class board events). Its acceptance states that **no readiness pass may claim a green
  tier-2 leg while it is open**. This is now a fourth explicit decision gate on the cut, and it is
  owner-side, not worker-executable.
- `RELEASE-CONSENSUS-014` (cut contract): status stays `blocked`, title now carries
  `blocked: no owner authorization + no passing candidate-bound battery … DO NOT RE-DISPATCH`, and its
  acceptance gained the same runnable preflight arm (`bash scripts/release.sh --dry-run`).
- `RELEASE-CONSENSUS-015`: acceptance re-worded to name the versioned notes file explicitly; `updated_at`
  restamped to `2026-12-09T09:54:55Z`. Content otherwise unchanged; status `pending`.

## Census (`v0.1.0..origin/main`, skill script `conventional-commit-census.py`)

```
range=v0.1.0..1163a8a3ded37f658af6da000c0c180285e9b84a
non_merge_total=202
  feat=3  fix=33  chore=40  docs=22  test=7  style=1
  other_conventional=95  non_conventional=1
  recognized_conventional=106
  sum_check=202 (must equal 202)
  unrecognized_types: board=79, evidence=8, ops=5, wip=1, shim=1, audit=1
breaking_subjects=0  breaking_footers=0
bump_rule=minor
```

Proposed bump if a cut were authorized: **minor → v0.2.0** (feat=3, fix=33, no breaking subject or footer).
The +4 vs the predecessor's 198 is entirely bookkeeping (board 76→79, docs 21→22, chore 39→40): this lane's
own carrier, the PM harvest, the PM repair and the evidence documents. No new shipped behaviour entered the
range this tick.

## Mechanical gate state at tip `1163a8a3` (driver preflight executed read-only)

Executed the repository's own preflight in its dry-run mode from a detached worktree at the tip
(`/home/kara/.hermes/cache/scratch/consensus-releng-20261209-1438`, detached HEAD `1163a8a3`, clean).
It printed `OK [1/5]` through `OK [5/5]`, then
`Preflight passed for totalwindupflightsystems/consensus @ 1163a8a3ded3 — release v0.2.0 is ready to cut`,
exit status **0**. Its dry-run created no tag and pushed nothing.

| # | gate | receipt printed by the driver |
|---|---|---|
| 1 | tree clean | `OK [1/5] clean tree` |
| 2 | remote parity 0/0 | `OK [2/5] remote parity 0/0 (HEAD == origin/main at 1163a8a3ded3)` |
| 3 | `VERSION` == newest numeric CHANGELOG heading | `OK [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])` |
| 4 | CI green on exact HEAD SHA | `OK [4/5] CI green on HEAD (run 48323577591 succeeded for 1163a8a3ded3)` |
| 5 | tag collision | `OK [5/5] tag v0.2.0 is free (no local or origin tag)` |

Independent receipts, read per-SHA (never "latest run on main"):

- Actions run `48323577591` — workflow `CI`, event `push`, `headSha=1163a8a3ded37f658af6da000c0c180285e9b84a`,
  conclusion `success`.
- Check-run census on `1163a8a3ded37f658af6da000c0c180285e9b84a`: **13 total, 11 success, 2 skipped
  (`E2E (Real LLM)`, `GitReins Evaluator (Tier 2)`), 0 failed**.
- Forge Release objects: exactly one — `consensus v0.1.0`, non-draft, non-prerelease,
  published `2026-12-01T20:10:52Z`.
- Remote tags: `v0.1.0` only (annotated object `9541a9ff11c71f9bf24a10b314fb4ded43e1e8ac`, peels
  `01487c2448ec778d6f7e5832beccf9f2fbb0f341`). No `v0.2.0` ref on the forge.

Mechanically the driver would proceed. The decision gates below are not expressible in `scripts/release.sh`.

## Holding gates (each re-measured this pass)

**(a) No owner authorization for a v0.2.0 cut.** Whole-file actor census of `events.jsonl` (1524 lines)
returns exactly one owner-class event: id `1311`, actor `owner-rulings-apply`, `2026-11-29T23:25:46Z`, scoped to
`RELEASE-CONSENSUS-3` (the v0.1.0 cut). The newest events are `1513` (PM repair) and `1514` (this lane's
predecessor audit event on `RELEASE-CONSENSUS-015`); none authorizes a v0.2.0 cut. This tick's triggering
thread carries no owner word.

**(b) Candidate-bound live battery UNMET.** `SCN-CONSENSUS-037` (s2 read_file edit+glob legs), `-038`
(s5 containment escape with `is_error=0`), `-039` (s9 compaction with empty `summary_text`), `-040`
(s15 task-completion edits) are all still `pending` with `updated_at` unchanged since the
2026-12-09T03:43Z harvest. All four wave worktrees
(`/home/kara/worktrees/consensus-SCN-CONSENSUS-037..040`) sit at base `1fede6b0`, clean, zero commits ahead —
no resolution work is in flight. The newest candidate-equivalent live battery remains the 2026-12-08
`b47b7d71` run at 7 pass / 4 fail, whose product-path delta against this tip is 3 paths
(`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`); it is
therefore candidate-equivalent negative evidence, not a passing gate.

**(c) Tier-2 gate is MIXED, owned by `RELEASE-CONSENSUS-012` (now blocked, owner-gated).** The last GitReins
verdict on record is run `3232417f`: `passed=true`, `pass_class=judged`, graded commit `8ef869c1`, tier-2 stage
`passed=true`, `any_failed=false`, summary `COMPLETE`. Binding: `8ef869c1` **is** an ancestor of this tip and
the product delta `8ef869c1..1163a8a3` is 3 paths (the OPS sidecar probe), so the verdict is
**BOUND-VIA-ANCESTOR, not exact-candidate**. No newer history directory exists (newest is
`.gitreins/history/2026-12-08/3232417f`; the working-tree history tree is otherwise the same four 12-08 runs).
The row that owns the residual coverage gap states no cut claims a green tier-2 leg while it is open.

**(d) `RELEASE-CONSENSUS-015` — publish path does not consume the curated notes draft.** Re-proved by input
identity: `b84ea8cf..1163a8a3` touches none of `.github/workflows/release.yml`, `.goreleaser.yaml`,
`scripts/release.sh`, `docs/release.md` or `docs/release/`. Direct grep at this tip: `v0.2.0-notes.md` appears
**0 times** in `.goreleaser.yaml`, `.github/workflows/release.yml` and `scripts/release.sh`. The publish path
still generates the Release body from a prefix-filtered commit log, so a cut through the documented path today
would silently drop the curated notes and its Known issues section. Worker-executable, but owned by the
foreman lane — this lane verifies rather than develops.

## Carried finding: curated notes draft is stale relative to the tip

`docs/release/v0.2.0-notes.md` fixes its census at range `v0.1.0..d9953660` — **159 non-merge, feat=2, fix=33**
(re-measured this pass with the skill census helper at `d9953660`: `non_merge_total=159, feat=2, fix=33`,
`sum_check=159`). At this tip the same range measures **202 non-merge, feat=3, fix=33**.

The delta `d9953660..1163a8a3` touches exactly these non-bookkeeping paths: `CHANGELOG.md`, `VERSION`,
`docs/release/v0.2.0-notes.md`, `docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`,
`scripts/check-sidecar-liveness.sh` — carried by exactly two commits, `7acf985f`
(`feat(ops): add sidecar liveness probe + runbook (OPS-CONSENSUS-3)`, shipped product) and `70150d95`
(`chore(release): prepare v0.2.0 version surfaces`, release surface). So the predecessor's finding stands at
this tip: one shipped feature is missing from the draft's census, and the draft's "Census at cut time" block
(159 vs 202 → 2 vs 3 feat) would not reconcile. Already carried as audit event `1514` on
`RELEASE-CONSENSUS-015`; no duplicate row filed. New figure this pass: the tip census is 202, not the 198 the
event cites — the event's delta classification is unchanged, only its range end moved.

## Stranded-carrier reconciliation (state change, no push by this lane)

The predecessor passes reported the canonical checkout carrying an unpushed commit `a72d5c35`
(PM 09-45 harvest; sole change a `RELEASE-CONSENSUS-015` `updated_at` restamp 06:52:46Z → 09:54:55Z).
This pass reads the checkout **clean, `main` at parity 0/0 with `origin/main` (HEAD `1163a8a3`)**.
`a72d5c35` is no longer reachable from any branch (`git branch -a --contains a72d5c35` is empty) and is not an
ancestor of `origin/main`, while its substance **is** published: the upstream row carries
`updated_at=2026-12-09T09:54:55Z`. Classification: absorbed by the later board carriers; the dangling local
object was left untouched. This lane pushed nothing belonging to another lane and rewrote nothing.

## Repository-owned release tooling (inventoried; only the read-only preflight was exercised)

- `scripts/release.sh` — repo preflight, five ordered fail-closed checks (clean tree, parity, `VERSION` vs
  newest CHANGELOG heading, CI green on exact SHA, tag collision local+origin). `--dry-run` creates no tag;
  the tagged form creates only the local annotated tag and the tag push triggers publishing.
- `.github/workflows/release.yml` — tag-triggered (`v*`), GoReleaser, `contents: write`.
- `.goreleaser.yaml` — `linux/darwin × amd64/arm64`, `CGO_ENABLED=0`, archives + `checksums.txt`,
  changelog generated from the commit log excluding `^docs:`, `^chore:`, `^test:`.
- `docs/release.md` — cut procedure and rollback. `docs/release/v0.2.0-notes.md` — curated draft (stale, above).

## Worker dispatch

None. `WAVE_BUDGET` 2 unused: with no owner authorization and no passing candidate-bound battery, nothing in
this verify-only lane's remit is dispatchable, and `RELEASE-CONSENSUS-015` (the only worker-executable item)
belongs to the foreman lane. Dispatched model would have been `gpt-6.1-terra` / `openai-codex`; no worker ran.

## Mutation order

1. Read-only evidence collection at the fetched tip; repository preflight in dry-run mode from a detached
   worktree at `1163a8a3` (5/5, exit 0); no tag, no release, no build, no notes edit, no push.
2. This artifact committed as the **evidence carrier** (artifact alone, staged by explicit path).
3. Board carrier commit: single `RELEASE-CONSENSUS-014` in-place refresh (status stays `blocked`; candidate
   re-bound to `1163a8a3` in `blocked_reason`; appended note) — no new row, no duplicate cut row.
4. Push; read back the pushed refs and the row from the remote committed tree.
5. Durable ledger record `/releases/consensus/consensus-releng-2026-12-09-14-38-37-pass1` in namespace
   `consensus` (PLANNED at drafting time; minted after the carriers land and read back), then delivery to the
   lane's delivery thread.

## Rule-fired summary

- Cheap-idle: digest NOT identical (tip moved **and** row set changed) → bounded re-verification ran.
- Bookkeeping-only advance: `b84ea8cf..1163a8a3` product-path delta 0 → carried, not re-censused as product
  movement; fresh census taken anyway (202 / feat 3) and reported.
- CI truth per-SHA `48323577591` on `1163a8a3ded37f658af6da000c0c180285e9b84a`; check-run census 11 success /
  2 skipped / 0 failed.
- Separate authorization, authority and readiness: four named decision gates hold the cut; the mechanical
  preflight passes, so the record cannot be read as "waiting on permission" alone or as a red gate.
- Gate verdicts read as structured values (`.passed`, `.pass_class`, stage `.passed`); the PASS is labelled
  BOUND-VIA-ANCESTOR with its 3-path product delta, never as exact-candidate evidence.
- Notes staleness carried as input for its own row (audit event 1514); no duplicate row, no criterion relaxed.
- No tag created or moved, no empty carrier, no re-dispatch, no worker.

## Dated correction — mid-pass tip advance (measured interval `1163a8a3..28a4ac8a`)

Between this pass's evidence collection and its carrier push, `origin/main` advanced three commits from
`1163a8a3ded37f658af6da000c0c180285e9b84a` to `28a4ac8ae448ad4398a333f0c2820db8fa741165`:

| commit | subject | paths |
|---|---|---|
| `c72674d5` | `docs(ops): correct sidecar-liveness scheduling handoff — 91fcc040cd3d is not the detector` | `docs/runbooks/sidecar-liveness.md`, board/evidence |
| `e342bcba` | `board(ops): annotate OPS-CONSENSUS-3 — scheduling handoff corrected, provenance gate intact` | board only |
| `28a4ac8a` | `board(ops): audit event 1515 for OPS-CONSENSUS-3 handoff correction` | board only |

Classification: **shipped-product delta 0**. The only non-board, non-evidence path in the pair is the runbook
Markdown; `grep -rn 'go:embed' cmd/ internal/` shows the binary embeds only `internal/migrate/migrations/*`
(and cites an embedded-migrations note in prose), so no docs file can reach the shipped artifact. This is a
docs-class correction to a runbook, not product movement, and the cut decision does not change.

Per-SHA CI receipts for every tip this fire's window passed through:

| tip | Actions run | check-run census |
|---|---|---|
| `1163a8a3ded37f658af6da000c0c180285e9b84a` | `48323577591` — `CI`, push, `success` | 13 total, 11 success, 2 skipped, 0 failed |
| `28a4ac8ae448ad4398a333f0c2820db8fa741165` | `48327252108` — `CI`, push, `success` | 13 total, 11 success, 2 skipped (`E2E (Real LLM)`, `GitReins Evaluator (Tier 2)`), 0 failed |

The repository preflight was re-run read-only in a detached worktree re-anchored at the FINAL tip
(`/home/kara/.hermes/cache/scratch/consensus-releng-20261209-1438`, HEAD `28a4ac8a`, clean):
`OK [1/5] clean tree`, `OK [2/5] remote parity 0/0 (HEAD == origin/main at 28a4ac8ae448)`,
`OK [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])`,
`OK [4/5] CI green on HEAD (run 48327252108 succeeded for 28a4ac8ae448)`,
`OK [5/5] tag v0.2.0 is free (no local or origin tag)`, exit **0**, no tag created, nothing pushed.

Fresh census at the final tip (`v0.1.0..28a4ac8a`): **205 non-merge** (feat=3, fix=33, docs=23, board=81,
evidence=8, ops=5, others 4, non_conventional=1; `sum_check=205`), 0 breaking subjects/footers,
`bump_rule=minor` → **v0.2.0 unchanged**. The +3 vs the 202 measured at `1163a8a3` is the docs correction plus
the two ops board commits. `RELEASE-CONSENSUS-015`'s input identity still holds: the advance touches none of
`.github/workflows/release.yml`, `.goreleaser.yaml`, `scripts/release.sh`, `docs/release.md`,
`docs/release/`, and the notes draft is still stale at 159 non-merge / feat=2.

Binding for the board row and this pass's record: candidate/tip = `28a4ac8ae448ad4398a333f0c2820db8fa741165`.
No tag, no Release object, no build, no notes edit, no worker.

## Evidence and execution correction

The earlier BOUND-VIA-ANCESTOR label is incorrect: run `3232417f` graded the version-preparation task `RELEASE-CONSENSUS-013` at `8ef869c1`, not the whole release candidate. The three non-bookkeeping paths changed since that judgment prevent treating it as a candidate-wide verdict. Likewise, the 7/11 battery at `b47b7d71` is historical negative evidence; its changed paths prevent calling it candidate-equivalent without further proof. Exact-candidate GitReins and a passing candidate-bound battery remain unverified.

The abbreviated 205-commit census above omitted categories: the actual helper output is feat 3, fix 33, chore 40, docs 23, test 7, style 1, other-conventional 97 and non-conventional 1, totaling 205. The 97 includes board 81, evidence 8, ops 5, wip 1, shim 1 and audit 1.

The mutation-order paragraph above was a plan, not a receipt: at the time of this correction, the evidence carrier had been pushed, but the proposed board refresh and ledger write had not been verified as completed. The board row still had the earlier `b84ea8cf` binding; a subsequent verified update or explicit incomplete report is required. CI for evidence carrier `64c2a19a7071fdaf6fb38f76a83044dc8c8d8f19` was in progress when checked; the green run for `28a4ac8a` does not certify that carrier.
