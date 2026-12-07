#!/usr/bin/env bash
# soak-s9.sh — S9 soak runner for Consensus (SCN-CONSENSUS-012).
#
# Boots ONE long-lived server (fresh SQLite DB, spare port, real provider),
# runs the row's GATE ARM (scripts/e2e/harness-scenarios.sh --scenarios
# s4_conversation_loop) against THAT live serve in ATTACH mode, then drives
# SOAK_SESSIONS concurrent sessions on it for SOAK_SECONDS and grades the
# row's own PASS conditions:
#
#   - every session's final status is `idle`/`completed`, or a terminal `failed`
#     that carries a recorded reason — never `tool_exec`, never `paused`;
#   - `grep -c 'claim bail' serve.log` is 0;
#   - `grep -c 'database is locked' serve.log` is 0.
#
# Exit: 0 = PASS, 1 = FAIL (each failed condition named), 2 = bad invocation.
#
# Env:
#   PORT           listen port (default 8080)
#   SOAK_SECONDS   soak window in seconds (default 3600)
#   SOAK_SESSIONS  concurrent session count (default 5)
#   CONSENSUS_E2E_DRAIN_SECONDS  stop posting NEW messages this many
#                  seconds before the deadline so in-flight turns finish
#                  and sessions grade idle rather than mid-turn
#                  (default 60; workload pacing only — window length and
#                  grading are unchanged)
#   CONSENSUS_E2E_SETTLE_SECONDS  post-window grace: after the full driven
#                  window, wait up to this many seconds for in-flight turns
#                  to settle idle/terminal BEFORE grading (default 120;
#                  extends the run after the window, never shortens it;
#                  grading still covers the whole window)
#   SOAK_EVIDENCE  evidence dir (default .coding-hermes/evidence/scn-012)
#   HARNESS_PROVIDER_KEY / HARNESS_PROVIDER_BASE_URL / HARNESS_MODEL
#                  forwarded to the server exactly as harness-scenarios.sh does;
#                  falls back to DEEPSEEK_API_KEY from ~/.hermes/.env
#   SOAK_KEEP=1    keep the state dir (incl. the full serve.log) after the run
#
# SCN-CONSENSUS-012 "same serve": there is exactly ONE server process for the
# whole window. The long-lived serve on $PORT boots FIRST; the gate arm then
# runs through harness-scenarios.sh in ATTACH mode (HARNESS_ATTACH_BASE/KEY/
# DB), driving that same process and database — the harness builds nothing
# and boots nothing of its own — and the soak sessions run on it afterwards.
# Both the gate arm and every soak session therefore live inside the single
# serve.log window, so the 'claim bail' / 'database is locked' grep counts
# cover the gate arm too. Recorded in summary.txt as the same-serve witness.

set -u
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
PORT=${PORT:-8080}
SOAK_SECONDS=${SOAK_SECONDS:-3600}
SOAK_SESSIONS=${SOAK_SESSIONS:-5}
EVIDENCE=${SOAK_EVIDENCE:-$ROOT/.coding-hermes/evidence/scn-012}
KEEP=${SOAK_KEEP:-0}
LEG_TIMEOUT=${CONSENSUS_E2E_LEG_TIMEOUT:-180}

log() { printf '%s\n' "$*" >&2; }

case "$SOAK_SECONDS" in ''|*[!0-9]*) log "bad SOAK_SECONDS: $SOAK_SECONDS"; exit 2 ;; esac
case "$SOAK_SESSIONS" in ''|*[!0-9]*) log "bad SOAK_SESSIONS: $SOAK_SESSIONS"; exit 2 ;; esac
[ "$SOAK_SESSIONS" -ge 1 ] || { log "SOAK_SESSIONS must be >= 1"; exit 2; }
DRAIN=${CONSENSUS_E2E_DRAIN_SECONDS:-60}
case "$DRAIN" in ''|*[!0-9]*) log "bad CONSENSUS_E2E_DRAIN_SECONDS: $DRAIN"; exit 2 ;; esac

mkdir -p "$EVIDENCE"
STATE=$(mktemp -d "${TMPDIR:-/tmp}/consensus-soak-s9.XXXXXX") || exit 1
export TMPDIR="$STATE/tmp"; mkdir -p "$TMPDIR"
LOG="$STATE/serve.log"
SRV_PID=""

cleanup() {
  [ -n "$SRV_PID" ] && kill "$SRV_PID" 2>/dev/null
  sleep 1
  if [ "$KEEP" = "1" ]; then log "state kept: $STATE"; else rm -rf "$STATE"; fi
}
trap cleanup EXIT

