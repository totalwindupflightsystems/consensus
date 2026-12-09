# OPS-CONSENSUS-2 — live re-measurement, tick consensus-ops-2026-12-09-15-01-06

> ADOPTION: this artifact was written by tick `consensus-ops-2026-12-09-15-01-06` (scheduler row
> spawned 2026-12-09T15:01:07Z, completed 15:14:25Z) in a detached worktree at
> `~/.hermes/cache/scratch/wt-consensus-ops-1507`, where it was left UNTRACKED: that fire died
> before committing or publishing anything, so this slug counts 0 in the published
> `events.jsonl` and 0 in the published `tasks.jsonl` at tip `0103a88b`, and no lane note exists
> for it. Tick `consensus-ops-2026-12-09-15-15-04` adopted the artifact, re-ran every host-state
> arm live at 2026-12-09T15:31Z–15:35Z (appendix below; all values byte-identical), and published
> it under its own audit event. Authorship of the body stays with the measuring fire.

Measured 2026-12-09T15:05Z–15:09Z UTC from a detached worktree at published tip
0103a88bf087d0b847e4e48fdc973919b1e20323 (fetched origin/main immediately before the
probes; the same fire had measured an earlier tip e3c3c1ce and re-ran every arm after
the tip advanced by 2 releng commits). Canonical root `~/totalwindupflightsystems/consensus`
was read only; no write touched it. Paths are rendered with `~` for the home directory.

Row under test: OPS-CONSENSUS-2 (pending, owner-gated, `defer_review_by` 2026-12-21).
This note is a verification re-measurement, not a redeploy: the row's acceptance arms all
require the production recreate, which is owner-gated. Nothing was restarted, recreated,
rebuilt or restored.

## Arm: deployed identity must be newer than 2026-11-21 (NOT MET — unchanged)

    $ docker inspect dexdat-core-consensus-1 df1120-consensus-1 dexdat-core-postgres-1 df1120-postgres-1 \
        --format '{{.Name}} state={{.State.Status}} exit={{.State.ExitCode}} finished={{.State.FinishedAt}} started={{.State.StartedAt}} restarts={{.RestartCount}} image={{.Image}}'
    /dexdat-core-consensus-1 state=exited exit=1 finished=2026-11-23T13:37:53.229230787Z started=2026-11-23T13:35:22.531706886Z restarts=38 image=sha256:457d36f5d0bb0296885101eefdb2603a9773c84622d51b0586facaa11aaa7bc7
    /df1120-consensus-1 state=exited exit=1 finished=2026-11-23T13:37:54.105341816Z started=2026-11-23T13:35:23.954567176Z restarts=38 image=sha256:cf310f63a55f5caecf7245917acaca0a2645b41f5781d3228896547ec6f7f10d
    /dexdat-core-postgres-1 state=exited exit=137 finished=2026-11-23T13:35:26.081230466Z started=2026-11-23T13:35:26.161050035Z restarts=44 image=sha256:ccc6e83d6e35e931dc7c5def2022729d5a6c370318d099181995567ff1fb4d6b
    /df1120-postgres-1 state=exited exit=137 finished=2026-11-23T13:35:21.51945698Z started=2026-11-23T13:35:21.587788664Z restarts=38 image=sha256:ccc6e83d6e35e931dc7c5def2022729d5a6c370318d099181995567ff1fb4d6b

Byte-identical to the standing record taken at 2026-12-09T14:48Z by the predecessor fire
(consensus-ops-2026-12-09-14-35-11): same finish instants, same restart counts 38/38/44/38,
same image ids. Image `457d36f5d0bb` was created 2026-11-17T13:20:45-05:00, i.e. the same
pre-outage build. No redeploy has been attempted.

## New: outage cause classification (not an OOM kill)

    $ docker inspect <same four> --format '{{.Name}} OOMKilled={{.State.OOMKilled}} exit={{.State.ExitCode}} error={{.State.Error}}'
    /dexdat-core-postgres-1 OOMKilled=false exit=137 error=
    /df1120-postgres-1 OOMKilled=false exit=137 error=
    /dexdat-core-consensus-1 OOMKilled=false exit=1 error=
    /df1120-consensus-1 OOMKilled=false exit=1 error=

Both Postgres containers report exit 137 and `OOMKilled=false`; that does not establish the cause of termination. Their State timestamps are internally inconsistent (`FinishedAt` 13:35:26.081Z precedes `StartedAt` 13:35:26.161Z for dexdat-core-postgres-1); the cause and historical logs were not investigated in this tick.

## Arm: no consensus surface is live anywhere on this host

    $ ss -ltn | awk 'NR==1 || /:(8090|8199|8380|18380|5432)\s/'
    State  Recv-Q Send-Q  Local Address:Port  Peer Address:Port

Header only: no listener on the published sidecar ports (:8380, :18380), the consensus serve
defaults (:8090, :8199), or :5432. Nothing consensus-related, and no local Postgres, is
answering on this host.

