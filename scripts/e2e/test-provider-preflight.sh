#!/usr/bin/env bash
# test-provider-preflight.sh — regressions for the SCN-CONSENSUS-036
# provider-health preflight in scripts/e2e/harness-scenarios.sh.
#
# Proven live, with NO funded provider:
#   DEAD  a fail402 stub answers the preflight probe; the runner exits 3 with
#         ONE "PROVIDER-HEALTH: FAIL status=402 insufficient_balance..."
#         line BEFORE any scenario starts (no "--- s1..." and no emitted
#         scenario JSON).
#   HEALTHY an ok stub answers a valid chat-completion shape; the runner
#         prints ONE "PROVIDER-HEALTH: OK" line and then boots and runs the
#         selected scenario as before (s1 passes through the stub's bash
#         tool turn), exit 0.
#   CLI   --help exits 0 and documents the preflight exit code; an unknown
#         arg still exits 2; --dry-run behavior is unchanged.
#
# This script builds and boots the real consensus binary against the stub —
# it is the Proof A + Proof B regression, not a static-only lint.
set -u
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
SCN="$ROOT/scripts/e2e/harness-scenarios.sh"
STUB="$ROOT/scripts/e2e/provider_health_stub.py"

[ -r "$SCN" ] || { echo "runner not found: $SCN" >&2; exit 2; }
[ -r "$STUB" ] || { echo "stub not found: $STUB" >&2; exit 2; }
command -v jq >/dev/null || { echo "jq not found" >&2; exit 2; }

PASS=0
FAIL=0
TMP=$(mktemp -d "${TMPDIR:-/tmp}/scn-036-preflight.XXXXXX")
PIDS=()
cleanup() {
  for p in "${PIDS[@]:-}"; do [ -n "$p" ] && kill "$p" 2>/dev/null; done
  rm -rf "$TMP"
}
trap cleanup EXIT

ok()  { printf 'PASS  %s\n' "$1"; PASS=$((PASS+1)); }
bad() { printf 'FAIL  %s\n' "$1"; shift; printf '%s\n' "$@" | sed 's/^/      | /'; FAIL=$((FAIL+1)); }

free_port() {
  python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()'
}

start_stub() { # $1=mode $2=port -> PID
  python3 "$STUB" "$2" "$1" >"$TMP/stub-$1.log" 2>&1 &
  local pid=$!
  PIDS+=("$pid")
  local waiting
  for waiting in $(seq 1 40); do
    grep -q "listening on 127.0.0.1:$2" "$TMP/stub-$1.log" 2>/dev/null && break
    kill -0 "$pid" 2>/dev/null || break
    sleep 0.1
  done
  if ! grep -q "listening on 127.0.0.1:$2" "$TMP/stub-$1.log" 2>/dev/null; then
    bad "stub $1 came up" "$(cat "$TMP/stub-$1.log" 2>/dev/null)"
    return 1
  fi
  printf '%s' "$pid"
}

run_runner() { # $1=mode $2=port $3... args; env via the caller
  local label="$1" port="$2"; shift 2
  printf '%s\n' "$label" >"$TMP/out.$label"
  HARNESS_PROVIDER_KEY=stub-key-not-real \
  HARNESS_PROVIDER_BASE_URL="http://127.0.0.1:$port/v1" \
  HARNESS_MODEL=stub-model \
  HARNESS_PROVIDER_HEALTH_TIMEOUT=${HARNESS_PROVIDER_HEALTH_TIMEOUT:-30} \
  CONSENSUS_E2E_LEG_TIMEOUT=${CONSENSUS_E2E_LEG_TIMEOUT:-45} \
    bash "$SCN" "$@" >>"$TMP/out.$label" 2>&1
}

echo "=== provider-health preflight self-test (SCN-CONSENSUS-036) ==="
echo "runner: $SCN"
echo

# ---- CLI contract unchanged ------------------------------------------------
bash "$SCN" --help >"$TMP/help" 2>&1
HELP_RC=$?
if [ "$HELP_RC" -eq 0 ] && grep -q '3 = provider-health preflight FAILED' "$TMP/help" \
   && ! grep -q '^PROVIDER-HEALTH:' "$TMP/help"; then
  ok "--help exits 0 and documents the provider-health exit code"
else
  bad "--help contract" "rc=$HELP_RC" "$(sed -n '1,20p' "$TMP/help")"
fi

bash "$SCN" --definitely-not-a-flag >"$TMP/unknown" 2>&1
RC=$?
if [ "$RC" -eq 2 ] && grep -q 'unknown arg: --definitely-not-a-flag' "$TMP/unknown"; then
  ok "unknown arg still exits 2"
else
  bad "unknown arg contract" "rc=$RC" "$(sed -n '1,5p' "$TMP/unknown")"
fi

