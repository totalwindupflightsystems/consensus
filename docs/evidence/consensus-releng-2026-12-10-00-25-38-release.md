# consensus releng satellite — tick `consensus-releng-2026-12-10-00-25-38`

Lane: `consensus-releng` (verify-only release satellite). Measured by tick
`consensus-releng-2026-12-10-00-25-38` at 2026-12-10T00:28Z (UTC, from `date -u`; the tick id's clock
component is UTC and agrees with it).
Product checkout: `/home/kara/totalwindupflightsystems/consensus` (canonical git root). The lane stand-in
`/home/kara/.hermes/stand-in/releng-lane/consensus` is not a Git root; it carries only a
`.coding-hermes/board` symlink into that checkout and is a carrier hint only.
Release-authority remote: `totalwindupflightsystems/consensus` (from `git remote get-url origin`, not the
folder name). Default branch `main` (`git ls-remote --symref origin HEAD` → `refs/heads/main`).

Board and tree reads were taken from the fetched `origin/main` tree
(`git show origin/main:…`). The canonical checkout HEAD is `50d12626`, behind `origin/main` by nine
commits; a verify-only pass must not fast-forward a shared checkout to inspect its newer tip.

## Decision

**NO CUT — carrier-only bounded carry.** No tag was created or moved, no Release object was created or
edited, no artifact was built, no release-notes file was edited, no worker was dispatched,
`WAVE_BUDGET=2` unused (both holding blockers are owner-side, so nothing in this lane's remit is
worker-executable).

The cut remains held by the same four decision gates as the previous fire — owner authorization, a
candidate-bound passing live battery, the tier-2 coverage ruling, and notes-consumption wiring — **not**
by a mechanical precondition: the repository's own preflight printed 5/5 and exited 0 at this exact
measured tip.

## Cheap-idle digest

Previous fire that published a carrier: tick `consensus-releng-2026-12-09-23-58-05`, artifact
`docs/evidence/consensus-releng-2026-12-09-23-58-05-release.md` at evidence commit `5df4db87`, board
carrier `a5de7ce4`, certified candidate `f4eeb511`.

This tick's digest (one whole-file board read of 610 rows from the fetched `origin/main` tree):

