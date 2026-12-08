# consensus-releng 2026-12-08-04-47-16 — v0.2.0 readiness sweep: NOT READY TO CUT (version surfaces still 0.1.0)

Measured by tick `consensus-releng-2026-12-08-04-47-16`. Lane: `consensus-releng`
(scheduler lane, cooldown 86400s, namespace `releases`, delivery
`telegram:-1003310984808:118900`). Mode: readiness sweep + board filing. No tag was
created, moved, or deleted by this pass.

## Identity

| item | value |
|---|---|
| product root | `/home/kara/totalwindupflightsystems/consensus` (resolved from the lane stand-in's `.coding-hermes/board` symlink) |
| remote | `origin` = `https://github.com/totalwindupflightsystems/consensus.git` |
| default branch | `main` |
| candidate tip | `d995366058aaffdb71587496eccb4d000937795e` (`origin/main` after `git fetch --tags`) |
| working tree | clean (`git status --porcelain` empty), parity 0/0 |
| prior certified release | `v0.1.0` (annotated object `9541a9ff11c71f9bf24a10b314fb4ded43e1e8ac`), peeled `01487c2448ec778d6f7e5832beccf9f2fbb0f341` |

## Semver census — `v0.1.0..d9953660`

Run through the packaged classifier (`scripts/conventional-commit-census.py`), not a
hand-rolled inline pass. Buckets reconcile to the non-merge total.

```
range=v0.1.0..d995366058aaffdb71587496eccb4d000937795e
non_merge_total=159
  feat=2  fix=33  chore=37  docs=11  test=7  style=1
  other_conventional=67   (board=55, evidence=8, wip=1, ops=1, shim=1, audit=1)
  non_conventional=1
  sum_check=159 (must equal 159)
breaking_subjects=0  breaking_footers=0
bump_rule=minor
```

Judge by changed paths, not subjects: 113 product/documentation paths moved between the
shipped tag and the tip (board/`.gitreins` excluded):

```
65 internal/   16 docs/   14 scripts/   9 specs/   4 demo/
 1 cmd/   1 README.md   1 docker-compose.prod.yml   1 .github/   1 skills/
```

Sample of material subjects that ship behaviour: `fix(INT-CI-017)` write-contention
retries (×5), `fix(store)` sqlite self-contention on the planning path,
`fix(SCN-CONSENSUS-030..036)` provider-shape/parse/migration fixes,
`feat(DF-CONSENSUS-082)` operator-visible checksum normalization, `feat(SCN-CONSENSUS-005)`
s10 MCP tool-call scenario, `fix(release)` tag-collision refusal.

Verdict: **minor** — the next cut is `v0.2.0`. No breaking marker in either structural
position, so no major bump is proposed.

## Preflight probe — the repository's own driver, read-only dry-run

Released tooling inventory (repository-owned, used instead of `gh release create`):
`scripts/release.sh` (five gates: clean tree, remote parity, VERSION-vs-CHANGELOG,
exact-SHA CI, tag collision), `.github/workflows/release.yml` (fires on `v*` tags),
`docs/release.md` (cut procedure), `docs/release/<version>-notes.md` (curated notes).

Read-only dry-run at the candidate:

```
OK  [1/5] clean tree
OK  [2/5] remote parity 0/0 (HEAD == origin/main at d995366058aa)
OK  [3/5] VERSION (0.1.0) matches newest CHANGELOG heading ([0.1.0])
OK  [4/5] CI green on HEAD (run 47970325201 succeeded for d995366058aa)
REFUSED: check 'tag collision' failed — tag v0.1.0 already exists locally.
```

Four of five gates hold at the live tip. The refusal is the version-prep blocker, not a
product defect: VERSION and the newest CHANGELOG heading both still name the shipped
`0.1.0`, so the driver can only resolve a cut for a tag that already exists. Note that
gate `[3/5]` is a **tautology at this tree** — it compares the version to a changelog
written for that same version and would pass on any tree — so it is not evidence that
`0.2.0` surfaces are prepared. They are not: `CHANGELOG.md` carries exactly one release
heading (`## [0.1.0] — 2026-10-27`), there is no `[Unreleased]` section to promote, and
`docs/release/` holds only `v0.1.0-notes.md`.

## Gate table at the candidate

| # | gate | receipt | result |
|---|---|---|---|
| 1 | clean tree | `git status --porcelain` empty | PASS |
| 2 | parity 0/0 | HEAD == `origin/main` = `d9953660` | PASS |
| 3 | version surfaces for the NEXT cut | VERSION `0.1.0`, CHANGELOG newest `[0.1.0]`, no `v0.2.0` notes | **FAIL (prep missing)** |
| 4 | exact-SHA hosted CI | run `47970325201` (`CI`) completed `success` on `d9953660`, 2026-12-08T02:22:50Z | PASS |
| 5 | tag collision | `v0.1.0` exists local + origin; `v0.2.0` free | PASS for v0.2.0; the driver refuses because VERSION is stale |
| 6 | GitReins tier-2 | BOUND-VIA-ANCESTOR: verdict `.gitreins/history/2026-12-07/0ddf47c5` (task `CHORE-RELEASE-011-TEST`) `passed=true`, `pass_class=judged`, graded commit `6fc80ce2`; product-path delta `6fc80ce2..tip` = **0 paths** | PASS (ancestor-bound); RELEASE-CONSENSUS-012 keeps the class MIXED pending an owner ruling |
| 7 | dogfood binding | newest real-use run 2026-11-27 @ `4454ee73`; product-path delta `4454ee73..tip` = **145 paths** | **UNBOUND — not credited** |
| 8 | cut authorization | no board row authorizes a `v0.2.0` cut; the only owner words on record (2026-11-29, quoted in RELEASE-CONSENSUS-3) authorized the `v0.1.0` cut | **ABSENT** |
| 9 | publisher trigger | `release.yml` `on: push: tags: v*` | PASS (a tag push would fire it) |

Gates 1/2/4/6 were measured this pass. Gate 3 fails by absence. Gate 7 is a real
measurement of staleness, not a re-inherited label: the delta is 145 product paths, so the
11-27 battery describes a tree the candidate no longer is. The 11-27 dogfood also recorded
a 🔴 DOES-NOT-DELIVER on the approval-gate surface; that mechanism's row
(`SCN-CONSENSUS-026`) is `complete`, so it is not carried as an open product blocker — but
it is also not replaced by any evidence binding this candidate.

## Order of blockers (driver gate order, not importance)

1. **Mechanical, worker-closable**: version prep absent (gate 3). `VERSION`, the promoted
   CHANGELOG section, and `docs/release/v0.2.0-notes.md` must name `0.2.0` and carry the
   159-commit range's material classes. Until then no driver invocation can pass, whatever
   the authorization says. Filed as **RELEASE-CONSENSUS-013** (pending, dispatchable).
2. **Evidence**: no dogfood binds the candidate (gate 7, 145 paths stale). Re-running the
   real-use scenarios is the dogfood lane's work and is a precondition named on the cut row;
   it is not a code defect and no new row is filed for it.
3. **Authorization**: no board row authorizes the `v0.2.0` cut (gate 8). The 2026-11-29
   owner statement — "go make the release — we have a release manager, I'll let the release
   manager work" — was quoted as the authority for `v0.1.0` only. Whether it stands as a
   delegation for later cuts is an owner decision, and one this lane does not self-grant.
   Filed as **RELEASE-CONSENSUS-014**, parked `blocked`, DO NOT RE-DISPATCH.

## Known issues material for the `v0.2.0` notes (mandatory section)

Open findings in the 159-commit range that the notes section must carry, each measured from
the committed board at `d9953660`:

- `README-16` (P4, in_progress): README demo command fails at tip; the proof block was
  re-captured at a passing run but the byte-for-byte arm is still open.
- `OPS-CONSENSUS-2` (P2): the live sidecar artifact trails main by hundreds of commits
  (deployment staleness, not a build defect).
- `RELEASE-CONSENSUS-012`: tier-2 coverage-ungraded leg recurs at candidate grading;
  owner-gated, keeps the tier-2 gate class MIXED.
- QA/harness class (`QA-CONSENSUS-040/041/052/053`, `DF-CONSENSUS-071`, `DF-CONSENSUS-52`):
  battery cells that cannot pass on a clean agent for toolchain/environment reasons.
- `REVIEW-CONSENSUS-9` (P3): cross-vendor A2A interop absent.

No P0/P1 product defect is open against the candidate.

## Decision

**NOT READY TO CUT — ready to PREP.** The product tree is green on its exact-SHA CI and
carries a minor-bump range; what it lacks is a version surface written for `0.2.0` and an
authorization naming this cut. Recommendation: dispatch the prep row; the cut row stays
parked until the owner rules and a dogfood binds the candidate.

Wave budget 2: **UNUSED** — this lane verifies and files; it does not author version
surfaces.

## Mutations in order

1. Artifact carrier: this file.
2. Board carrier: rows `RELEASE-CONSENSUS-013` (create, pending) and
   `RELEASE-CONSENSUS-014` (create, blocked).
3. Ledger record (DuckBrain, namespace `releases`).
4. Delivery to the lane's Telegram thread.

## Rule-fired line

Gates measured, not inherited (readiness-pass discipline); blockers ordered by the driver's
own gate order so the worker-closable one leads; dogfood not credited across a 145-path
delta; a carried tier-2 verdict labelled BOUND-VIA-ANCESTOR with both SHAs and the empty
product-path set; no tag created or moved in a verify-only pass.
