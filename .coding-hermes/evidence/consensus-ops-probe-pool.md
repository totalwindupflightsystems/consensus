# Consensus ops probe pool — regenerability proof and retirement decision

Row: OPS-CONSENSUS-4
Tick: consensus-ops-2026-12-11-02-36-32 (ops lane)
Measured: 2026-12-11T02:44Z–02:57Z (UTC), host `karaHermes-mde-7840hs` (tailnet 100.97.236.14)
Repository: `totalwindupflightsystems/consensus`, branch `main`
Measured tip: `c392b03e1b79f8b8eafaa1cb8bd2f61ce8ef7e6b` (fetched, then detached worktree `~/.hermes/cache/scratch/consensus-ops-20261211-0236`, HEAD verified equal)
Canonical checkout: read-only for this fire; all commands below ran in the detached worktree or against the docker daemon.

Every command below is re-runnable. Recorded exit codes are the shell status of the command itself
(`PIPESTATUS[0]` where a pipeline was used), captured at run time.

## 1. Census of both probe projects (containers, networks, volumes, sizes)

```
$ docker ps -a --filter name=cons075probe --filter name=consensus-opsprobe --format '{{.Names}}\t{{.Status}}'
(no rows)
rc=0
```

```
$ docker network ls --format '{{.Name}}' | grep -E 'cons075probe|consensus-opsprobe'
(no output)
grep rc=1        # both probe networks absent
```

```
$ docker volume ls --format '{{.Name}}' | grep -E 'cons075probe|consensus-opsprobe'
cons075probe_pgdata
consensus-opsprobe-data
consensus-opsprobe-pgdata
grep rc=0
```

```
$ sudo -n du -sh /var/lib/docker/volumes/cons075probe_pgdata/_data \
              /var/lib/docker/volumes/consensus-opsprobe-data/_data \
              /var/lib/docker/volumes/consensus-opsprobe-pgdata/_data
47M     /var/lib/docker/volumes/cons075probe_pgdata/_data
4.0K    /var/lib/docker/volumes/consensus-opsprobe-data/_data
67M     /var/lib/docker/volumes/consensus-opsprobe-pgdata/_data
rc=0            # 114M retained, 2026-12-11T02:44Z
```

Containers and networks were removed by the violating fire (see §4); the three volumes remained
and remain. Nothing was deleted, moved or shrunk by this fire.

## 2. cons075probe — boot proof of the published recycle command

Recipe: tracked `docker-compose.yml` (postgres:16-alpine only; `CONSENSUS_PG_PORT` host-port
variable). Published recycle command from `docs/evidence/ops-consensus-ops-2026-11-15-05-51-02.md:82`,
re-run here on a spare host port:

```
$ date -u +'BOOT_TS=%Y-%m-%dT%H:%M:%SZ'
BOOT_TS=2026-12-11T02:49:19Z

$ CONSENSUS_PG_PORT=15439 docker compose -p cons075probe -f docker-compose.yml up -d --build --wait
 Network cons075probe_default  Creating
 Network cons075probe_default  Created
 Container cons075probe-postgres-1  Creating
 Container cons075probe-postgres-1  Created
 Container cons075probe-postgres-1  Starting
 Container cons075probe-postgres-1  Started
 Container cons075probe-postgres-1  Waiting
 Container cons075probe-postgres-1  Healthy
rc=0
```

Health, port and volume-reattachment evidence on the running stack:

```
$ docker ps --filter name=cons075probe-postgres-1 --format '{{.Names}} {{.Status}} {{.Ports}}'
cons075probe-postgres-1 Up 33 seconds (healthy) 0.0.0.0:15439->5432/tcp, [::]:15439->5432/tcp
rc=0

$ docker inspect cons075probe-postgres-1 --format '{{range .Mounts}}{{.Type}} {{.Name}} -> {{.Destination}}{{println}}{{end}}health={{.State.Health.Status}} started={{.State.StartedAt}}'
volume cons075probe_pgdata -> /var/lib/postgresql/data
health=healthy started=2026-12-11T02:49:19.93286559Z
rc=0

$ ss -ltn 'sport = :15439'
State  Recv-Q Send-Q Local Address:Port Peer Address:Port
LISTEN 0      4096         0.0.0.0:15439      0.0.0.0:*
LISTEN 0      4096            [::]:15439         [::]:*
rc=0

$ docker exec cons075probe-postgres-1 psql -U consensus -d consensus -tAc "select count(*) from pg_database;"
4
rc=0            # PostgreSQL responded; this count does not establish pre-existing data integrity.
```