# ---------- build ----------
BIN="$STATE/consensus"
if ! ( cd "$ROOT" && CGO_ENABLED=0 go build -o "$BIN" ./cmd/consensus ); then
  log "FAIL: go build failed"
  exit 1
fi

# ---------- provider key ----------
DK=${HARNESS_PROVIDER_KEY:-}
if [ -z "$DK" ]; then
  DK=$(grep -m1 -oP '^DEEPSEEK_API_KEY=\K.*' "$HOME/.hermes/.env" 2>/dev/null)
fi
[ -n "$DK" ] || { log "FAIL: no provider key (HARNESS_PROVIDER_KEY or DEEPSEEK_API_KEY)"; exit 1; }

# ---------- boot the long-lived serve FIRST (SCN-CONSENSUS-012 same serve) ----------
if [ -n "${HARNESS_PROVIDER_BASE_URL:-}" ]; then export CONSENSUS_LLM_BASE_URL="$HARNESS_PROVIDER_BASE_URL"; fi
if [ -n "${HARNESS_MODEL:-${CONSENSUS_MODEL:-}}" ]; then export CONSENSUS_LLM_MODEL="${HARNESS_MODEL:-$CONSENSUS_MODEL}"; fi
unset OPENROUTER_API_KEY
DB="$STATE/db.sqlite"
( cd "$ROOT" && CONSENSUS_API_KEY="$DK" DEEPSEEK_API_KEY="$DK" \
  CONSENSUS_DB_URL="sqlite://$DB" \
  "$BIN" serve --hostname 127.0.0.1 --port "$PORT" --log-level info ) >"$LOG" 2>&1 &
SRV_PID=$!

API=""
for _ in $(seq 1 60); do
  API=$(grep -m1 -oE 'cs_ak_[A-Za-z0-9_-]{10,}' "$LOG" 2>/dev/null)
  curl -s -o /dev/null --max-time 2 "http://127.0.0.1:$PORT/openapi.json" && [ -n "$API" ] && break
  sleep 1
done
[ -n "$API" ] || { log "FAIL: soak server did not come up with an API key"; exit 1; }
H="Authorization: Bearer $API"
BASE="http://127.0.0.1:$PORT"
log "soak server up on :$PORT (pid $SRV_PID)"

# unattended approval path: seed the registry BEFORE any session exists (SCN-024)
if ! sqlite3 "$DB" "UPDATE tools_registry SET requires_approval = 0 WHERE enabled = 1;" 2>/dev/null; then
  log "note: auto-approve seed skipped (no tools_registry rows yet); server may seed at boot"
fi

# ---------- gate arm on the SAME serve (harness-scenarios.sh ATTACH mode) ----------
GATE_LOG="$EVIDENCE/gate-arm.log"
log "gate arm: harness-scenarios.sh --scenarios s4_conversation_loop attached to http://127.0.0.1:$PORT"
( cd "$ROOT" && env \
  HARNESS_ATTACH_BASE="http://127.0.0.1:$PORT" HARNESS_ATTACH_KEY="$API" HARNESS_ATTACH_DB="$DB" \
  CONSENSUS_E2E_AUTO_APPROVE=1 HARNESS_PROVIDER_KEY="$DK" \
  ${HARNESS_PROVIDER_BASE_URL:+HARNESS_PROVIDER_BASE_URL="$HARNESS_PROVIDER_BASE_URL"} \
  ${HARNESS_MODEL:+HARNESS_MODEL="$HARNESS_MODEL"} \
  bash scripts/e2e/harness-scenarios.sh --scenarios s4_conversation_loop --auto-approve ) \
  >"$GATE_LOG" 2>&1
GATE_RC=$?
GATE_LINE=$(grep -m1 -E '"scenario":"s4(_conversation_loop)?"' "$GATE_LOG" || true)
log "gate arm rc=$GATE_RC line=${GATE_LINE:-<none>}"
if [ "$GATE_RC" -ne 0 ] || [ -z "$GATE_LINE" ]; then
  {
    printf 'S9 SOAK — GATE ARM FAILED\n'
    printf 'gate_rc=%s\ngate_line=%s\n' "$GATE_RC" "${GATE_LINE:-<none>}"
    printf 'gate_log=%s\n' "$GATE_LOG"
  } >"$EVIDENCE/summary.txt"
  log "FAIL: gate arm did not pass with a scenario line"
  exit 1
