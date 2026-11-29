# OPS-CONSENSUS-2 re-measurement — consensus-ops-2026-11-29-15-42-22

Lane: consensus-ops (stand-in workdir `~/.hermes/stand-in/pm-lane/consensus`, board symlink ->
`~/totalwindupflightsystems/consensus/.coding-hermes/board`).
Measured at published tip db8adc67bd5d65e388faba9a478c72b7f05e7c52 (origin/main, fetched this
tick; HEAD == origin/main, working tree clean apart from an untracked `git-window-20261129.txt`
belonging to another writer).
Measurement window: 2026-11-29T15:40Z-15:49Z. Host paths rendered as `~` (repo gates the
published tree for absolute home paths).

## Arm 1 — deployed revision vs integration branch (row's own gate)

    bash scripts/check-deployed-artifact.sh     (cwd ~/totalwindupflightsystems/consensus)
    === dexdat-consensus deployed-artifact check (DEPLOY-CONSENSUS-1) ===
    repo                  : ~/totalwindupflightsystems/consensus
    container             : dexdat-core-consensus-1 (state: exited)
    image                 : sha256:457d36f5d0bb0296885101eefdb2603a9773c84622d51b0586facaa11aaa7bc7 (created 2026-11-17T13:20:45.664049152-05:00)
    deployed stamp        : bcf2338a07a25c8af1332d45d964689123da1833  [source: image-label:org.opencontainers.image.revision]
    recorded deployment   : bcf2338a07a25c8af1332d45d964689123da1833  (~/totalwindupflightsystems/consensus/deploy/deployed-artifact.json)
    master                : db8adc67bd5d65e388faba9a478c72b7f05e7c52  (policy: equal, ref: @{upstream})
    commits behind master : 326
    drift repair in image : present
    verdict               : RED
    reason                : drift: deployed bcf2338a07a25c8af1332d45d964689123da1833 is 326 commits behind master db8adc67bd5d65e388faba9a478c72b7f05e7c52 (policy=equal)
    RC=1

Identity arms GREEN (deployed == recorded); drift is the only failing arm. Drift series across
ops fires: 194 -> 224 -> 237 -> 251 -> 286 (2026-11-27) -> 326 (this fire).

## Arm 2 — the whole sidecar family, not just the measured container

    docker ps -a --format '{{.Names}}\t{{.State}}\t{{.Status}}' | grep -E 'consensus|postgres'
    asce-postgres-1           restarting  Restarting (137) 50 seconds ago
    dexdat-core-consensus-1   exited      Exited (1) 6 days ago
    df1120-consensus-1        exited      Exited (1) 6 days ago
    df1120-postgres-1         exited      Exited (137) 6 days ago
    dexdat-core-postgres-1    exited      Exited (137) 6 days ago
    cons075probe-postgres-1   exited      Exited (255) 11 days ago
    consensus-opsprobe-postgres   exited  Exited (255) 11 days ago
    consensus-opsprobe-runtime    exited  Exited (255) 11 days ago

    docker inspect --format '{{.Name}} image={{.Image}} created={{.Created}} status={{.State.Status}}' dexdat-core-consensus-1 df1120-consensus-1
    /dexdat-core-consensus-1 image=sha256:457d36f5d0bb... created=2026-11-22T13:59:24.372607686Z status=exited
    /df1120-consensus-1 image=sha256:cf310f63a55f... created=2026-11-20T11:50:14.84883785Z status=exited

    ss -ltnp | grep -E ':8380|:18380'      -> no listeners (rc=1); `ps -eo ... | grep consensus` -> no processes

Both compose projects serving consensus are down and no listener exists on either published port:
the product is not merely stale, it is absent. Down since 2026-11-23T13:35-13:38Z (6 days).

## Arm 3 — why the containers never came back (NEW this fire)

    docker inspect --format '{{.Name}} restart={{.HostConfig.RestartPolicy.Name}} exit={{.State.ExitCode}} finished={{.State.FinishedAt}}' \
        dexdat-core-consensus-1 df1120-consensus-1 dexdat-core-postgres-1 df1120-postgres-1
    /dexdat-core-consensus-1 restart=unless-stopped exit=1   finished=2026-11-23T13:37:53.229230787Z
    /df1120-consensus-1      restart=unless-stopped exit=1   finished=2026-11-23T13:37:54.105341816Z
    /dexdat-core-postgres-1  restart=unless-stopped exit=137 finished=2026-11-23T13:35:26.081230466Z
    /df1120-postgres-1       restart=unless-stopped exit=137 finished=2026-11-23T13:35:21.51945698Z

