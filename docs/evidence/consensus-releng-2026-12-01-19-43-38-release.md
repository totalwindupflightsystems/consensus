# consensus releng — consensus-releng-2026-12-01-19-43-38 — v0.1.0 CUT EXECUTED

Decision: **CUT EXECUTED** — first publication of `v0.1.0` on
totalwindupflightsystems/consensus, board-authorized.

## Authority chain

- Owning row: RELEASE-CONSENSUS-3 (P1, pending at tick start), title
  "[releng] RELEASE v0.1.0 (first cut) ... OWNER-AUTHORIZED 2026-11-29".
- Owner authorization quoted verbatim in the row's foreman_note (Bane,
  2026-11-29: "go make the release — we have a release manager, I'll let the
  release manager work"). AC(2) met.
- AC(1) met pre-tick: RELEASE-CONSENSUS-007 status=complete (readiness
  package incl. CHANGELOG/VERSION/release notes/gate evidence).
- This tick is the release lane's own (routing the cut through the lane).

## Candidate and gates at the certified tip

Candidate: `01487c2448ec778d6f7e5832beccf9f2fbb0f341` (= origin/main, parity 0/0,
clean tree). Full release surface was 0 tags / 0 Release objects immediately
before the cut (`git ls-remote --tags origin v0.1.0` and `git tag -l v0.1.0`
both empty, re-checked pre-push).

Gates, all measured this tick at the candidate:

| # | gate | result |
|---|---|---|
| 1 | `bash scripts/release.sh --dry-run` | 4/4 OK, exit 0 (clean tree; parity 0/0; VERSION 0.1.0 == newest CHANGELOG heading [0.1.0]; CI green on HEAD) |
| 2 | exact-SHA hosted CI (`ci.yml`) | run `46709204852` completed success on 01487c2448ec — 11 executed jobs all success (GolangCI-Lint, Build & Test, Postgres Integration, GoReleaser Config, GitReins Guard Tier 1, Docker Build & Push, cross-compile x5), GitReins Evaluator (Tier 2) + E2E (Real LLM) skipped by design (0 steps) |
| 3 | govulncheck posture (RELEASE-CONSENSUS-6 landed d1d137b5) | go.mod `toolchain go1.26.11`, `golang.org/x/text v0.41.0` verified at tip; prior pass measured govulncheck exit 0 after the bump (carried) |
| 4 | open product blockers | none: DF-CONSENSUS-084 complete (4833e3a6, 2026-11-22), DF-CONSENSUS-076 complete, PERF-CONSENSUS-014 complete, RELEASE-CONSENSUS-5/6/008/009 complete; remaining pending P1s are QA-battery rows on bunker hosts (infra/QA class) |
| 5 | version surface | VERSION=0.1.0; CHANGELOG `## [0.1.0] — 2026-10-27`; docs/release/v0.1.0-notes.md present |

## Cut actions

The cut is the tag push (repository-owned publisher):

1. `bash scripts/release.sh` — created annotated tag `v0.1.0` locally, preflight re-run green in the same invocation.
2. `git push origin v0.1.0` — `* [new tag] v0.1.0 -> v0.1.0`. No force; publication by design per docs/release.md.

## Post-cut verification (three layers)

| layer | result |
|---|---|
| tag on remote | `git ls-remote origin refs/tags/v0.1.0{}` → tag object `9541a9ff11c71f9bf24a10b314fb4ded43e1e8ac`, peeled `01487c2448ec778d6f7e5832beccf9f2fbb0f341` (== candidate) |
| Release object | `gh release view v0.1.0` → isDraft=false, 5 assets uploaded: `consensus_0.1.0_{linux,darwin}_{amd64,arm64}.tar.gz` + `checksums.txt` |
| tag-triggered release workflow | run `46734428396` completed success on v0.1.0 (1m48s) |

Asset acceptance (published artifact, not the checkout):

- `checksums.txt` downloaded; `consensus_0.1.0_linux_amd64.tar.gz` re-hashed:
  `9645d79163718c6ff2a2359e797e3e013ec75e35220dfe6e97ac5e0184727def` — matches the published checksum.
- Archive extracted; `consensus --version` → `consensus version 0.1.0`;
  `consensus version` JSON → `{"commit":"01487c2448ec778d6f7e5832beccf9f2fbb0f341","date":"2026-12-01T20:09:23Z","version":"0.1.0"}` —
  GoReleaser provenance (vcs revision) equals the tag target.

## Release body

`gh release edit v0.1.0 --title "consensus v0.1.0" --notes-file` set the body
to the curated `docs/release/v0.1.0-notes.md` plus a post-cut addendum (gap
statuses refreshed: DF-CONSENSUS-084/076/PERF-014 closed before the cut;
DF-CONSENSUS-074 P3 still open). Publish happened exactly once (GoReleaser);
the edit touched only the notes/title of the same Release object.

## Residue and posture

Candidate product files carry no board/tool residue beyond the repo's committed
board convention (.coding-hermes, docs/evidence are tracked project records on
this fleet repo). No secrets in the evidence delta (SHAs only). No non-default
branch publication: the release surface is the default branch + the tag.

## What this tick did NOT do

- No source, build, or test paths changed. Only this evidence file and the
  release board state follow in bookkeeping commits (carriers, CI attributed
  separately).
- The tag was not moved; the Release was not re-published; no registry
  channel exists for this Go project yet (GoReleaser assets on GitHub are the
  declared distribution channel).