fi
if printf '%s' "$GATE_LINE" | grep -q '"status":"fail"'; then
  printf 'S9 SOAK — GATE ARM GRADED FAIL\ngate_line=%s\n' "$GATE_LINE" >"$EVIDENCE/summary.txt"
  log "FAIL: gate arm scenario line is fail"
  exit 1
fi

status_of() { sqlite3 "$DB" "SELECT status FROM sessions WHERE id='$1';" 2>/dev/null; }
new_session() {
  curl -s -X POST "$BASE/api/v1/sessions" -H "$H" -H 'Content-Type: application/json' \
    -d "$(jq -cn --arg g "$1" '{agent_name:"soak",goal:$g}')" | jq -r '.id // empty'
}
say() {
  curl -s -o /dev/null -X POST "$BASE/api/v1/sessions/$1/message" -H "$H" \
    -H 'Content-Type: application/json' \
    -d "$(jq -cn --arg c "$2" '{content:$c,type:"user_instruction"}')"
}

# ---------- soak ----------
WINDOW_START=$(date -u +%FT%TZ)
SIDS=()
for i in $(seq 1 "$SOAK_SESSIONS"); do
  sid=$(new_session "Soak session $i of $SOAK_SESSIONS: answer briefly and remain healthy under concurrent load")
  [ -n "$sid" ] || { log "FAIL: could not create session $i"; exit 1; }
  SIDS+=("$sid")
  log "created soak session $i: $sid"
done

# One worker loop per session: post a short prompt, wait for idle, repeat until
# deadline. INT-CI-017: no NEW messages during the drain window (the last
# DRAIN seconds before the deadline) — a message posted 1-2s before the
# deadline left sessions status=planning at grade time (the runner shut the
# server down with the turn still open). In-flight turns keep their full
# LEG_TIMEOUT grace; the window length itself is unchanged.
DEADLINE=$(( $(date +%s) + SOAK_SECONDS ))
[ "$DRAIN" -le "$SOAK_SECONDS" ] || DRAIN=$SOAK_SECONDS
LAST_POST=$(( DEADLINE - DRAIN ))
TURN_PROMPT='Reply with exactly: ack'
LOOP_PIDS=()
for idx in "${!SIDS[@]}"; do
  sid="${SIDS[$idx]}"
  (
    turn=0
    while [ "$(date +%s)" -lt "$DEADLINE" ]; do
      if [ "$(date +%s)" -ge "$LAST_POST" ]; then
        sleep 1  # drain window: let in-flight turns settle, post nothing new
        continue
      fi
      st=$(status_of "$sid")
      case "$st" in
        failed|paused) log "session $sid reached $st; stopping its loop"; exit 0 ;;
      esac
      say "$sid" "$TURN_PROMPT[$((turn % 997))]"
      turn=$((turn + 1))
      waited=0
      while [ "$waited" -lt "$LEG_TIMEOUT" ] && [ "$(date +%s)" -lt "$DEADLINE" ]; do
        st=$(status_of "$sid")
        case "$st" in
          idle|completed|failed|paused) break ;;
        esac
        sleep 1; waited=$((waited + 1))
      done
    done
  ) &
  LOOP_PIDS+=("$!")
done
# Wait ONLY on the session loops: a bare `wait` would also block on the server
# process (it is a background job of this script) and never return.
for p in "${LOOP_PIDS[@]}"; do wait "$p" 2>/dev/null || true; done
WINDOW_END=$(date -u +%FT%TZ)

# ---------- settle grace (INT-CI-017) ----------
# The driven window is over; in-flight turns (and a draining follow-up
# requeue) may still be settling. Grading covers the WHOLE 3600s window
# unchanged — this grace only waits AFTER it, up to SETTLE_SECONDS, for
# sessions to reach idle/terminal so a healthy session is not graded
# mid-turn. Sessions still busy after the grace keep their honest grade.
SETTLE_SECONDS=${CONSENSUS_E2E_SETTLE_SECONDS:-120}
case "$SETTLE_SECONDS" in ''|*[!0-9]*) SETTLE_SECONDS=120 ;; esac
SETTLE_START=$(date +%s)
SETTLE_TRIMMED=""
while [ "$(( $(date +%s) - SETTLE_START ))" -lt "$SETTLE_SECONDS" ]; do
  PENDING=0
  for sid in "${SIDS[@]}"; do
    case "$(status_of "$sid")" in
      idle|completed|failed) : ;;
      *) PENDING=$((PENDING + 1)) ;;
    esac
  done
  [ "$PENDING" -eq 0 ] && break
  sleep 2
