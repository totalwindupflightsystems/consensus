#!/usr/bin/env bash
# Sample container state and a host TCP listener, not application readiness.
# Usage: bash scripts/check-sidecar-liveness.sh [--container NAME] [--port PORT]
# Exit: 0 UP, 1 DOWN, 2 unable to measure or invalid arguments.
set -u

container=dexdat-core-consensus-1
port=8380

while [ "$#" -gt 0 ]; do
    case "$1" in
        --container|--port)
            option=$1
            if [ "$#" -lt 2 ] || [ -z "$2" ]; then
                printf 'UNKNOWN reason=missing-argument option=%s\n' "$option"
                exit 2
            fi
            if [ "$option" = --container ]; then container=$2; else port=$2; fi
            shift 2
            ;;
        -h|--help)
            printf '%s\n' 'Usage: bash scripts/check-sidecar-liveness.sh [--container NAME] [--port PORT]' 'Defaults: dexdat-core-consensus-1, 8380. Exit: 0 UP, 1 DOWN, 2 unable to measure or invalid arguments.'
            exit 0
            ;;
        *) printf 'UNKNOWN reason=invalid-argument\n'; exit 2 ;;
    esac
done

if [[ ! "$container" =~ ^[a-zA-Z0-9][a-zA-Z0-9_.-]*$ ]] || [[ ! "$port" =~ ^[0-9]{1,5}$ ]] || (( 10#$port < 1 || 10#$port > 65535 )); then
    printf 'UNKNOWN reason=invalid-target\n'
    exit 2
fi
port=$((10#$port))

if ! state=$(docker inspect --format '{{.State.Status}}' "$container" 2>/dev/null) || [ -z "$state" ]; then
    printf 'UNKNOWN container=%s state=unknown listener=unknown port=%s reason=docker-inspect-failed\n' "$container" "$port"
    exit 2
fi
if ! listeners=$(ss -H -ltn "sport = :$port" 2>/dev/null); then
    printf 'UNKNOWN container=%s state=%s listener=unknown port=%s reason=ss-failed\n' "$container" "$state" "$port"
    exit 2
fi
listener=no
[ -z "$listeners" ] || listener=yes
if [ "$state" = running ] && [ "$listener" = yes ]; then
    printf 'UP container=%s state=%s listener=%s port=%s\n' "$container" "$state" "$listener" "$port"
    exit 0
fi
printf 'DOWN container=%s state=%s listener=%s port=%s\n' "$container" "$state" "$listener" "$port"
exit 1