## Arm: `scripts/check-deployed-artifact.sh` verdict (NOT MET — unchanged RED)

    $ cd <worktree at 0103a88b> && bash scripts/check-deployed-artifact.sh   # rc=1
    === dexdat-consensus deployed-artifact check (DEPLOY-CONSENSUS-1) ===
    container             : dexdat-core-consensus-1 (state: exited)
    image                 : sha256:457d36f5d0bb0296885101eefdb2603a9773c84622d51b0586facaa11aaa7bc7 (created 2026-11-17T13:20:45.664049152-05:00)
    deployed stamp        : bcf2338a07a25c8af1332d45d964689123da1833  [source: image-label:org.opencontainers.image.revision]
    recorded deployment   : bcf2338a07a25c8af1332d45d964689123da1833  (/…/deploy/deployed-artifact.json)
    master                : 0103a88bf087d0b847e4e48fdc973919b1e20323  (policy: equal, ref: origin/main)
    commits behind master : 598
    drift repair in image : present
    verdict               : RED

Exit status captured bare as 1. Drift trajectory across fires (the comparison ref moves, so
this is a trajectory, never a refuted receipt): 581 behind at 966147b7 (06:59 fire) → 588 at
1163a8a3 (14:35 fire) → 596 at e3c3c1ce (this fire's first tip) → 598 at 0103a88b (this fire's
published base). deployed==recorded is still bcf2338, so no deployment occurred in between.

## Arm: liveness probe (still DOWN)

    $ cd <worktree at 0103a88b> && bash scripts/check-sidecar-liveness.sh   # rc=1
    DOWN container=dexdat-core-consensus-1 state=exited listener=no port=8380

The two published artifacts the probe and runbook were verified against are unchanged at this
tip: `scripts/check-sidecar-liveness.sh` sha256 5e400c860fda2de51bc15f0dbe9a4f8aa1f4f0f4d332ff7f9c40a45f00c3e2ec,
`docs/runbooks/sidecar-liveness.md` sha256 f472cffdfee062377cad97a663646466ed65870da77671fb641b9d90ef97d2fc —
identical to the values recorded by the 14:35Z fire, so the intervening releng docs commits did
not disturb them.

## Arm: scheduled producer for the probe (unchanged: none)

    $ grep -c 'check-sidecar-liveness\|sidecar-liveness' ~/.hermes/cron/jobs.json
    0
    $ grep -c '"id"' ~/.hermes/cron/jobs.json
    260

Zero references across 260 cron jobs (predecessor measured the same at 14:48Z). The scheduling
leg of OPS-CONSENSUS-3 is therefore still open and still Bane-owned fleet config.

## Adjacent observation (belongs to dexdat-core, NOT filed here)

    $ docker ps -a --format '{{.Label "com.docker.compose.project"}}\t{{.Names}}\t{{.Status}}' | grep -Ei 'dexdat|df1120'
    dexdat-core   dexdat-core-api-1        Exited (1) 2 weeks ago
    dexdat-core   dexdat-core-consensus-1  Exited (1) 2 weeks ago
    dexdat-core   dexdat-core-opensearch-1 Exited (143) 2 weeks ago
    dexdat-core   dexdat-core-postgres-1   Exited (137) 2 weeks ago
    dexdat-core   dexdat-core-redis-1      Exited (137) 2 weeks ago
    df1120        df1120-api-1             Exited (1) 2 weeks ago
    df1120        df1120-consensus-1       Exited (1) 2 weeks ago
    df1120        df1120-opensearch-1      Exited (143) 2 weeks ago
    df1120        df1120-postgres-1        Exited (137) 2 weeks ago
    df1120        df1120-redis-1           Exited (137) 2 weeks ago
    df1120        df1120-worker-1          Up 2 weeks

    $ docker inspect df1120-worker-1 --format 'state={{.State.Status}} started={{.State.StartedAt}} restarts={{.RestartCount}} policy={{.HostConfig.RestartPolicy.Name}}'
    state=running started=2026-11-21T00:51:36.952647633Z restarts=0 policy=unless-stopped

    $ docker logs --tail 3 --timestamps df1120-worker-1
    2026-12-09T15:07:53.063552765Z redis.exceptions.ConnectionError: Error -3 connecting to redis:6379. Temporary failure in name resolution.
    2026-12-09T15:07:53.072755531Z 2026-12-09 15:07:53 [warning  ] redis_connection_lost  stream=datapoint_events worker_name=worker-c7b9879a2656-1 worker_type=datapoint

    $ docker stats --no-stream --format '{{.Name}} cpu={{.CPUPerc}} mem={{.MemUsage}}' df1120-worker-1
    df1120-worker-1 cpu=0.30% mem=8.758MiB / 59.65GiB

`df1120-worker-1` is the single survivor of the stopped `df1120` compose stack: it has run since
2026-11-21 with a 18-day-old redis reconnect loop against a redis container that no longer exists.
Resource impact measured small (0.30% CPU, 8.758 MiB); its docker log file could not be sized
(`/var/lib/docker/containers/…-json.log` is root-only, permission denied), so log growth is
UNMEASURED. This is dexdat-core's deployment, not this row's scope: recorded here as an
observation for the owner, deliberately not filed on a foreign board from this lane.