done
SETTLE_ELAPSED=$(( $(date +%s) - SETTLE_START ))
SETTLE_END=$(date -u +%FT%TZ)
if [ "$SETTLE_ELAPSED" -ge "$SETTLE_SECONDS" ]; then
  SETTLE_TRIMMED=" (grace budget exhausted; graded as-found)"
fi
log "settle grace: ${SETTLE_ELAPSED}s${SETTLE_TRIMMED}"

# ---------- grade ----------
sleep 2
declare -a FINAL=()
FAILS=0
: >"$EVIDENCE/sessions.json"
for idx in "${!SIDS[@]}"; do
  sid="${SIDS[$idx]}"
  st=$(status_of "$sid")
  F=""
  case "$st" in
    idle|completed) F="ok" ;;
    failed)
      F="terminal-failure-with-reason"
      E=$(sqlite3 "$DB" "SELECT error_message FROM audit_logs WHERE session_id='$sid' AND error_message IS NOT NULL AND error_message != '' ORDER BY id DESC LIMIT 1;" 2>/dev/null | tr '\n\r\t' '   ' | cut -c1-300)
      [ -n "$E" ] || F="failed-without-reason"
      ;;
    *) F="not-terminal-or-forbidden:$st" ;;
  esac
  printf '{"index":%d,"id":"%s","status":"%s","grade":"%s"}\n' "$((idx + 1))" "$sid" "$st" "$F" >>"$EVIDENCE/sessions.json"
  FINAL+=("$((idx + 1)):$st:$F")
  case "$F" in ok|terminal-failure-with-reason) : ;; *) FAILS=$((FAILS + 1)) ;; esac
done

CLAIM_BAIL=$(grep -c 'claim bail' "$LOG" 2>/dev/null || true); CLAIM_BAIL=${CLAIM_BAIL:-0}
SQLITE_BUSY=$(grep -c 'database is locked' "$LOG" 2>/dev/null || true); SQLITE_BUSY=${SQLITE_BUSY:-0}

{
  printf 'S9 SOAK — SCN-CONSENSUS-012\n'
  printf 'window_start=%s\nwindow_end=%s\nsoak_seconds=%s\nsessions=%s\nport=%s\n' \
    "$WINDOW_START" "$WINDOW_END" "$SOAK_SECONDS" "$SOAK_SESSIONS" "$PORT"
  printf 'settle_grace_seconds=%s\nsettle_end=%s%s\n' \
    "$SETTLE_ELAPSED" "$SETTLE_END" "$SETTLE_TRIMMED"
  printf 'gate_arm_rc=%s\ngate_arm_line=%s\n' "$GATE_RC" "$GATE_LINE"
  printf 'same_serve_witness=ONE live server process pid=%s on port %s against db=%s; the gate arm (s4_conversation_loop) and all %s soak sessions ran on this same server process and database (harness ATTACH mode, no second serve booted); the gate arm ran inside this same serve.log window, so claim_bail_count and database_locked_count cover the gate arm as well as the soak sessions\n' \
    "$SRV_PID" "$PORT" "$DB" "$SOAK_SESSIONS"
  printf 'claim_bail_count=%s\ndatabase_locked_count=%s\n' "$CLAIM_BAIL" "$SQLITE_BUSY"
  printf 'sessions_final=\n'
  for f in "${FINAL[@]}"; do printf '  %s\n' "$f"; done
  if [ "$FAILS" -eq 0 ] && [ "$CLAIM_BAIL" -eq 0 ] && [ "$SQLITE_BUSY" -eq 0 ]; then
    printf 'VERDICT=PASS\n'
  else
    printf 'VERDICT=FAIL (non_terminal_or_forbidden_sessions=%s claim_bail=%s database_locked=%s)\n' "$FAILS" "$CLAIM_BAIL" "$SQLITE_BUSY"
  fi
} >"$EVIDENCE/summary.txt"

# keep a bounded tail of the server log as committed evidence
tail -n 400 "$LOG" >"$EVIDENCE/serve-tail.log" 2>/dev/null || true

cat "$EVIDENCE/summary.txt" >&2
if [ "$FAILS" -eq 0 ] && [ "$CLAIM_BAIL" -eq 0 ] && [ "$SQLITE_BUSY" -eq 0 ]; then
  exit 0
fi
exit 1