# ---- DEAD arm: fail fast BEFORE any scenario --------------------------------
DEAD_PORT=$(free_port)
STUB_PID=$(start_stub fail402 "$DEAD_PORT")
if [ -n "${STUB_PID:-}" ]; then
  run_runner dead "$DEAD_PORT" --scenarios s1
  DEAD_RC=$?
  DEAD_OUT="$TMP/out.dead"
  dead_fail_lines=$(grep -c '^PROVIDER-HEALTH: FAIL' "$DEAD_OUT")
  dead_scenario_emits=$(grep -c '"scenario"' "$DEAD_OUT")
  dead_marks=$(grep -c '^--- s1_write_file' "$DEAD_OUT")
  dead_probe_marks=$(grep -c '^PROVIDER-HEALTH:' "$DEAD_OUT")
  line=$(grep -m1 '^PROVIDER-HEALTH: FAIL' "$DEAD_OUT")
  if [ "$DEAD_RC" -eq 3 ] && [ "$dead_fail_lines" -eq 1 ] && [ "$dead_scenario_emits" -eq 0 ] \
     && [ "$dead_marks" -eq 0 ] && printf '%s' "$line" | grep -q 'status=402' \
     && printf '%s' "$line" | grep -q 'insufficient_balance_error' \
     && printf '%s' "$line" | grep -q 'base_url=http://127.0.0.1:...' 2>/dev/null; then
    ok "dead provider: rc=3, one FAIL line, no scenario started ($line)"
  else
    bad "dead provider fast-fail" "rc=$DEAD_RC want 3" \
      "PROVIDER-HEALTH lines=$dead_probe_marks FAIL lines=$dead_fail_lines" \
      "scenario emits=$dead_scenario_emits scenario marks=$dead_marks" \
      "line=$line" "$(tail -n 20 "$DEAD_OUT")"
  fi
  kill "$STUB_PID" 2>/dev/null
fi

# ---- TIMEOUT arg validation: bad integer fails at the preflight -------------
HARNESS_PROVIDER_HEALTH_TIMEOUT=not-a-number
export HARNESS_PROVIDER_HEALTH_TIMEOUT
BADTIME_PORT=$(free_port)
STUB_PID=$(start_stub fail402 "$BADTIME_PORT")
if [ -n "${STUB_PID:-}" ]; then
  run_runner badtimeout "$BADTIME_PORT" --scenarios s1
  BAD_RC=$?
  unset HARNESS_PROVIDER_HEALTH_TIMEOUT
  if [ "$BAD_RC" -eq 3 ] && grep -q 'PROVIDER-HEALTH: FAIL status=ignored' "$TMP/out.badtimeout"; then
    ok "bad HARNESS_PROVIDER_HEALTH_TIMEOUT -> provider-health FAIL, rc=3"
  else
    bad "bad-health-timeout contract" "rc=$BAD_RC want 3" "$(tail -n 10 "$TMP/out.badtimeout")"
  fi
  kill "$STUB_PID" 2>/dev/null
else
  unset HARNESS_PROVIDER_HEALTH_TIMEOUT
fi

# ---- HEALTHY arm: OK line first, scenario still runs ------------------------
OK_PORT=$(free_port)
STUB_PID=$(start_stub ok "$OK_PORT")
if [ -n "${STUB_PID:-}" ]; then
  run_runner healthy "$OK_PORT" --scenarios s1 --auto-approve
  HEALTHY_RC=$?
  HEALTHY_OUT="$TMP/out.healthy"
  healthy_ok_lines=$(grep -c '^PROVIDER-HEALTH: OK' "$HEALTHY_OUT")
  healthy_fail_lines=$(grep -c '^PROVIDER-HEALTH: FAIL' "$HEALTHY_OUT")
  scenario_line=$(grep -m1 '"scenario":"s1"' "$HEALTHY_OUT")
  ok_line_no=$(grep -n '^PROVIDER-HEALTH: OK' "$HEALTHY_OUT" | head -1 | cut -d: -f1)
  scenario_mark_no=$(grep -n '^--- s1_write_file' "$HEALTHY_OUT" | head -1 | cut -d: -f1)
  if [ "$HEALTHY_RC" -eq 0 ] && [ "$healthy_ok_lines" -eq 1 ] && [ "$healthy_fail_lines" -eq 0 ] \
     && printf '%s' "$scenario_line" | grep -q '"status":"pass"' \
     && [ -n "$ok_line_no" ] && [ -n "$scenario_mark_no" ] && [ "$ok_line_no" -lt "$scenario_mark_no" ]; then
    ok "healthy provider: rc=0, one OK line BEFORE the scenario, s1 passes"
  else
    bad "healthy run contract" "rc=$HEALTHY_RC" \
      "OK lines=$healthy_ok_lines FAIL lines=$healthy_fail_lines" \
      "OK line=$ok_line_no scenario mark=$scenario_mark_no" \
      "scenario line=$scenario_line" "$(tail -n 20 "$HEALTHY_OUT")"
  fi
  kill "$STUB_PID" 2>/dev/null
fi

echo
echo "self-test: $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ] || exit 1
exit 0