## Owner boundary (unchanged, not yet reached)

    $ date -u
    Wed Dec  9 15:05:24 PM UTC 2026

Row `defer_review_by` = 2026-12-21, a date-only boundary ⇒ 2026-12-21T00:00:00Z, which is
11.4 days after this measurement. No review escalation is due and the defer was not changed.

## Deliberately not done

- No rebuild, recreate, `docker compose up`, restart, database restore or container stop/start.
- No cron, scheduler row or host config edit (the producer leg is Bane-owned fleet config).
- No foreign board write or push for the `df1120`/`dexdat-core` observation.
- No re-annotation of OPS-CONSENSUS-3 (its next-fire contract says do not re-verify the handoff
  or re-dispatch).

## Appendix — adopting fire `consensus-ops-2026-12-09-15-15-04` re-verification

Tip unchanged at `0103a88bf087d0b847e4e48fdc973919b1e20323` (fetched `origin main` in the canonical
checkout, `main...origin/main` clean); read-only probes, measured 2026-12-09T15:31Z–15:35Z.

    $ bash scripts/check-deployed-artifact.sh   # rc=1
    container             : dexdat-core-consensus-1 (state: exited)
    image                 : sha256:457d36f5d0bb...  (created 2026-11-17T13:20:45.664049152-05:00)
    deployed stamp        : bcf2338a07a25c8af1332d45d964689123da1833
    recorded deployment   : bcf2338a07a25c8af1332d45d964689123da1833
    master                : 0103a88bf087d0b847e4e48fdc973919b1e20323  (policy: equal, ref: @{upstream})
    commits behind master : 598
    drift repair in image : present
    verdict               : RED

    $ bash scripts/check-sidecar-liveness.sh ; echo liveness_rc=$?
    DOWN container=dexdat-core-consensus-1 state=exited listener=no port=8380
    liveness_rc=1

    $ docker inspect dexdat-core-consensus-1 df1120-consensus-1 dexdat-core-postgres-1 df1120-postgres-1 \
        --format '{{.Name}} state={{.State.Status}} exit={{.State.ExitCode}} OOMKilled={{.State.OOMKilled}} finished={{.State.FinishedAt}} restarts={{.RestartCount}} image={{.Image}}'
    /dexdat-core-consensus-1 state=exited exit=1 OOMKilled=false finished=2026-11-23T13:37:53.229230787Z restarts=38 image=sha256:457d36f5d0bb...
    /df1120-consensus-1 state=exited exit=1 OOMKilled=false finished=2026-11-23T13:37:54.105341816Z restarts=38 image=sha256:cf310f63a55f...
    /dexdat-core-postgres-1 state=exited exit=137 OOMKilled=false finished=2026-11-23T13:35:26.081230466Z restarts=44 image=sha256:ccc6e83d6e35...
    /df1120-postgres-1 state=exited exit=137 OOMKilled=false finished=2026-11-23T13:35:21.51945698Z restarts=38 image=sha256:ccc6e83d6e35...

    $ ss -ltn | awk 'NR==1 || /:(8380|18380)\s/'
    State  Recv-Q Send-Q  Local Address:Port  Peer Address:Port        (header only)

    $ grep -c 'check-sidecar-liveness\|sidecar-liveness' ~/.hermes/cron/jobs.json ; grep -c '"id"' ~/.hermes/cron/jobs.json
    0
    260

    $ date -u
    Wed Dec  9 03:35:19 PM UTC 2026

    $ docker inspect df1120-worker-1 --format 'state={{.State.Status}} started={{.State.StartedAt}} restarts={{.RestartCount}} policy={{.HostConfig.RestartPolicy.Name}}'
    state=running started=2026-11-21T00:51:36.952647633Z restarts=0 policy=unless-stopped
    $ docker logs --tail 2 --timestamps df1120-worker-1
    2026-12-09T15:35:17.457522241Z redis.exceptions.ConnectionError: Error -3 connecting to redis:6379. Temporary failure in name resolution.
    2026-12-09T15:35:17.459918840Z ... redis_connection_lost stream=datapoint_events worker_name=worker-c7b9879a2656-1 worker_type=datapoint

Every value is byte-identical to the measuring fire's body above: same finish instants, restart
counts 38/38/44/38, image ids, gate verdict RED at the same 598-behind trajectory point (ref
unmoved since 15:05Z), same DOWN verdict and same open scheduling leg (0/260 cron references).
Drift series, unchanged across the two fires: 581 (966147b7) → 588 (1163a8a3) → 598 (0103a88b).
Owner boundary `defer_review_by` 2026-12-21 ⇒ 11 days 8.4 h out at 15:35:19Z; not reached, defer
unchanged. The `df1120-worker-1` orphan observation remains dexdat-core's and is still NOT filed
on a foreign board: this lane must not push another project's repo, and dexdat-core's checkout was
measured dirty (`.vfs/graph/.symbols_cache.json` modified, `.gitreins/rescued-20261129/` untracked)
so it is not a write target from here.

