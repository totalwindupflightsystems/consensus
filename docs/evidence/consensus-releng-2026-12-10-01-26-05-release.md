# consensus releng satellite — tick `consensus-releng-2026-12-10-01-26-05`

Lane: `consensus-releng` (verify-only release satellite). Measured at 2026-12-10T01:34Z (UTC, `date -u`);
the tick id's clock component is UTC and agrees with it.

Product checkout `/home/kara/totalwindupflightsystems/consensus` (`/home/kara/consensus` is a symlink to
it). Release-authority remote `totalwindupflightsystems/consensus` (from `git remote get-url origin`, not
the folder name); default branch `main`. The lane stand-in
`/home/kara/.hermes/stand-in/releng-lane/consensus` is not a Git root — it carries only a
`.coding-hermes/board` symlink into the checkout and is a carrier hint only.

All board and tree reads are from the fetched `origin/main` tree at `1f5752e1`.

## Decision

**NO CUT — carrier-only bounded carry.** No tag created or moved, no Release object created or edited, no
artifact built, no release-notes file edited, no worker dispatched (`WAVE_BUDGET=2` unused: both holding
blockers are owner-side, so nothing in this lane's remit is worker-executable).

The cut remains held by the same four decision gates as every fire in this window — owner authorization, a
candidate-bound passing live battery, the tier-2 coverage ruling, and notes-consumption wiring — **not** by
a mechanical precondition: the repository's own preflight printed 5/5 and exited 0 at this exact tip.

## Cheap-idle digest

Predecessor that published carriers: tick `consensus-releng-2026-12-10-00-58-40`, evidence commits
`2b52d809` (initial) and `1f5752e1` (revised artifact + board refresh), measured tip `fe1c098b`,
certified candidate `f4eeb511`.

This tick's digest (one whole-file board read of 610 rows from the fetched `origin/main` tree,
`scripts/cheap-idle-digest.py . fe1c098b origin/main`):

