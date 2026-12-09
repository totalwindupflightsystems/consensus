# OPS-CONSENSUS-3 — lane verification (consensus-ops-2026-12-09-06-59-24)

Lane-side re-verification of the worker branch merged as `bd064ce5` (merge of worker
commit `7acf985f`, base `966147b707`... fetched origin/main at tick start). All commands
below were run by the ops lane in `/home/kara/worktrees/consensus-OPS-CONSENSUS-3` unless
stated. They re-prove the row's acceptance arms rather than quoting the worker report.

## Arm 1a — DOWN against the live target

```
$ bash scripts/check-sidecar-liveness.sh; echo "rc=$?"
DOWN container=dexdat-core-consensus-1 state=exited listener=no port=8380
rc=1
```

Corroborating state (unchanged from the standing OPS-CONSENSUS-2 record):

```
$ docker inspect -f '{{.Name}} state={{.State.Status}} finished={{.State.FinishedAt}} restarts={{.RestartCount}}' \
    dexdat-core-consensus-1 df1120-consensus-1 dexdat-core-postgres-1 df1120-postgres-1
/dexdat-core-consensus-1 state=exited finished=2026-11-23T13:37:53.229230787Z restarts=38
/df1120-consensus-1 state=exited finished=2026-11-23T13:37:54.105341816Z restarts=38
/dexdat-core-postgres-1 state=exited finished=2026-11-23T13:35:26.081230466Z restarts=44
/df1120-postgres-1 state=exited finished=2026-11-23T13:35:21.51945698Z restarts=38

$ ss -ltn 'sport = :8380 or sport = :18380'
State Recv-Q Send-Q Local Address:Port Peer Address:Port
```

## Arm 1b — UP against a scratch positive control on a spare port

Lane-authored control (real server inside the scratch container, spare port 18381):

```
$ docker run -d --rm --name consensus-liveness-ctl-ops0659 -p 18381:8080 python:3.11-alpine python3 -m http.server 8080
<container id>
$ docker inspect -f '{{.Name}} state={{.State.Status}}' consensus-liveness-ctl-ops0659
/consensus-liveness-ctl-ops0659 state=running
$ bash scripts/check-sidecar-liveness.sh --container consensus-liveness-ctl-ops0659 --port 18381; echo "rc=$?"
UP container=consensus-liveness-ctl-ops0659 state=running listener=yes port=18381
rc=0
$ docker stop consensus-liveness-ctl-ops0659
consensus-liveness-ctl-ops0659
$ docker ps -a --filter name=consensus-liveness-ctl --format '{{.Names}} {{.Status}}'
(no output — control removed, `--rm`)
$ ss -ltn 'sport = :18381 or sport = :8380 or sport = :18380'
State Recv-Q Send-Q Local Address:Port Peer Address:Port
```

Neither production port (:8380, :18380) was bound at any point; no production container
was started, stopped, recreated or removed.

Syntax/static gate on the new script:

```
$ bash -n scripts/check-sidecar-liveness.sh; echo "syntax_rc=$?"; shellcheck -S warning scripts/check-sidecar-liveness.sh; echo "shellcheck_rc=$?"
syntax_rc=0
shellcheck_rc=0
```

## Arm 2a — the deployed-artifact gate is still RED with unchanged text

```
$ bash scripts/check-deployed-artifact.sh 2>&1 | tail -5; echo "rc=${PIPESTATUS[0]}"
master                : 966147b7f8d9814ebcd08049e7cf81438a8821bc  (policy: equal, ref: origin/main)
commits behind master : 573
drift repair in image : present
verdict               : RED
reason                : drift: deployed bcf2338a07a25c8af1332d45d964689123da1833 is 573 commits behind master 966147b7f8d9814ebcd08049e7cf81438a8821bc (policy=equal)
rc=1
```

## Arm 2b — the 14-arm self-proof still passes

```
$ bash scripts/battery/deploy_artifact_check_selfproof.sh 2>&1 | tail -8; echo "rc=${PIPESTATUS[0]}"
PASS  red: diverged from master (not ancestor)     rc=1 verdict=RED
PASS  red: no recorded deployment file             rc=1 verdict=RED
PASS  void: container absent                       rc=2 verdict=VOID
PASS  void: docker daemon unreachable              rc=2 verdict=VOID
PASS  void: master unresolvable                    rc=2 verdict=VOID
PASS  green: --json machine-readable verdict       rc=0 verdict=GREEN

self-proof: 14 passed, 0 failed
rc=0
```

## Arm 3 — runbook entry and scheduling handoff

`docs/runbooks/sidecar-liveness.md` (published, sha256
`26998bfd3b566956630d1184052e26fdbe4f33679b35894fc083f4181fd89ab5`) documents the single
command `bash scripts/check-sidecar-liveness.sh`, the `--container/--port` overrides, and
the exit-code table (0 UP / 1 DOWN / 2 UNKNOWN), plus the limits of the probe (a
point-in-time state+listener sample, not readiness or port ownership). It is indexed from
`docs/runbooks/README.md` in the existing table.

Owner handoff for the scheduling leg (Bane-owned fleet config; not performed by this lane
or the worker):

- Command (from this repository): `bash scripts/check-sidecar-liveness.sh`
- Cadence proposed: every 5 minutes; alert on exit 1 (DOWN) and exit 2 (UNKNOWN).
- The candidate job is Hermes cron `91fcc040cd3d` (`consensus-watchdog`), currently
  `enabled=false`, whose prompt does not probe docker state or the published ports.
  Enabling or adjusting it is Bane's decision; no cron was edited by this tick.

## Provenance

- Published merge commit: `bd064ce5` (parent `966147b7`), pushed `966147b7..bd064ce5`.
- Verified from the published tree: `git show origin/main:scripts/check-sidecar-liveness.sh`
  sha256 `5e400c860fda2de51bc15f0dbe9a4f8aa1f4f0f4d332ff7f9c40a45f00c3e2ec` (identical to
  the merged file); runbook page sha256 identical to the merged file.
- The probe measures; it does not recover. The owner-gated redeploy stays on
  OPS-CONSENSUS-2 (restore compose Postgres, rebuild both compose projects at current main,
  record, gate).
