#!/usr/bin/env bash
# Regression test for s15's selector and acceptance checks; no server or model.
set -eu
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
runner="$ROOT/scripts/e2e/harness-scenarios.sh"
[ "$(bash "$runner" --scenarios s15 --dry-run)" = 'scenario: s15_task_completion' ]
state=$(mktemp -d "${TMPDIR:-/tmp}/s15-test.XXXXXX")
trap 'rm -rf "$state"' EXIT
# Load the real scenario function without executing the runner's boot section.
eval "$(awk '/^s15_task_completion\(\) \{/{in_fn=1} in_fn{print} in_fn && /^\}$/{exit}' "$runner")"
new_session() { printf 'test-session'; }
ws_dir() { printf '%s/workspace' "$state"; }
emit() { printf '%s %s %s\n' "$1" "$2" "$3"; }
LEG_TIMEOUT=1
say() { :; }
await_idle() {
  case "$case_name" in
    good|broken)
      printf '\n// TASK-COMPLETED-VERSION\n' >> "$state/workspace/version.go"
      printf '\n// TASK-COMPLETED-MAIN\n' >> "$state/workspace/cmd/consensus/main.go"
      if [ "$case_name" = broken ]; then printf '\ninvalid syntax here\n' >> "$state/workspace/version.go"; fi ;;
    missing) : ;;
  esac
}
for case_name in good missing broken; do
  rm -rf "$state/workspace"
  if s15_task_completion > "$state/result" 2>&1; then rc=0; else rc=$?; fi
  case "$case_name:$rc" in good:0|missing:1|broken:1) ;; *) printf 'unexpected %s exit %s\n' "$case_name" "$rc"; exit 1 ;; esac
done
printf 's15 selector and acceptance checks passed\n'