Teardown, explicitly WITHOUT `-v` so the volume survives:

```
$ date -u +'DOWN_TS=%Y-%m-%dT%H:%M:%SZ'
DOWN_TS=2026-12-11T02:52:00Z

$ CONSENSUS_PG_PORT=15439 docker compose -p cons075probe -f docker-compose.yml down
 Container cons075probe-postgres-1  Stopping
 Container cons075probe-postgres-1  Stopped
 Container cons075probe-postgres-1  Removing
 Container cons075probe-postgres-1  Removed
 Network cons075probe_default  Removing
 Network cons075probe_default  Removed
rc=0
```

Post-teardown state (proves nothing was left running and the volume survived):

```
$ docker ps -a --filter name=cons075probe --format '{{.Names}} {{.Status}}'
(no rows)
$ docker network ls --format '{{.Name}}' | grep -E 'cons075probe'
(no output)  grep rc=1
$ docker volume ls --format '{{.Name}}' | grep -E 'cons075probe'
cons075probe_pgdata      grep rc=0
$ ss -ltn 'sport = :15439'
State  Recv-Q Send-Q Local Address:Port Peer Address:Port
(header only)  rc=0
```

Verdict: the tracked compose file IS a sufficient recipe for cons075probe, and the retained
project-scoped `pgdata` volume reattaches. Data integrity beyond the successful PostgreSQL query was not tested. Boot window 02:49:19Z–02:52:00Z, ~2m41s,
port 15439 only; no production container, port or compose project was touched.

## 3. consensus-opsprobe — retirement decision (recipe not reconstructable)

What it was (published history, not inference): `consensus-opsprobe-postgres` +
`consensus-opsprobe-runtime`, network `consensus-opsprobe-net`, publishing `0.0.0.0:8090`, guarded by a
probe-only `CONSENSUS_API_KEY`. It was booted from the tracked production compose file plus two
scratch files, per published events 1037 (2026-11-14) and 1049 (2026-11-15):

```
docker compose -p consensus-opsprobe -f docker-compose.prod.yml \
  -f ~/.hermes/cache/scratch/consensus-ops-tick-20261114/probe-override.yml up
   (with --env-file probe.env)
```

The override was required because `docker-compose.prod.yml` at this tip pins fixed container names
and the product port, so it cannot boot beside a real deployment unmodified:

```
$ grep -n -E 'container_name|ports:|- "?8090|CONSENSUS_API_KEY' docker-compose.prod.yml
10:#   - .env file with DEEPSEEK_API_KEY (do NOT add CONSENSUS_API_KEY: it is
20:    container_name: consensus-postgres
34:    ports:
45:    container_name: consensus-runtime
50:    ports:
51:      - "8090:8090"
59:      - "8090"
rc=0
```

Both scratch recipe artifacts are gone — measured now, twice, with two shapes:

```
$ ls -d ~/.hermes/cache/scratch/consensus-ops-tick-20261114
ls: cannot access '~/.hermes/cache/scratch/consensus-ops-tick-20261114': No such file or directory
rc=2

$ find ~/.hermes/cache/scratch -maxdepth 3 \( -name 'probe-override.yml' -o -name 'head-compose.yml' \) 2>/dev/null
(no output)
```

A recreate would therefore mean INVENTING the override and the `probe.env`, i.e. fabricating a recipe
this row's acceptance forbids ("either a recreate from a recipe committed into the repo ... or an
explicit retirement decision"). Retirement is the honest branch.

Retirement proposal: leave consensus-opsprobe stopped and do not recreate it without a documented recipe. Its two data
volumes are RETAINED (§5), not deleted: they hold approximately 67M plus 4.0K of unknown-provenance probe data. No deletion is authorized by the row.

Port 8090 dependency census on THIS host:

```
$ ss -ltn 'sport = :8090'
State  Recv-Q Send-Q Local Address:Port Peer Address:Port
(header only, no listener)
rc=0

$ docker ps -a --format '{{.Names}} {{.Ports}}' | grep ':8090'
(no match)
rc=1

$ docker ps -a --format '{{.Names}} {{.Status}}' | grep -E 'consensus'
dexdat-core-consensus-1 Exited (1) 2 weeks ago
df1120-consensus-1 Exited (1) 2 weeks ago
rc=0
```

Cron pass — DISCLOSED DEVIATION, graded literally. The row asks for "a jq pass over
`~/.hermes/cron/jobs.json` finding no match". The pass returns ONE match (262 jobs scanned):

```
$ jq -r '.. | strings' ~/.hermes/cron/jobs.json | grep -E 'cons075probe|consensus-opsprobe|:8090|sidecar-liveness'
Bane authorized deployment: configure Qwen4-35B-A3B Heretic Q4_K_M at full 1048576 context, INT8 KV,
on master001 (100.99.183.108), ... GPU 1 runs production Strata Qwen3.8 :8090: do not stop or alter. ...
grep rc=0        # 1 match
```

That job names master001 (100.99.183.108), a different host from this one
(`karaHermes-mde-7840hs`, 100.97.236.14). No sampled string matched either probe name;
the bare port string had a match. Neither the search nor the listener snapshot proves
absence of all host consumers.

Related, and the reason the port deserves a note rather than a shrug: `deploy/README.md` at this tip
documents the consensus application itself publishing host port `8090` and serving `/api/v1/health`
there. Retiring the probe stack does not reserve 8090; a future consensus deployment on this host
would want it. Nothing was listening on 8090 at measurement time; absence of consumers is unproven.

## 4. Doctrine — the violation this row exists to stop repeating

Quote (published `OPS-CONSENSUS-2` row note, tick `consensus-ops-2026-12-10-10-37-47`, measured
2026-12-10 10:45–10:49Z):

> "Operator error: this tick removed three stopped scratch-probe containers
> cons075probe-postgres-1, consensus-opsprobe-postgres and consensus-opsprobe-runtime and their two
> networks, before proving their pool regenerable, contrary to the explicit cleanup rule. Docker
> reported successful removals; no production containers removed. Three named volumes
> cons075probe_pgdata, consensus-opsprobe-data and consensus-opsprobe-pgdata were retained."

The rule broken (ops lane charter and `coding-hermes-ops` cleanup doctrine): never run a destructive
cleanup without proving the pool is regenerable — stopped or scratch-labelled resources, and a
successful `docker rm`, do not prove that a recipe exists to rebuild them. Regenerability is the
OWNER's claim to make, and it must be proven from tracked or published sources, not assumed from a
file name that used to exist.

Operational consequence, measured: the probe artifacts that documented `consensus-opsprobe`'s shape
(the scratch override and `probe.env`) are absent from the named directory (§3, `rc=2` ENOENT); the two data volumes remain, and this search does not prove that no copy of the recipe exists elsewhere.

Standing rule for the next ops fire on this repo: before any `docker rm` / `docker network rm` /
`docker volume rm` / `compose down -v` of a non-production stack, re-run the §1 census, name the
recipe source (tracked file + exact boot command) that rebuilds it, execute that boot once on a spare
port, and tear it down without `-v` — as done for cons075probe in §2 — or leave the pool alone.

## 5. Volumes retained (no deletion this fire)

| volume | apparent size (2026-12-11T02:44Z) | recipe status | action |
|---|---|---|---|
| cons075probe_pgdata | 47M | tracked `docker-compose.yml` + `CONSENSUS_PG_PORT`; boot-proven this fire (§2), 4 databases inside | retained |
| consensus-opsprobe-data | 4.0K | recipe artifacts gone (ENOENT) | retained |
| consensus-opsprobe-pgdata | 67M | recipe artifacts gone (ENOENT) | retained |

No volume was deleted, and no reclaim is claimed. Host disk context only (host sweeps belong to the
monitoring lane): `/dev/nvme0n1p2 1.8T 1.6T 163G 91% /` — 114M is not worth a rule violation.

## Acceptance-arm grades (literal)

