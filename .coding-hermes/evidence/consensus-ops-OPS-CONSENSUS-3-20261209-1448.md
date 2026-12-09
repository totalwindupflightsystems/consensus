# OPS-CONSENSUS-3 — scheduling handoff correction

Tick: `consensus-ops-2026-12-09-14-35-11`
Measured at: 2026-12-09T14:48Z
Published base at measurement: `origin/main` = `1163a8a3ded37f658af6da000c0c180285e9b84a`

## Finding

The landed runbook `docs/runbooks/sidecar-liveness.md` (added at `bd064ce5`)
told the owner to enable cron job `91fcc040cd3d` to schedule the liveness
detector. That job cannot serve as the detector:

- Job prompt (sha256 `504e76c76d8cc36b0765773f7301f06bac60aef2889b005438b6830766f9972b`)
  runs `go build ./...`, `go test -short`, `gitreins guard`, a migration count
  and `gh run list`. It does not invoke `scripts/check-sidecar-liveness.sh`.
- `enabled=false`, `state=paused`, `paused_reason` = "Superseded by
  scheduler-managed project roles (2026-07 scheduler migration); disabled since
  2026-07-09", `last_run_at` = `2026-07-09T10:17:49.003463-05:00`.
- A scan of all 260 jobs in `~/.hermes/cron/jobs.json` returned zero references
  to `check-sidecar-liveness` or `sidecar-liveness`.

Net effect if followed literally: the owner revives a retired, unrelated job and
the detector still has no scheduled producer — the failure mode the row exists
to prevent.

## Commands and output

```
$ python3 - <<'PY'   # scans ~/.hermes/cron/jobs.json
... jobs total 260; jobs referencing sidecar-liveness: 0
... 91fcc040cd3d consensus-watchdog enabled=False
... script=None skill=None state='paused'
... paused_reason='Superseded by scheduler-managed project roles (2026-07 scheduler migration); disabled since 2026-07-09'
... last_run_at='2026-07-09T10:17:49.003463-05:00'
PY
```

```
$ bash scripts/check-sidecar-liveness.sh
DOWN container=dexdat-core-consensus-1 state=exited listener=no port=8380
rc=1
```

```
$ bash scripts/check-deployed-artifact.sh   # exit captured separately
rc=1
verdict               : RED
reason                : drift: deployed bcf2338a07a25c8af1332d45d964689123da1833 is 588 commits behind master 1163a8a3ded37f658af6da000c0c180285e9b84a (policy=equal)
```

```
$ docker inspect dexdat-core-consensus-1 df1120-consensus-1 dexdat-core-postgres-1 df1120-postgres-1 \
    --format '{{.Name}} state={{.State.Status}} exit={{.State.ExitCode}} finished={{.State.FinishedAt}} restarts={{.RestartCount}}'
/dexdat-core-consensus-1 state=exited exit=1 finished=2026-11-23T13:37:53.229230787Z restarts=38
/df1120-consensus-1 state=exited exit=1 finished=2026-11-23T13:37:54.105341816Z restarts=38
/dexdat-core-postgres-1 state=exited exit=137 finished=2026-11-23T13:35:26.081230466Z restarts=44
/df1120-postgres-1 state=exited exit=137 finished=2026-11-23T13:35:21.51945698Z restarts=38
```

## Change

`docs/runbooks/sidecar-liveness.md`: the scheduling-handoff paragraph now states
the measured facts — no producer invokes the probe, `91fcc040cd3d` is a retired
job with a different checklist, and scheduling the probe is new fleet config
owned by Bane. The proposed 5-minute cadence and the DOWN/UNKNOWN routing are
retained.

## Residual

`OPS-CONSENSUS-3` stays pending on two independent legs:

1. No scheduled producer exists. Creating one is fleet config outside a
   worker's authority; the handoff is now accurate and reviewable.
2. The TR-251 completion gate requires `--evidence-run-id` naming an existing
   `.gitreins/history/` run dir. The only run dirs tracked in this repo are
   `2026-08-16/{30dd56f9,83ec9b87}`, `2026-08-17/f5df8259` and
   `2026-11-26/2d680dd4`; the newest graded `DF-CONSENSUS-081` at
   `e9dddf1ab7d7b50f68a4f78ad4172de39d403300` (2026-11-26), unrelated to this
   row's work at `bd064ce5`. None can be bound without falsifying provenance.

No restart, rebuild, compose recreate, database restore or cron mutation was
performed this tick.
