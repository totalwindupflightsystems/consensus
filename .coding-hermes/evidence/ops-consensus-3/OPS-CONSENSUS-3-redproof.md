# OPS-CONSENSUS-3 red-proof

Measured in `/home/kara/worktrees/consensus-OPS-CONSENSUS-3` at base
`966147b7f8d9814ebcd08049e7cf81438a8821bc`. The probe samples a container
state and a host TCP listener; it does not prove application readiness or port
ownership.

## DOWN: deployed target

```text
$ bash scripts/check-sidecar-liveness.sh; rc=$?; printf 'rc=%s\n' "$rc"
DOWN container=dexdat-core-consensus-1 state=exited listener=no port=8380
rc=1
```

## UP: disposable positive control

The host listener below was Docker's published-port proxy; the scratch
container did not run an application server. This deliberately proves only the
specified two-signal contract, not application health.

```text
$ docker run -d --pull=never --name ops-consensus-3-liveness-scratch -p 127.0.0.1:18381:80 alpine:latest /bin/sh -c 'while :; do sleep 3600; done'
13979d9bba1f82b40de018d86c3bfb179155455067959180daee342b945236da
$ bash scripts/check-sidecar-liveness.sh --container ops-consensus-3-liveness-scratch --port 18381; rc=$?; printf 'rc=%s\n' "$rc"
UP container=ops-consensus-3-liveness-scratch state=running listener=yes port=18381
rc=0
$ docker rm -f ops-consensus-3-liveness-scratch && docker ps -a --filter name=^/ops-consensus-3-liveness-scratch$ --format '{{.Names}} {{.Status}}' && ss -H -ltn 'sport = :18381'
ops-consensus-3-liveness-scratch
```

The cleanup command exited 0. The `docker ps -a` and `ss` commands produced no
output after the removal line. An initial scratch attempt using `httpd` failed
because that executable was absent; the created scratch container was removed
before the successful invocation above.

## UNKNOWN: missing container

```text
$ bash scripts/check-sidecar-liveness.sh --container no-such-ops-consensus-3 --port 18381; rc=$?; printf 'rc=%s\n' "$rc"
UNKNOWN container=no-such-ops-consensus-3 state=unknown listener=unknown port=18381 reason=docker-inspect-failed
rc=2
```

## Additive: unchanged deployed-artifact gate

```text
$ bash scripts/check-deployed-artifact.sh; rc=$?; printf 'rc=%s\n' "$rc"
=== dexdat-consensus deployed-artifact check (DEPLOY-CONSENSUS-1) ===
repo                  : /home/kara/worktrees/consensus-OPS-CONSENSUS-3
container             : dexdat-core-consensus-1 (state: exited)
image                 : sha256:457d36f5d0bb0296885101eefdb2603a9773c84622d51b0586facaa11aaa7bc7 (created 2026-11-17T13:20:45.664049152-05:00)
deployed stamp        : bcf2338a07a25c8af1332d45d964689123da1833  [source: image-label:org.opencontainers.image.revision]
recorded deployment   : bcf2338a07a25c8af1332d45d964689123da1833  (/home/kara/worktrees/consensus-OPS-CONSENSUS-3/deploy/deployed-artifact.json)
master                : 966147b7f8d9814ebcd08049e7cf81438a8821bc  (policy: equal, ref: origin/main)
commits behind master : 573
drift repair in image : present
verdict               : RED
reason                : drift: deployed bcf2338a07a25c8af1332d45d964689123da1833 is 573 commits behind master 966147b7f8d9814ebcd08049e7cf81438a8821bc (policy=equal)
rc=1
```

## Additive: unchanged 14-arm self-proof

```text
$ mkdir -p .ops-consensus-3-tmp && TMPDIR="$PWD/.ops-consensus-3-tmp" bash scripts/battery/deploy_artifact_check_selfproof.sh; rc=$?; printf 'rc=%s\n' "$rc"; rmdir .ops-consensus-3-tmp
fatal: cannot force update the branch 'master' used by worktree at '/home/kara/worktrees/consensus-OPS-CONSENSUS-3/.ops-consensus-3-tmp/deploy-artifact-selfproof.4nvFr2/repo'
=== check-deployed-artifact.sh self-proof (DEPLOY-CONSENSUS-1) ===
gate : /home/kara/worktrees/consensus-OPS-CONSENSUS-3/scripts/check-deployed-artifact.sh
repo : /home/kara/worktrees/consensus-OPS-CONSENSUS-3/.ops-consensus-3-tmp/deploy-artifact-selfproof.4nvFr2/repo   A=0dc5d21a5 B=f3eeb2326 C=7881740ba

PASS  green: identity+master+repair (ref fallback) rc=0 verdict=GREEN
PASS  red: drift, master ahead (policy equal)      rc=1 verdict=RED
PASS  green: same drift accepted (policy ancestor) rc=0 verdict=GREEN
PASS  red: live stamp != recorded deployment       rc=1 verdict=RED
PASS  red: artifact carries no revision stamp      rc=1 verdict=RED
PASS  green: in-image file stamp fallback          rc=0 verdict=GREEN
PASS  red: repair absent from deployed binary      rc=1 verdict=RED
PASS  red: deployed revision unknown to repo       rc=1 verdict=RED
PASS  red: diverged from master (not ancestor)     rc=1 verdict=RED
PASS  red: no recorded deployment file             rc=1 verdict=RED
PASS  void: container absent                       rc=2 verdict=VOID
PASS  void: docker daemon unreachable              rc=2 verdict=VOID
PASS  void: master unresolvable                    rc=2 verdict=VOID
PASS  green: --json machine-readable verdict       rc=0 verdict=GREEN

self-proof: 14 passed, 0 failed
rc=0
```

The self-proof emitted the displayed Git fatal warning but continued and
reported all 14 arms passing; it was not modified.

## Scheduling handoff

Proposed command (from this repository): `bash scripts/check-sidecar-liveness.sh`.
Proposed cadence: every 5 minutes; alert on exits 1 and 2. Enabling or adjusting
cron job `91fcc040cd3d`, reported currently `enabled=false`, is Bane-owned fleet
configuration and was not performed by the worker. The separate owner-gated
redeployment remains OPS-CONSENSUS-2.