| digest attribute | value | vs previous fire |
|---|---|---|
| origin/main tip | `a5de7ce4e28d13afdfc5e3b03b2f1c3fcb4f791f` | moved (+2: the previous fire's own evidence + board carriers) |
| pending rows | 24 | identical set |
| blocked rows | 2 (`RELEASE-CONSENSUS-012`, `RELEASE-CONSENSUS-014`) | identical |
| in-progress claims | 1 (`README-16`, `worker_status=pending`) | identical |
| newest `defer_review_by` | 2026-12-21 (not passed; today 2026-12-10 UTC) | identical |
| newest `events.jsonl` line count | 1533 lines, newest numeric id 1523 | +1 (previous fire's own audit event) |
| board rows parsed | 610 → 610, 0 unparsable, 0 added / 0 removed / 0 status or defer changes | identical |

`scripts/cheap-idle-digest.py <repo> 0e3da9e8 a5de7ce4` classified the pair as **CARRIER-ONLY**
(product-path delta 0, rows identical, no expired review) and stated the trigger's own tip definition
governs the exit: the trigger keys on the `origin/main` SHA, which moved, so this pass ran the bounded
carry sweep (preflight + exact-SHA CI + row refresh) instead of a first-turn exit. The tick id appears in
no carrier commit (`git log --all --format='%h %s%n%b' | grep -c 2026-12-10-00-25-38` → 0), so this is the
first fire of this tick, not a re-fire.

Movement `0e3da9e8..a5de7ce4` (2 commits, both the previous fire's own bookkeeping carriers):

| commit | subject | paths | class |
|---|---|---|---|
| `5df4db87` | `docs(releng): consensus-releng-2026-12-09-23-58-05 readiness refresh — NO CUT carried` | `docs/evidence/consensus-releng-2026-12-09-23-58-05-release.md` | lane evidence |
| `a5de7ce4` | `board(releng): refresh RELEASE-CONSENSUS-014 — consensus-releng-2026-12-09-23-58-05 NO CUT carry` | `.coding-hermes/board/{tasks,events}.jsonl` | board |

Product-path delta `f4eeb511..a5de7ce4` (excluding `.coding-hermes`, `.gitreins`, `releng`, `reports`,
`docs/evidence`): **0 paths**. The complete changed-file set for that range is the two board JSONL files
plus five `docs/evidence/consensus-releng-*-release.md` predecessors. Zero shipped paths means the
completed SHA-bound measurements are carried, not re-derived; no re-census was owed. A fresh census was
taken anyway so this record quotes a current number rather than a stale one.

## Carried and fresh measurements

| measurement | value | basis |
|---|---|---|
| certified product SHA | `f4eeb511a060ce2bade23357f765965cc8dbccf3` | predecessor render 2026-12-09T18:15Z; product-path delta to this tip 0 paths |
| product-path delta `f4eeb511..a5de7ce4` (fresh) | **0 paths** (excluding `.coding-hermes`, `.gitreins`, `releng`, `reports`, `docs/evidence`) | `git diff --name-only` this pass |
| census `v0.1.0..a5de7ce4` (fresh) | 229 non-merge, feat=3, fix=33, 0 breaking subjects, 0 breaking footers; `sum_check=229==229` | skill script `conventional-commit-census.py` |
| prefix census of that range | board 91 / chore 41 / docs 34 / fix 33 / feat 3 / test 7 / evidence 8 / ops 7 / style 1 / shim 1 / audit 1 / wip 1 / non-conventional 1 | same helper |
| proposed bump if authorized | minor → `v0.2.0` (mechanical `bump_rule` only, not a decision) | 3 feat, 33 fix, 0 breaking |
| `VERSION` / newest CHANGELOG heading | `0.2.0` / `[0.2.0]` | driver gate 3 |
| prior live battery | `b47b7d71`, 7 pass / 4 fail, 3-path product delta to this tip | candidate-adjacent negative evidence, not a passing gate |
| tier-2 verdict | `.gitreins/history/2026-12-08/3232417f/verdict.json`: `passed=true`, `pass_class=judged`, `tier2_skipped=false`, graded commit `8ef869c1` | on-disk history; ancestor of tip with a 3-path product delta → BOUND-VIA-ANCESTOR, not exact-candidate |
| curated notes draft | `docs/release/v0.2.0-notes.md`, 6490 bytes, present at the tip | existence check in the measured tree |
| forge releases / tags | exactly one Release (`v0.1.0`, published 2026-12-01T20:10:52Z); remote tags `v0.1.0` (+ peeled `01487c24`) | `gh release list`, `git ls-remote --tags` |

The census delta of +2 against the predecessor's 227 is exactly the predecessor fire's two bookkeeping
carriers; no product commit entered the range.

## Mechanical gate state at the measured tip `a5de7ce4` (fresh this pass)

Executed the repository's own preflight driver (`scripts/release.sh`, five ordered fail-closed checks) in
its documented dry-run mode from an isolated detached worktree at the exact tip
(`/home/kara/.hermes/cache/scratch/releng-wt-0025`, `git status --porcelain` empty before the run). A
pre-run contention census (`scripts/contention-census.sh`) found only the probe-target server processes
holding cwd on the checkout and no runner (no guard, test binary, or build) owning it; the checkout was
quiet.

| # | gate | receipt printed by the driver |
|---|---|---|
| 1 | tree clean | `OK  [1/5] clean tree` |
| 2 | remote parity 0/0 | `OK  [2/5] remote parity 0/0 (HEAD == origin/main at a5de7ce4e28d)` |
| 3 | VERSION == newest CHANGELOG heading | `OK  [3/5] VERSION (0.2.0) matches newest CHANGELOG heading ([0.2.0])` |
| 4 | CI green on HEAD | `OK  [4/5] CI green on HEAD (run 48436622144 succeeded for a5de7ce4e28d)` |
| 5 | tag collision | `OK  [5/5] tag v0.2.0 is free (no local or origin tag)` |

Driver verdict: `Preflight passed … release v0.2.0 is ready to cut.` Exit status captured directly
(`EXIT=0`). The driver printed the operator's annotated-tag command; it is deliberately not reproduced
here, and the dry run created no tag and pushed nothing. The dry-run probe reads shared tracking refs but
was authorized by the previous pass's identical probe and left the worktree clean.

Exact-SHA CI on `a5de7ce4` (run `48436622144`, `push`, `CI`, completed) read through
`gh api repos/totalwindupflightsystems/consensus/commits/a5de7ce4…/check-runs`: **13 check-runs —
11 success, 2 skipped, 0 failure, 0 pending.**

| check-run | conclusion |
|---|---|
| Build & Test | success |
| GolangCI-Lint | success |
| Postgres Integration | success |
| GitReins Guard (Tier 1) | success |
| GoReleaser Config | success |
| Build (linux/amd64) | success |
| Build (linux/arm64) | success |
| Build (darwin/amd64) | success |
| Build (darwin/arm64) | success |
| Build (windows/amd64) | success |
| Docker Build & Push | success |
| E2E (Real LLM) | skipped |
| GitReins Evaluator (Tier 2) | skipped |

The two skips are the standing coverage gaps this lane already tracks (the E2E real-LLM cell and the
hosted tier-2 evaluator do not run on push); they are carried as gates (b) and (c) below, not as green.

## Decision gates a–d re-measured

**(a) Owner authorization — UNMET.** A whole-file actor census over `events.jsonl` returns
`foreman` 1269, `worker` 29, `qa` 17, `consensus-ops` 12, `stand-in-pm` 11, `releng` 9,
`foreman:consensus` 9, `consensus-releng` 8, plus smaller lanes; the newest three events are
`1521` (consensus-ops, OPS-CONSENSUS-2 re-measurement), `1522` and `1523` (this lane's own NO-CUT audit
events). No owner-class actor grants a v0.2.0 cut; the only owner-scoped ack on record remains the
historical `v0.1.0`-scoped event.

**(b) Candidate-bound passing live battery — UNMET.** `SCN-CONSENSUS-037..040` all remain `pending` with
`updated_at` untouched since the 2026-12-09T03:43Z harvest (s2_read_file, s5_containment, s9_compaction,
s15_task_completion live failures). The newest candidate-adjacent live battery remains the 2026-12-08
`b47b7d71` run at 7 pass / 4 fail, with a 3-path product delta to this tip
(`docs/runbooks/README.md`, `docs/runbooks/sidecar-liveness.md`, `scripts/check-sidecar-liveness.sh`) — it
is negative candidate-adjacent evidence, not a passing candidate-bound gate.

**(c) Tier-2 coverage ruling — owner-gated, blocked.** Verdict `3232417f` (`passed=true`,
`pass_class=judged`, `tier2_skipped=false`) was graded at `8ef869c1`; the product-path delta
`8ef869c1..a5de7ce4` is the same 3 paths, so the PASS is **BOUND-VIA-ANCESTOR**, not exact-candidate. The
ungraded-coverage debt is owned by blocked `RELEASE-CONSENSUS-012`; this pass does not transfer the
ancestor verdict.

**(d) Notes-consumption wiring — UNMET.** `docs/release/v0.2.0-notes.md` (6490 bytes) exists at the tip,
but the publish path does not consume it: grep for the notes artifact returns 0 hits in `.goreleaser.yaml`,
`.github/workflows/release.yml`, `scripts/release.sh`, and `docs/release.md`. Owned by pending
`RELEASE-CONSENSUS-015`.

Version prep `RELEASE-CONSENSUS-013` remains `complete`; the cut contract `RELEASE-CONSENSUS-014` remains
`blocked` and carries `DO NOT RE-DISPATCH`.

## Forge state

| surface | value |
|---|---|
| Releases | one: `consensus v0.1.0` (Latest), published 2026-12-01T20:10:52Z |
| remote tags | `v0.1.0` → `9541a9ff` (annotated; peels to `01487c24`) |
| `v0.2.0` | absent locally and on origin (driver gate 5; `git tag -l`, `git ls-remote --tags`) |
| tag moves this pass | none |

## Writes this pass

1. **This evidence artifact** — `docs/evidence/consensus-releng-2026-12-10-00-25-38-release.md`, committed
   from the isolated worktree and pushed before the board write.
2. **Board row `RELEASE-CONSENSUS-014`** — appended note (status stays `blocked`); the note carries the
   digest, the carried candidate binding `f4eeb511` at tip `a5de7ce4`, the 5/5 preflight, run
   `48436622144`, the census, and the four gate findings.
3. **Board audit event** — `boardctl event` on `RELEASE-CONSENSUS-014`, `type=audit`,
   `actor=consensus-releng`, event `1524`.

Every write is read back from the pushed `origin/main` tree before delivery. No sequence asks for
approval of a mutating command; the operator's tag command stays in the driver, not in this record.

## Carried, not closed

Gates (a) and (c) are owner-side; gate (c) additionally waits on `RELEASE-CONSENSUS-012`. Gates (b) and
(d) have their owning rows pending — this lane files nothing new, because a row per gate already exists
and a duplicate would re-dispatch the same work. The cut contract stays `blocked` (never `complete`: its
entire evidence is hosted CI, a tag, and published assets, and the completion gate refuses a hosted run
id).
