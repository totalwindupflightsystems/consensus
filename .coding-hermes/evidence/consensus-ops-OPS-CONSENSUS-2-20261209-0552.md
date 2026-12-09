# consensus-ops-OPS-CONSENSUS-2 — tick consensus-ops-2026-12-09-05-52-54

Lane: consensus-ops. Row: OPS-CONSENSUS-2 (pending, deferred=true, defer_review_by 2026-12-21, owner-gated).
Workdir: /home/kara/totalwindupflightsystems/consensus (the stand-in path /home/kara/.hermes/stand-in/pm-lane/consensus holds lane notes only).
Measured 2026-12-09T05:56Z. published_base = ffa1227cca1975406e04da863103ab7dc3cbb12a.

Re-entry check (fresh fire, not a continuation) — the exact slug appears in neither surface, with a
positive control proving the grep works:

```
$ git show origin/main:.coding-hermes/board/tasks.jsonl | grep -c 'consensus-ops-2026-12-09-05-52-54'
0            # rc=1
$ git show origin/main:.coding-hermes/board/events.jsonl | grep -c 'consensus-ops-2026-12-09-05-52-54'
0            # rc=1
$ git show origin/main:.coding-hermes/board/tasks.jsonl | grep -c 'consensus-ops-2026-12-08-21-15-50'
1            # rc=0  positive control: predecessor slug is found
```

## Acceptance-arm re-measurement (all read-only)

```
$ bash scripts/check-deployed-artifact.sh ; echo "gate_rc=$?"
=== dexdat-consensus deployed-artifact check (DEPLOY-CONSENSUS-1) ===
repo                  : /home/kara/totalwindupflightsystems/consensus
container             : dexdat-core-consensus-1 (state: exited)
image                 : sha256:457d36f5d0bb0296885101eefdb2603a9773c84622d51b0586facaa11aaa7bc7 (created 2026-11-17T13:20:45.664049152-05:00)
deployed stamp        : bcf2338a07a25c8af1332d45d964689123da1833  [source: image-label:org.opencontainers.image.revision]
recorded deployment   : bcf2338a07a25c8af1332d45d964689123da1833  (/home/kara/totalwindupflightsystems/consensus/deploy/deployed-artifact.json)
master                : ffa1227cca1975406e04da863103ab7dc3cbb12a  (policy: equal, ref: @{upstream})
commits behind master : 567
drift repair in image : present
verdict               : RED
reason                : drift: deployed bcf2338a07a25c8af1332d45d964689123da1833 is 567 commits behind master ffa1227cca1975406e04da863103ab7dc3cbb12a (policy=equal)
gate_rc=1
```

Series (measured, not inherited): 194 -> 224 -> 237 -> 251 -> 286 -> 326 -> 417 -> 473 -> 541 -> 550 ->
558 -> 561 -> 562 -> 564 (05:16:48 fire) -> 567 (this fire). The moves are the moving comparison ref
only; the deployed/recorded revision bcf2338 and the image id are unchanged.

```
$ docker inspect dexdat-core-consensus-1 df1120-consensus-1 dexdat-core-postgres-1 df1120-postgres-1 \
    --format '{{.Name}} {{.State.Status}} finished={{.State.FinishedAt}} restarts={{.RestartCount}} image={{.Image}}'
/dexdat-core-consensus-1 exited finished=2026-11-23T13:37:53.229230787Z restarts=38 image=sha256:457d36f5d0bb0296885101eefdb2603a9773c84622d51b0586facaa11aaa7bc7
/df1120-consensus-1 exited finished=2026-11-23T13:37:54.105341816Z restarts=38 image=sha256:cf310f63a55f5caecf7245917acaca0a2645b41f5781d3228896547ec6f7f10d
/dexdat-core-postgres-1 exited finished=2026-11-23T13:35:26.081230466Z restarts=44 image=sha256:ccc6e83d6e35e931dc7c5def2022729d5a6c370318d099181995567ff1fb4d6b
/df1120-postgres-1 exited finished=2026-11-23T13:35:21.51945698Z restarts=38 image=sha256:ccc6e83d6e35e931dc7c5def2022729d5a6c370318d099181995567ff1fb4d6b
```

Byte-identical to the published 11-23 record (FinishedAt, RestartCount 38/38/44/38, image ids): no
restart, no recreate, no new image.

```
$ ss -ltn 'sport = :8380 or sport = :18380'
State Recv-Q Send-Q Local Address:Port Peer Address:Port
                                    (header only — no listeners)

$ stat -c '%n mtime=%y' /home/kara/dexdat/dexdat-core/.env
/home/kara/dexdat/dexdat-core/.env mtime=2026-11-22 08:59:11.466835758 -0500
```

`.env` mtime unchanged since 2026-11-22 08:59:11 -05; an mtime does not establish credential validity
(the 2026-12-02 PM claim that the configured key is the working one was already independently
hash-confirmed by the 2026-12-08 01:37 fire and is carried, not re-derived here).

NEW material fact this fire — the standing "state which compose project serves traffic" question,
answered at the HOST level rather than the container level:

