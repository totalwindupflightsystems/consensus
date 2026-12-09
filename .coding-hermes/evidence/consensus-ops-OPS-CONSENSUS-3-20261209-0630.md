# Deployed-sidecar liveness has no scheduled detector (consensus ops, 2026-12-09T06:30Z)

Row: OPS-CONSENSUS-3
Tick: consensus-ops-2026-12-09-06-19-54
Measured at published base `47d2f292eb6a2ab38ff7df46b922f17c7f80bcdb` (origin/main, fetched 06:30Z).

## The finding

The consensus sidecar has been down since 2026-11-23T13:37:53Z (15.7 days). Nothing
scheduled would have told anyone. The outage is (re)discovered only when an ops lane
tick hand-runs `scripts/check-deployed-artifact.sh`. Every other probe surface on this
host was checked and none of them observes the deployed container.

## Arms, with the command and its output

### 1. The service is down (state, not inference)

```
$ docker inspect --format '{{.Name}} state={{.State.Status}} finished={{.State.FinishedAt}} restarts={{.RestartCount}}' \
    dexdat-core-consensus-1 df1120-consensus-1 dexdat-core-postgres-1 df1120-postgres-1
/dexdat-core-consensus-1 state=exited finished=2026-11-23T13:37:53.229230787Z restarts=38
/df1120-consensus-1 state=exited finished=2026-11-23T13:37:54.105341816Z restarts=38
/dexdat-core-postgres-1 state=exited finished=2026-11-23T13:35:26.081230466Z restarts=44
/df1120-postgres-1 state=exited finished=2026-11-23T13:35:21.51945698Z restarts=38

$ ss -ltn 'sport = :8380 or sport = :18380'
State Recv-Q Send-Q Local Address:Port Peer Address:Port
```

No listener on either published port. (These arms are also re-measured every fire by
OPS-CONSENSUS-2, which owns the reintroduction; this row owns only the detection gap.)

### 2. No scheduled job covers the deployment

```
$ jq -r '.jobs[]? | select(.name|test("consensus")) | "id=\(.id) name=\(.name) enabled=\(.enabled) sched=\((.schedule|tostring)) workdir=\(.workdir)"' ~/.hermes/cron/jobs.json
id=91fcc040cd3d name=consensus-watchdog enabled=false sched={"kind":"interval","minutes":240,"display":"every 240m"} workdir=/home/kara/consensus
id=5ee7ea59d7fa name=consensus-duckbrain-sync enabled=false sched={"kind":"cron","expr":"50 12 * * *"} workdir=null
id=96c0c803aea6 name=cos-consensus-cards enabled=true sched={"kind":"cron","expr":"0 11 * * *"} workdir=/home/kara/totalwindupflightsystems/consensus
id=2a973f508b33 name=consensus-scenario-hardening enabled=true sched={"kind":"cron","expr":"15 9 * * *"} workdir=null
```

The only job whose name promises a health check (`consensus-watchdog`) is disabled.
Its prompt body covers build, short tests, `gitreins guard`, migration count and the
latest CI run — five arms, none of which is `docker inspect`, a port probe, or
`scripts/check-deployed-artifact.sh`. Enabling it unchanged would still not have
noticed a 16-day container outage.

`/home/kara/consensus` (its workdir) resolves to the canonical checkout, so the
workdir is not the defect:

```
$ cd /home/kara/consensus && git rev-parse --show-toplevel
/home/kara/totalwindupflightsystems/consensus
```

### 3. It has never executed (with a positive control)

```
$ sqlite3 -readonly ~/.hermes/cron/executions.db "select count(*) from executions;"        -> 1003
$ sqlite3 -readonly ~/.hermes/cron/executions.db "select count(distinct job_id) from executions;" -> 131
$ ... where job_id='91fcc040cd3d'  -> 0     (consensus-watchdog)
$ ... where job_id='5ee7ea59d7fa'  -> 0     (consensus-duckbrain-sync)
$ ... where job_id='96c0c803aea6'  -> 1     (cos-consensus-cards, last 2026-12-08T11:00:27-05:00, completed)
$ ... where job_id='2a973f508b33'  -> 1     (consensus-scenario-hardening)
```

The zero is a real zero: enabled jobs appear in the same table, the two disabled ones
do not.

### 4. No host-level probe anywhere in the script fleet

```
$ grep -rnE 'check-deployed-artifact|8380' .github/   -> 0 matches
```

Content search over the whole script fleet for `8380|18380|check-deployed-artifact|dexdat-core-consensus`
(ripgrep, hidden and gitignored files included): 1 file matched —
`/home/kara/.hermes/scripts/state/usage-history.jsonl`, a usage log that records
invocations, not a probe. CI cannot see the host, and no script under `~/.hermes/scripts`
watches either port or runs the gate. The published deployment check has exactly one
caller: this lane.

### 5. No scheduler lane owns it either

```
$ sqlite3 -readonly <schedulerd fd>/scheduler.db "select name,enabled,admission_mode from projects where name like 'consensus%'"
consensus-docs|0|cooldown      consensus-foreman|1|tasks    consensus-ops|1|cooldown
consensus-perf|1|cooldown      consensus-pm|1|cooldown       consensus-qa|1|cooldown
consensus-readme|1|cooldown    consensus-releng|1|cooldown   consensus-review|0|cooldown
consensus-sync|0|cooldown      consensus-dogfood|1|cooldown
```

`consensus-ops` is the only lane whose charter names the deployed artifact gate; its
cadence is a lane tick, not a monitored schedule with a delivery surface.

## Why this is a row and not prose

Detection latency to date: 15.7 days, discovered by a lane tick. A metric (outage
duration, detector existence) that exists only inside a `foreman_note` is not tracked
work. Acceptance for OPS-CONSENSUS-3 is written to be dispatchable without touching
fleet config: the repo-side probe plus a red-proof in both directions, then an
owner-visible handoff for the scheduling leg, which is Bane-owned fleet config.

## Evidence hygiene

Commands were read-only. No container was restarted, recreated, rebuilt or stopped; no
key material was read; no fleet or scheduler configuration was modified. `foreman_note`
of OPS-CONSENSUS-2 carries the carried-forward owner gate and remedy ladder; it was
re-measured this fire (gate RED, 569 behind at 06:23Z) but deliberately not annotated
again — nothing material changed.
