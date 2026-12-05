#!/bin/sh
# INT-CI-CONSENSUS-005 host-load generator: N CPU hogs, all self-terminating.
# Usage: intci005-load-hogs.sh [seconds] [count]
SECS="${1:-150}"
COUNT="${2:-10}"
i=0
while [ "$i" -lt "$COUNT" ]; do
    timeout "${SECS}s" yes > /dev/null &
    i=$((i + 1))
done
wait
echo "load-hogs: all $COUNT generators exited (window ${SECS}s)"