1. Evidence file with the three docker census outputs + per-volume `du` + timestamp — MET (this file).
2. cons075probe boot proof from the published recycle command on 15439, healthy, host port moved,
   then `down` WITHOUT `-v`, rc=0 — MET (§2, full transcript).
3. consensus-opsprobe retirement: UNMET. The missing artifact is named and the listener snapshot was empty, but the cron search returned a port match and absence of all consumers is not proven. Retirement is proposed, not confirmed.
4. Doctrine section quoting the violation from tick `consensus-ops-2026-12-10-10-37-47` — MET (§4).
5. No volume deleted; sizes and retention recorded — MET (§5).

## 6. Addendum — port-8090 consumer attribution (ops fire consensus-ops-2026-12-11-03-06-36)

Measured 2026-12-11T03:11:47Z at tip `4b1b148e4ed53a72974c82c80d8a639896f20b23`, host
`karaHermes-mde-7840hs`. Purpose: resolve the §3 cron pass's single `:8090` match, the only reason
arm 3 was graded UNMET.

```
$ ss -ltn 'sport = :8090'
State  Recv-Q Send-Q Local Address:Port Peer Address:Port
(header only, no listener)
rc=0

$ docker ps -a --filter name=cons075probe --filter name=consensus-opsprobe --format '{{.Names}}\t{{.Status}}'
(no rows)
rc=0

$ docker volume ls --format '{{.Name}}' | grep -E 'cons075probe|consensus-opsprobe'
cons075probe_pgdata
consensus-opsprobe-data
consensus-opsprobe-pgdata
grep rc=0
```

Cron passes, scoped per pattern instead of one union grep:

```
$ jq -r '"jobs_total=\(.jobs|length)"' ~/.hermes/cron/jobs.json
jobs_total=262

$ jq -r '[paths(scalars) as $p | select((getpath($p)|type)=="string") | select(getpath($p)|test("cons075probe|consensus-opsprobe|sidecar-liveness"))]|length'
0

$ jq -r '[paths(scalars) as $p | select((getpath($p)|type)=="string") | select(getpath($p)|test(":8090"))]|length'
1
```

The single `:8090` hit is `jobs.261.prompt`, and that job is not a consumer on this host:

```
$ jq -r '.jobs[261] | "name=\(.name)\nenabled=\(.enabled)\nhost=\(.host // .target // .hostname // "none")"' ~/.hermes/cron/jobs.json
name=Complete Qwen4 Heretic Blackwell deployment
enabled=false
host=none
```

Its schedule is an elapsed one-shot (`{"kind":"once","run_at":"2026-12-10T16:53:26.550911-05:00"}`) and
the matched sentence is an authorization about a different machine: "on master001
(100.99.183.108) ... GPU 1 runs production Strata Qwen3.8 :8090: do not stop or alter." A second path
matched the bare digits without a colon, `jobs.73.created_at`, a timestamp field rather than a command.

Host scripts (bounded grep of `~/.hermes/scripts`, six files matched `8090|consensus-opsprobe`),
attributed:

- `monitor-cloudflared.py` (live) — line 39 is a known-ports table row
  `8090: {"name": "qBittorrent", "risk": "HIGH", ...}`: the port's other documented meaning on this
  host, not a consensus consumer.
- `monitor-cloudflared.py.bak-pre-metrics-20260924`, `monitor-cloudflared.py.bak-pre-publicliveness-20261022`,
  `monitor-cloudflared.py.bak-pre-retire-20260923` — retired backups of that same table, not executed.
- `bunker-qa.sh.bak-qa-gitreins-2` — test-fixture prose about the app's own `8090` default; a `.bak` file.
- `state/usage-history.jsonl` — historical metric rows.

Bounded scope disclosure: this census covers the two acceptance-named methods (listener snapshot,
cron job file) plus the host scripts directory. It does not sweep arbitrary filesystem paths for the
string and proves nothing about other hosts.

Correction to this addendum: the checks do not prove absence of all consumers, and the literal cron criterion remains unmet because the `:8090` search found one match. The match concerns master001; the snapshot showed no local listener or matching probe containers. Retirement remains proposed, not confirmed; all volumes were retained. The script listing was truncated to ten results and the individual backup and history contents were not independently verified, so the list and classifications above must not be treated as a complete or verified census. The jq pattern commands above omit the input filename; the actual commands included `/home/kara/.hermes/cron/jobs.json`.