```
$ systemctl list-units --all --no-pager --plain | grep -i consensus
                                     (no output — no consensus unit in any state)
$ pgrep -a -f 'consensus-sidecar|consensus serve|/consensus/bin/consensus'
1524062 /usr/bin/bash -c _HERMES_RUNTIME_PASSTHROUGH_API_SERVER_KEY_PRESENT=... (the invoking shell wrapper itself)
```

Only the invoking shell matched its own pattern on the pgrep arm (self-match); no candidate consensus
process line appears. So there is no systemd unit and no host process serving consensus: the two
down compose stacks are the ONLY serving surface, and both are down. That is an absence measurement,
not a health claim.

## Worktree residue (this lane's own by-product) — census + bounded reclamation

```
$ python3 wt_census.py    (git worktree list --porcelain + per-tree status/ancestry/idle)
origin/main = ffa1227cca1975406e04da863103ab7dc3cbb12a
refs/heads/main yes  clean    0.0h  /home/kara/totalwindupflightsystems/consensus          ffa1227c
detached  yes  clean   67.7h  /home/kara/consensus-ops-20261206-100604                      717cd027
detached  yes  clean   17.1h  /home/kara/consensus-ops-20261208-124817                      327bc9c1
detached  yes  clean    8.6h  /home/kara/consensus-ops-20261208-211550                      2229f8c7
refs/heads/pm/consensus-stale-blocker-20261206 NO   clean   75.6h  ...                      61314eed
detached  yes  clean    0.5h  /home/kara/consensus-wt-ops-0516                              fa894d4e
detached  yes  clean    2.6h  /home/kara/consensus-wt-ops-20261209-031915                   fcff5397
detached  yes  clean    2.3h  /home/kara/consensus-wt-ops-20261209-033644                   1fede6b0
   (worker/lane trees under /home/kara/worktrees/… and /tmp/int005-verify/prefix-wt left untouched)
```

Reclamation precondition: clean tree AND HEAD an ancestor of origin/main AND >=2h idle. Five trees
satisfied it and were removed with plain `git worktree remove` (no --force, so a dirty tree would have
refused):

```
REAPED /home/kara/consensus-ops-20261206-100604       717cd027 ancestor=True idle=67.8h 56MB rc=0
REAPED /home/kara/consensus-ops-20261208-124817       327bc9c1 ancestor=True idle=17.1h 58MB rc=0
REAPED /home/kara/consensus-ops-20261208-211550       2229f8c7 ancestor=True idle=8.6h  58MB rc=0
REAPED /home/kara/consensus-wt-ops-20261209-031915    fcff5397 ancestor=True idle=2.6h  58MB rc=0
REAPED /home/kara/consensus-wt-ops-20261209-033644    1fede6b0 ancestor=True idle=2.3h  58MB rc=0
```

~288 MB by du accounting; `df -Ph /home/kara` = 1.8T capacity, 1.6T used, 179G free, 90% — the
free-space figure did not move at df's reporting granularity, so the reclamation is claimed by du,
not by df. Deliberately KEPT: pm/consensus-stale-blocker-20261206 (branch 61314eed is NOT an ancestor
of origin/main — unmerged commits), /home/kara/consensus-wt-ops-0516 (0.5h idle, inside the 2h
conservatism window), every /home/kara/worktrees/consensus-* tree (several carry unmerged commits or
dirty trees and belong to other lanes; SCN-037..040 are 0.0h fresh), and /tmp/int005-verify/prefix-wt
(outside this project).

## Arms at this tip

1. UPSTREAM_SHA pin / rebuild / recreate — UNMET (deployed bcf2338, no rebuild; owner-gated).
2. Gate GREEN with drift 0 — UNMET (RED, 567 behind; every other arm of the gate is clean).
3. deployed-artifact.json records a new deployment — UNMET (record still bcf2338, correct for the live image).
4. Self-proof 14/14 — NOT RE-RUN: gate + selfproof scripts unchanged since 3be12ff8 (2026-11-21), so
   the 2026-12-06 run (14 passed, 0 failed) still covers the graded bytes.
5. Post-recreate health + a SUCCEEDING planning burst — UNTESTED (no recreate).
6. Review boundary 2026-12-21 UTC vs live date 2026-12-09T05:56Z — NOT reached; 12 days remain.

## What this tick did not do, and why

- No rebuild, no `docker compose up`, no database restore: owner-gated production restart decision
  (defer_review_by 2026-12-21) on a cross-project compose surface (dexdat-core owns the container).
- No restart "to see if it helps": an exited container with restart=unless-stopped that has not
  restarted since 11-23 is the signature of a deliberate stop; a restart is not a probe.
- No self-proof re-run (bytes unchanged, above) and no post-recreate planning test (nothing recreated).
- No row status change: every acceptance arm is owner-gated or unmet.
- Memory leg UNVERIFIED: no DuckBrain tool source is exposed to this session
  (`tool_search` for duckbrain returns no source), same as predecessor fires.

## Remedy ladder (unchanged, owner-triggered)

restore compose Postgres first (both Exited(137) since 2026-11-23) -> rebuild at current main for BOTH
compose projects (dexdat-core :8380, df1120 :18380) -> record -> gate -> arm-5 succeeding-planning
window (a burst that SUCCEEDS, not merely an absent 401; measured reference 0/10379 on 2026-11-22).
Credential gate OPEN (2026-12-02 PM claim, 2026-12-08 01:37 hash-confirmed).
