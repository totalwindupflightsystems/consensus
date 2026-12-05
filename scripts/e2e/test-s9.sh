#!/usr/bin/env bash
# Regression test for s9's selector contract; no server, model or stub needed.
# (The scenario itself boots a server + embeddings proxy — that live leg is the
# runner's job: scripts/e2e/harness-scenarios.sh --scenarios s9_compaction.)
set -eu
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
runner="$ROOT/scripts/e2e/harness-scenarios.sh"

# Selector contract: the bare prefix and the full id both select s9 only.
[ "$(bash "$runner" --scenarios s9 --dry-run)" = 'scenario: s9_compaction' ]
[ "$(bash "$runner" --scenarios s9_compaction --dry-run)" = 'scenario: s9_compaction' ]

# An unknown token still refuses with exit 2 — never a green zero-scenario run.
rc=0
bash "$runner" --scenarios s99 --dry-run >/dev/null 2>&1 || rc=$?
[ "$rc" -eq 2 ]

# The scenario is registered in the ALL registry and defines the emit-backed
# scenario function.
grep -q ' s9_compaction' "$runner"
grep -q '^s9_compaction() {' "$runner"

printf 's9 selector contract checks passed\n'