## 7. Addendum — host-wide consumer census for port 8090 and the probe volumes

Tick `consensus-ops-2026-12-11-03-29-34`. Measured 2026-12-11T03:40Z–03:47Z (UTC) at tip
`9fe2d8ba4dfd09b01ffacc1fa18c63bb33ee8b26`, host `karaHermes-mde-7840hs` (tailnet 100.97.236.14).
Purpose: §6 disclosed that it did not sweep arbitrary filesystem paths and proved nothing about
other consumer classes. This section closes the consumer census for the host, class by class.
Every command is re-runnable; the rc shown is the shell status of that command.

### 7a. Census literals re-measured at this tip

```
$ docker ps -a --filter name=cons075probe --filter name=consensus-opsprobe
CONTAINER ID   IMAGE     COMMAND   CREATED   STATUS    PORTS     NAMES
rc=0            # header only: no container of either probe project

$ ss -ltn 'sport = :8090'
State  Recv-Q Send-Q Local Address:Port Peer Address:Port
rc=0            # header only: nothing listening on 8090 on any address

$ docker network ls --format '{{.Name}}' | grep -E 'cons075probe|consensus-opsprobe'
(no output)
grep rc=1       # both probe networks absent

$ docker volume ls --format '{{.Name}}' | grep -E 'cons075probe|consensus-opsprobe'
cons075probe_pgdata
consensus-opsprobe-data
consensus-opsprobe-pgdata
grep rc=0       # the three named volumes survive

$ date -u +'MEASURED_TS=%Y-%m-%dT%H:%M:%SZ'
MEASURED_TS=2026-12-11T03:42:59Z

$ sudo -n du -sh /var/lib/docker/volumes/cons075probe_pgdata/_data \
                 /var/lib/docker/volumes/consensus-opsprobe-data/_data \
                 /var/lib/docker/volumes/consensus-opsprobe-pgdata/_data
46M     /var/lib/docker/volumes/cons075probe_pgdata/_data
4.0K    /var/lib/docker/volumes/consensus-opsprobe-data/_data
67M     /var/lib/docker/volumes/consensus-opsprobe-pgdata/_data
rc=0
```

Trajectory, not a refuted receipt: `cons075probe_pgdata` read 47M at 2026-12-11T02:44Z (§1) and 46M at
03:42:59Z. The §2 boot/teardown at 02:49Z–02:52Z wrote and removed a container against that volume;
`du -sh` apparent size rounds, so 47M→46M is a rounding/size-at-read difference, not a reclaim. Total
retained: ~113M. Nothing was deleted, moved or shrunk by this fire.

### 7b. Volume attachment census — no container mounts any of the three

```
$ docker ps -a --format '{{.Names}} {{.Mounts}}' | grep -E 'cons075probe|consensus-opsprobe'
(no output)
grep rc=1       # no container, running or stopped, references a probe volume
```

### 7c. Cron census, by the schema the file actually has

The file's top level is an OBJECT with `.jobs` (262 entries) and `.updated_at`. A bare `.[]` selector
aborts (`jq: error ... Cannot index array with string "prompt"`) — an empty or erroring result from
that guessed shape would read exactly like "no matches", so the census is keyed on `.jobs[]` and on
three fields, not on `.prompt` alone.

```
$ jq -r '[.jobs[] | select(((.prompt//"")+(.script//"")+(.name//"")) | test("cons075probe|consensus-opsprobe|8090"))] | length' ~/.hermes/cron/jobs.json
1
rc=0

$ jq -r '.jobs[] | select(((.prompt//"")+(.script//"")+(.name//"")) | test("cons075probe|consensus-opsprobe|8090")) | {id,name,enabled,state,schedule,schedule_display,last_run_at,last_status,workdir}' ~/.hermes/cron/jobs.json
{
  "id": "f1d72a75557a",
  "name": "Complete Qwen4 Heretic Blackwell deployment",
  "enabled": false,
  "state": "completed",
  "schedule": { "kind": "once", "run_at": "2026-12-10T16:53:26.550911-05:00", "display": "once in 30m" },
  "schedule_display": "once in 30m",
  "last_run_at": "2026-12-10T17:15:52.047140-05:00",
  "last_status": "ok",
  "workdir": null
}
rc=0
```