All four carry `restart=unless-stopped` yet have sat exited for six days with no restart attempt.
Docker suppresses the restart policy after a deliberate stop, so this signature is a taken-down
stack, not a crash loop: a crash exiting 1 under `unless-stopped` would be restarting, not
exited since 11-23. The Postgres exits are 137 (SIGKILL after a stop timeout), 2 min before the
sidecars exited 1 - the documented `signal.NotifyContext(... SIGTERM)` path in
cmd/consensus/main.go:89/552, i.e. the sidecars reacted to losing their database.

Ruled out as the cause of a host-wide event:
    uptime -s                      -> 2026-11-20 19:51:08 (no reboot since)
    systemctl show docker -p ActiveEnterTimestamp -p NRestarts
                                   -> ActiveEnterTimestamp=Fri 2026-11-20 19:51:50 -05, NRestarts=0
                                      (daemon never restarted)
    .State.OOMKilled on all four   -> false (measured 2026-11-27, unchanged)

Journal-based attribution is NOT available on this host:
    journalctl --list-boots        -> one boot only, FIRST ENTRY Sat 2026-11-28 11:55:26 -05
    journalctl --disk-usage        -> "Archived and active journals take up 1G"
The 2026-11-23 window has been rotated out (1 line for both `-u docker` and `-k` in
13:00-14:00Z). Cause of the take-down therefore remains unattributed; it is not OOM, not a
daemon restart, and not a reboot.

## Arm 4 — the owner gate has not moved

    stat -c '%n mtime=%y size=%s' ~/dexdat/dexdat-core/.env
    .env mtime=2026-11-22 08:59:11 -0500 size=1083
    docker inspect --format created=... dexdat-core-consensus-1  -> 2026-11-22T13:59:24Z

The container was created 13 s after that .env was last written and the key has not been rotated
since (the file is unchanged through today), so the frozen `DEEPSEEK_API_KEY` still ending 6e23
that the row records as HTTP 401 is the same key. No tick reads or copies the key.

## Arm 5 — gate self-proof at this tip

    bash scripts/battery/deploy_artifact_check_selfproof.sh   -> self-proof: 14 passed, 0 failed
    (tail: PASS void: docker daemon unreachable rc=2 verdict=VOID; PASS void: master unresolvable
     rc=2 verdict=VOID; PASS green: --json machine-readable verdict rc=0 verdict=GREEN)

The drift gate itself is sound at db8adc67; it is RED because the artifact is old, not because
the check is broken.

## Host context (not the row's arms)

    df -h /            -> /dev/nvme0n1p2 1.8T 1.5T 268G 85% /
    uptime             -> load average: 9.37, 9.01, 9.53
    docker system df   -> TIMED OUT at 120 s (UNMEASURED this fire; not retried, it is a broad sweep)
    journalctl -t mem-monitor ... MEM_SNAP -> user-1000.slice events=[... oom 158 oom_kill 96 ...],
      cgroup_cur=37.4G cgroup_peak=54.0G of MemTotal 59.6G, avail=37.4G/59.6G
    journalctl -k since 2026-11-29 -> 130 x "cgroup: fork rejected by pids controller in
      /system.slice/mem-monitor.service"; that unit has TasksMax=5 for a bash script that pipes
      through awk/ps/grep, so its snapshots are producing fork-retry warnings.

These are uid-1000/docker-host readings, NOT attribution for the 11-23 docker exits (different
cgroup slice). Filed here as host context only; the mem-monitor TasksMax and journal-retention
items belong to host/monitoring ownership, not to this row.

## Verdict for this fire

Row stays PENDING. Arms 2/4/5 of the row's acceptance cannot be met while (a) the compose-project
Postgres containers are down, (b) the frozen provider key is HTTP-401, and (c) the rebuild lives in
another project's compose stack (~/dexdat/dexdat-core). No restart performed: a restart is not a
probe, and an unkeyed recreate would green arms 1-3 while leaving the product dead (the exact
failure the 2026-11-22 note warned about).

Owner remedy ladder (unchanged, now with the take-down fact):
 1. supply a valid provider key for the sidecar env (owner-gated; do not read/copy the 6e23 key);
 2. bring the compose-project Postgres back first (dexdat-core-postgres-1, df1120-postgres-1),
    because a sidecar recreated against a dead DB re-enters the claim/reaper loop;
 3. rebuild from current main with UPSTREAM_SHA = the deployed consensus commit, recreate BOTH
    compose projects (dexdat-core-consensus-1 :8380, df1120-consensus-1 :18380) or state which
    one serves traffic;
 4. update deploy/deployed-artifact.json (arm 3) and re-run the gate + self-proof (arm 4), then
    grade arm 5 from a window containing a SUCCEEDING planning burst, not merely an absent 401.
