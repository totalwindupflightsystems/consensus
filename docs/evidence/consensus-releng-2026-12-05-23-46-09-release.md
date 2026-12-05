# consensus-releng 2026-12-05-23-46-09 — RELEASE-CONSENSUS-010: certify shipped v0.1.0 release gates at the peeled SHA

Purpose: certify the release gates of the shipped tag `v0.1.0` at its peeled commit. This row was filed by the consensus card manager on 2026-12-05 from the goal-card judge rejection of `t_3eeb61cf` (Ship v0.1.0), because the release preflight and the advisory scan were never measured at the shipped SHA — earlier certifications ran at 7a618fd9 (11-21) and 55a4365d (11-27).

**SHA under test:** `01487c2448ec778d6f7e5832beccf9f2fbb0f341` — `git rev-parse "v0.1.0^{commit}"` (verified again this run), an ancestor of current `origin/main` `5ee81cc0`.

**Method note (decomposed certification):** AC clause (1) as literally written is measured-impossible: `scripts/release.sh` check 2/4 compares HEAD to *current* `origin/main` after `git fetch origin main` and accepts no override flags, so at any historical SHA it refuses deterministically. The board row's foreman_note (2026-12-05, tick consensus-foreman-2026-12-05-22-48-56) preserves the original AC text unchanged and dispatches on the substance: run the dry-run at the SHA with the structural refusal captured verbatim, and separately measure each gate condition at that tree. Dispatch was foreman-direct because both gateway worker-dispatch forms were dead (state.db 60.7GB + 214MB WAL — the known owner-gated storage failure behind `session.create` wedges; probed `hermes chat -q` and `hermes -z`, both refused).

## Leg A — dry-run at the shipped SHA

Executed in a clean detached worktree (`git worktree add --detach /home/kara/worktrees/consensus-REL010-gates 01487c2448ec778d6f7e5832beccf9f2fbb0f341`):

```
$ bash scripts/release.sh --dry-run
OK  [1/4] clean tree
REFUSED: check 'remote parity' failed — HEAD 01487c2448ec778d6f7e5832beccf9f2fbb0f341 != origin/main 5ee81cc08e135028221bf360f080d20c4163845c (ahead: 0, behind: 97)
    Push your commits or pull main until HEAD == origin/main, then re-run.
exit=1
```

The refusal is on check [2/4] only and is structural (the script compares against *today's* origin/main, 97 commits past the cut), not a shipped-tree defect: check [1/4] clean tree PASSED at the detached tree, and the parity-at-cut substance is certified separately by Leg D. No check other than remote parity refused.

## Leg B — VERSION vs newest CHANGELOG heading, measured inside the 01487c24 tree

```
VERSION=0.1.0 NEWEST=[0.1.0]
```

PASS — they match (this is release.sh check [3/4] evaluated at the shipped tree).

## Leg C — CI green on the exact SHA (release.sh check [4/4] evaluated live)

```
$ gh run list --repo totalwindupflightsystems/consensus --commit 01487c2448ec778d6f7e5832beccf9f2fbb0f341 --workflow ci.yml --status success --limit 1 --json databaseId,headSha,conclusion,displayTitle
[{"conclusion":"success","databaseId":46709204852,"displayTitle":"consensus-pm 2026-12-01-17-20-01: dispatchability repairs + one evide…","headSha":"01487c2448ec778d6f7e5832beccf9f2fbb0f341"}]
```

PASS — a successful `ci.yml` run exists for the exact shipped SHA (run `46709204852`, measured live 2026-12-05). Note: the board row's reasoning cited run `46734428396` as green on 01487c24; the live query today and the 2026-12-01 cut evidence doc both identify `46709204852` as the successful exact-SHA run. The leg's requirement (a successful ci.yml run for the SHA) is met either way.

## Leg D — parity-at-cut evidence binding

```
$ git rev-parse "v0.1.0^{commit}"
01487c2448ec778d6f7e5832beccf9f2fbb0f341
```

Verbatim quotation from `docs/evidence/consensus-releng-2026-12-01-19-43-38-release.md` (the cut-time record), line 19:

> Candidate: `01487c2448ec778d6f7e5832beccf9f2fbb0f341` (= origin/main, parity 0/0,

and line 45 of the same doc:

> | tag on remote | `git ls-remote origin refs/tags/v0.1.0{}` → tag object `9541a9ff11c71f9bf24a10b314fb4ded43e1e8ac`, peeled `01487c2448ec778d6f7e5832beccf9f2fbb0f341` (== candidate) |

PASS — the cut-time record names 01487c24 as origin/main at parity 0/0, and the remote tag peels to exactly that SHA. The shipped tag therefore carries no unpushed/unpulled work relative to the main of its time: the substance of release.sh check [2/4] holds at the cut.

## Leg E — govulncheck at the shipped SHA (AC clause 2)

```
$ govulncheck ./...   # inside the detached 01487c24 worktree
No vulnerabilities found.
exit=0
```

PASS — exit 0, no reachable advisories; no follow-up board row required.

## Verdict

All gate conditions hold at the shipped tag's peeled commit: clean tree (Leg A check 1), parity-at-cut (Leg D), VERSION == newest CHANGELOG heading (Leg B), CI green on the exact SHA (Leg C), zero reachable vulnerabilities (Leg E). The only refusal observed is the structural remote-parity comparison against today's moved main, which cannot pass at any historical SHA by construction and is superseded by Leg D's binding.

VERDICT: CERTIFIED