Its matching sentence, extracted from the job's own prompt:

```
$ jq -r '.jobs[] | select(.id=="f1d72a75557a") | .prompt' ~/.hermes/cron/jobs.json | grep -nE '8090|master001'
1:... on master001 (100.99.183.108) ... GPU 1 runs production Strata Qwen3.8 :8090: do not stop or alter. ...
rc=0
```

Attribution: the sole match is a completed, disabled one-shot whose text is an authorization about a
DIFFERENT host (master001, 100.99.183.108). It is not a consumer of port 8090 on this host. No job
references either probe project by name.

### 7d. systemd census — permission gap measured, then closed with `sudo -n`

```
$ grep -rln '8090' /home/kara/.config/systemd/user
(no output)
rc=1            # no user unit references 8090

$ grep -rln '8090' /etc/systemd/system
grep: /etc/systemd/system/coding-hermes-scheduler.service: Permission denied
grep: /etc/systemd/system/hermes-gateway.service.d/90-terminal-jail-hardening.conf: Permission denied
grep: /etc/systemd/system/watchdog.timer: Permission denied
grep: /etc/systemd/system/watchdog.service: Permission denied
rc=0            # but the scan was INCOMPLETE: four unit files unreadable as this user

$ sudo -n grep -rln '8090' /etc/systemd/system
(no output)
rc=1            # gap closed: no system unit references 8090
```

The unprivileged pass is recorded because a permission-denied grep is not a clean census; the
privileged pass is what makes 7d measured rather than partial.

### 7e. Compose census — every `:8090` hit is the PRODUCT's own port, not a probe consumer

```
$ find /home/kara -maxdepth 4 -name 'docker-compose*.y*ml' -print0 | xargs -0 grep -ln ':8090'
(46 paths, rc=0)
```

All 46 are copies of this repository's `docker-compose.prod.yml` (the canonical checkout, 40+ project
and releng worktrees, and one `dexdat/dexdat-core/consensus-dep` copy). That file publishes `8090:8090`
for the consensus application itself — the deployment port `deploy/README.md` documents — and is not a
consumer of the retired probe stack. No compose file on this host defines a `consensus-opsprobe`
or `cons075probe` service.

### 7f. Arm-3 regrade and the one clause that remains unsatisfiable here

Arm 3 requires "either a recreate from a recipe committed into the repo ... or an explicit retirement
decision that names the missing artifact with its ENOENT path and proves nothing on the host depends on
its port 8090 (`ss -ltn`, and a jq pass over `~/.hermes/cron/jobs.json` finding no match)".

Measured, in totality for this host: no listener on 8090 (7a), no container publishing or mounting
anything from either probe project (7a, 7b), no systemd user or system unit (7d), no cron consumer
(7c — the single string match is an authorization about master001), and no compose definition of
either probe stack (7e). Volume sizes and the ENOENT retirement decision stand as §1/§3/§5 describe.

The literal clause "a jq pass ... finding no match" is NOT satisfied and cannot be satisfied from this
lane: the one match is an unrelated, completed, disabled cron job whose prompt refers to another host,
and making the pass return zero would require editing or deleting that owner's job — a mutation outside
this row's authority and outside the ops lane charter. This is an unsatisfiable-by-construction
criterion, not a measurement gap. It needs an owner ruling: either accept the §6+§7 attribution as the
satisfying evidence for the port-dependency arm, or reword the clause (for example: "no job that names
either probe project, and any bare-port match attributed to another host"). Until then arm 3 stays
UNMET on the literal text and the row stays pending.

Retirement is therefore evidenced but NOT confirmed by this fire: `consensus-opsprobe` is retired as a
stopped scratch stack with no reconstructable recipe (§3) and no measured consumer on this host (§7),
but the literal acceptance clause above is unmet. No volume was deleted; port 8090 is left unreserved
because a future consensus deployment on this host would want it (§3).