| digest attribute | value | vs predecessor |
|---|---|---|
| origin/main tip | `1f5752e15c5298c2f01d7a7c4e948e24fe1e2f7a` | moved (+2: the predecessor's own evidence + board carriers) |
| product-path delta | **0 paths** | unchanged |
| pending rows | 24 | identical set |
| blocked rows | 2 (`RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014`) | identical |
| in-progress claims | 1 (`README-16`, unchanged since 2026-12-06T14:42Z) | identical |
| newest `defer_review_by` | 2026-12-21 (not passed; today 2026-12-10 UTC) | identical |
| board rows parsed | 610 → 610, 0 unparsable, 0 added / removed / status / defer changes | identical |
| events.jsonl lines | 1535 → 1536 | +1 (predecessor's own audit event) |

The helper classified the pair **CARRIER-ONLY** and explicitly left the exit to the trigger's own tip
definition. The trigger keys the digest on the `origin/main` SHA, which moved, so this pass ran the bounded
carry sweep rather than a first-turn exit.

Movement `fe1c098b..1f5752e1` (2 commits, both the predecessor's own):

| commit | subject | paths | class |
|---|---|---|---|
| `2b52d809` | predecessor readiness evidence | `docs/evidence/consensus-releng-2026-12-10-00-58-40-release.md` | evidence |
| `1f5752e1` | `board(releng): refresh RELEASE-CONSENSUS-014 for no-cut review` | `.coding-hermes/board/{tasks,events}.jsonl`, same evidence file (revision) | board |

Product-path delta over that pair (excluding `.coding-hermes`, `.gitreins`, `releng`, `reports`,
`docs/evidence`): **0 paths**.

This tick id appears in no ref (`git log --all --format='%h %s%n%b' | grep -c 2026-12-10-01-26-05` → 0), so
this is the first fire of this tick, not a re-fire.

## Carried and fresh measurements

| measurement | value | basis |
|---|---|---|
| certified product SHA | `f4eeb511a060ce2bade23357f765965cc8dbccf3` | predecessor render; `git merge-base --is-ancestor` confirms it is an ancestor of this tip |
| product-path delta `f4eeb511..1f5752e1` | **0 paths** (changed: 2 board files + 8 evidence files only) | `git diff --name-only` with the five structural exclusions, this pass |
| census `v0.1.0..1f5752e1` (fresh) | 235 non-merge, feat=3, fix=33, 0 breaking subjects, 0 breaking footers; `sum_check=235==235` | skill script `conventional-commit-census.py` |
| prefix census of that range | chore 41 / docs 37 / fix 33 / feat 3 / test 7 / style 1 / non-conventional 1; unrecognized types board 94 / evidence 8 / ops 7 / wip 1 / shim 1 / audit 1 | same helper |
| proposed bump if authorized | minor → `v0.2.0` (mechanical `bump_rule` only, not a decision) | 3 feat, 33 fix, 0 breaking |
| `VERSION` / newest CHANGELOG heading | `0.2.0` / `[0.2.0]` | driver gate 3 |
| prior live battery | `b47b7d71` (2026-12-08), 7 pass / 4 fail, 3-path product delta (`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`) | candidate-adjacent negative evidence, not a passing gate |
| tier-2 verdict | `.gitreins/history/2026-12-08/3232417f/verdict.json`: `passed=true`, `pass_class=judged`, `tier2_skipped=false`, graded commit `8ef869c1ceb20447299411f9cba4760d75ecdec5` | ancestor with the same 3-path product delta → BOUND-VIA-ANCESTOR |
| curated notes draft | `docs/release/v0.2.0-notes.md`, 6490 bytes, present at the tip | `git cat-file -s` on the measured tree |
| forge releases / tags | exactly one Release (`v0.1.0`, published 2026-12-01T20:10:52Z, non-draft, non-prerelease); remote tags `v0.1.0` → `9541a9ff` (annotated, peels `01487c24`) | `gh release list`, `git ls-remote --tags` |

The census delta of +2 against the predecessor's 233 is exactly the predecessor's two bookkeeping carriers;
no product commit entered the range.

## Mechanical gate state at the measured tip (fresh this pass)

Executed the repository's own preflight driver (`scripts/release.sh`, five ordered fail-closed checks) in
its documented `--dry-run` mode from an isolated detached worktree at the exact tip
(`/home/kara/.hermes/cache/scratch/releng-wt-0126`, `git status --porcelain` empty before the run).

A pre-run contention census (`scripts/contention-census.sh`) reported only this pass's own shell tree
holding the checkout cwd and **no runner** (guard, test, build) naming it; the newest wave manifest
(`consensus-foreman-2026-12-09-03-29-35`, mtime 2026-12-08T22:44:48) names no worktree. The checkout was quiet.

| # | gate | receipt printed by the driver |
|---|---|---|
| 1 | tree clean | `OK  [1/5] clean tree` |
| 2 | remote parity 0/0 | `OK  [2/5] remote parity 0/0 (HEAD == origin/main at 1f5752e15c52)` |
| 3 | VERSION == newest CHANGELOG heading | `OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])` |
| 4 | CI green on HEAD | `OK  [4/5] CI green on HEAD (run 48445911776 succeeded for 1f5752e15c52)` |
| 5 | tag collision | `OK  [5/5] tag v0.2.0 is free (no local or origin tag)` |

Driver verdict: `Preflight passed for totalwindupflightsystems/consensus @ 1f5752e15c52 — release v0.2.0 is
ready to cut.` Exit status captured directly (`EXIT=0`), not through a pipe. The dry run created no tag and
pushed nothing; the printed operator tag command is deliberately not reproduced in this record.

Exact-SHA CI on `1f5752e1` read through
`gh api repos/totalwindupflightsystems/consensus/commits/1f5752e1…/check-runs`: **13 check-runs — 11
success, 2 skipped, 0 failure, 0 pending.** The two skips are the standing coverage gaps this lane already
tracks: `E2E (Real LLM)` and `GitReins Evaluator (Tier 2)`.

Success arms: Build & Test, GolangCI-Lint, Postgres Integration, GitReins Guard (Tier 1), GoReleaser Config,
Build (linux/amd64), Build (linux/arm64), Build (darwin/amd64), Build (darwin/arm64), Build
(windows/amd64), Docker Build & Push.

## Decision gates a–d re-measured

**(a) Owner authorization — UNMET.** A whole-file owner-class scan of `events.jsonl` returns exactly one
owner-class record: event `1311` (2026-11-29T23:25:46Z, actor `owner-rulings-apply`), scoped to
`RELEASE-CONSENSUS-3` — the v0.1.0 cut. No v0.2.0-era ruling exists; the newest events are this lane's and
sibling lanes' bookkeeping, and this tick carries no owner word.

**(b) Candidate-bound passing live battery — UNMET.** `SCN-CONSENSUS-037..040` all remain `pending` with
`updated_at` untouched since the 2026-12-09T03:43Z harvest, and all four resolution worktrees
(`consensus-SCN-CONSENSUS-037..040`) stand at base `1fede6b0`, clean, 0 commits ahead of that base. That
does not prove whether a worker is active. The newest candidate-adjacent live battery remains the
2026-12-08 `b47b7d71` run at 7 pass / 4 fail, whose product-path delta to this tip is the same 3 paths.
Negative candidate-adjacent evidence, not a passing candidate-bound gate.

**(c) Tier-2 coverage ruling — owner-gated, blocked.** Verdict `3232417f` (`passed=true`,
`pass_class=judged`, `tier2_skipped=false`) was graded at `8ef869c1`; the product-path delta
`8ef869c1..1f5752e1` is unchanged at those 3 paths, so the PASS is **BOUND-VIA-ANCESTOR**, not
exact-candidate. The coverage debt is owned by blocked `RELEASE-CONSENSUS-012`; this pass does not transfer
the ancestor verdict.

**(d) Notes-consumption wiring — UNMET.** `docs/release/v0.2.0-notes.md` (6490 bytes) exists at the tip, but
no publish surface names it: `grep -c 'v0.2.0-notes'` returns 0 for `.goreleaser.yaml`,
`.github/workflows/release.yml`, `scripts/release.sh`, and `docs/release.md`. Owned by pending
`RELEASE-CONSENSUS-015`.

Version prep `RELEASE-CONSENSUS-013` remains `complete`; the cut contract `RELEASE-CONSENSUS-014` remains
`blocked` and carries `DO NOT RE-DISPATCH`.

## Forge state

| surface | value |
|---|---|
| Releases | one: `consensus v0.1.0`, published 2026-12-01T20:10:52Z |
| remote tags | `v0.1.0` → `9541a9ff` (annotated; peels to `01487c24`) |
| `v0.2.0` | absent locally and on origin (driver gate 5) |
| tag moves this pass | none |

## Write plan at drafting time

1. **Evidence artifact** — `docs/evidence/consensus-releng-2026-12-10-01-26-05-release.md`, committed
   from the isolated worktree by explicit path and pushed before the board write.
2. **Board row `RELEASE-CONSENSUS-014`** — appended note (status stays `blocked`); the note carries the
   digest, the carried candidate binding `f4eeb511` at tip `1f5752e1`, the 5/5 preflight, run `48445911776`,
   the census, and the four gate findings.
3. **Board audit event** — `boardctl event` on `RELEASE-CONSENSUS-014`, `type=audit`, `actor=consensus-releng`.
4. **Durable ledger record** `"/releases/consensus/consensus-releng-2026-12-10-01-26-05-pass1"`, domain
   `event`, namespace `consensus` — **PLANNED at drafting time**, minted only after the carriers land and
   read back. Then delivery to the lane thread resolved live from the scheduler API row `consensus-releng`
   (`telegram:-1003310984808:118900`, deliver_mode `link`).

Every write is read back from the pushed `origin/main` tree before delivery.

## Carried, not closed

Gates (a) and (c) are owner-side; gate (c) additionally waits on `RELEASE-CONSENSUS-012`. Gates (b) and (d)
have owning rows pending — this lane files nothing new, because a row per gate already exists and a
duplicate would re-dispatch the same work. The cut contract stays `blocked` (never `complete`: its entire
evidence is hosted CI, a tag and published assets, and the completion gate refuses a hosted run id).

No new release findings this pass: the board is byte-identical in row content to the predecessor's read, so
the curated-notes Known-issues material is unchanged (newest entries remain `QA-CONSENSUS-055` docker cells
and `QA-CONSENSUS-27-R2` collection escalation).

Lane cadence context (owner-configured surface, not filed as worker work): `git log origin/main
--since=24.hours` carries **40 releng-subject carrier commits** in the window, and this is at least the
twentieth distinct `consensus-releng` tick id to publish carriers, against a previously reported 86400s
cooldown. This measures carrier-producing commits, not all fires; gate stability for every one was not
checked.
