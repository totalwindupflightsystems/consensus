# Sidecar liveness

Run this on the host using the Docker context for the deployed sidecar:

```sh
bash scripts/check-sidecar-liveness.sh
```

The default target is `dexdat-core-consensus-1` and host TCP port `8380`.
Use `--container NAME --port PORT` to select another target (for example,
`df1120-consensus-1` and `18380`); `--help` shows the options.

| Exit | Verdict | Meaning |
|------|---------|---------|
| 0 | UP | Container state is running and a host TCP listener exists on the port. |
| 1 | DOWN | Container state or listener was measured and does not meet that condition. |
| 2 | UNKNOWN | Invalid arguments or the probe could not measure, including missing container, Docker failure, or `ss` failure. |

This is a point-in-time observation, not application readiness: the port can be
held by another process or Docker's proxy even if the service is not healthy.
It does not establish that the listener belongs to the named container. Retry
and investigate UNKNOWN; do not treat it as UP.

On DOWN, follow the owner-gated recovery tracked in OPS-CONSENSUS-2: restore
compose Postgres first, rebuild at current main for BOTH compose projects,
record the deployment, then run the deployed-artifact gate. This probe does not
redeploy or authorize recovery.

Scheduling handoff: no scheduled producer invokes this probe today, and job
`91fcc040cd3d` is not a vehicle for it. Measured 2026-12-09T14:48Z:

- A scan of all 260 jobs in `~/.hermes/cron/jobs.json` found zero references to
  `check-sidecar-liveness` or `sidecar-liveness`.
- Job `91fcc040cd3d` is `enabled=false`, `state=paused`, with
  `paused_reason` "Superseded by scheduler-managed project roles (2026-07
  scheduler migration); disabled since 2026-07-09" and `last_run_at`
  2026-07-09T10:17:49-05:00. Its prompt runs `go build ./...`,
  `go test -short`, `gitreins guard`, a migration count and `gh run list`; it
  never invokes this script, so reviving it would not schedule the detector.

Scheduling the probe is new fleet configuration: Bane owns it and a worker must
not enable or create it. Proposed cadence is every 5 minutes, invoking from this
repository `bash scripts/check-sidecar-liveness.sh`, routing both DOWN (1) and
UNKNOWN (2) to operator attention. Until such a producer exists the probe runs
only by hand and by an ops tick's own measurement, which is not a 5-minute
detector.

