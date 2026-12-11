#!/usr/bin/env bash
# harness-scenarios.sh — live end-to-end scenario runner for the Consensus harness.
#
# Boots a throwaway server (fresh SQLite DB, spare port, real provider), drives it
# through the public HTTP API, and asserts on the filesystem + tool tables.
# Unit tests prove internals; THIS proves the assembled system.
#
# Usage:  scripts/e2e/harness-scenarios.sh [--keep] [--scenarios s1,s3,s4]
#         [--auto-approve] [--help]
#         scripts/e2e/harness-scenarios.sh --scenarios s1 --dry-run
# Exit:   0 = every selected scenario passed, 1 = at least one failed,
#         2 = bad invocation (unknown arg, or a selector that names no known
#             scenario — a selector must never match nothing silently),
#         3 = provider-health preflight FAILED (no scenario was started).
#
# Provider-health preflight (SCN-CONSENSUS-036): before any scenario runs, the
# runner makes ONE cheap direct chat-completions call to the configured
# provider using the same HARNESS_PROVIDER_KEY / HARNESS_PROVIDER_BASE_URL /
# HARNESS_MODEL (falling back to CONSENSUS_MODEL, then the shipped
# deepseek-v4-flash default) inputs the scenarios themselves use. A non-2xx
# answer (401/402/429/5xx) or a network failure prints ONE named
# "PROVIDER-HEALTH: FAIL ..." line — status, body and the base_url/model — and
# exits 3 WITHOUT booting the server or starting a scenario. A 2xx answer
# prints "PROVIDER-HEALTH: OK ..." and the run proceeds exactly as before.
# On 2026-12-07 a DeepSeek 402 (insufficient balance) failed all 11 scenarios
# through the circuit breaker with no error text recorded; this probe makes
# that class of outage attributable in one line instead of 11 product-looking
# failures. Scenarios keep their own failure semantics; the preflight is
# additive. HARNESS_PROVIDER_HEALTH_TIMEOUT (seconds, default 45) bounds the
# probe. ATTACH mode skips the probe (PROVIDER-HEALTH: SKIP): the provider
# belongs to the caller-owned server.
#
# --scenarios accepts a bare prefix (s1) or a full scenario id (s1_write_file),
# comma-separated. An unknown token, or a selector that ends up executing zero
# scenarios, is a hard error — never a green "failures: 0".
# --dry-run validates the selector and prints the selected scenario ids
# (`scenario: <fn>`, one per line) without building or booting anything.
#
# Env:    HARNESS_PROVIDER_KEY (otherwise read DEEPSEEK_API_KEY from ~/.hermes/.env),
#         HARNESS_PROVIDER_BASE_URL (optional OpenAI-compatible endpoint),
#         HARNESS_MODEL (model pin; takes precedence over CONSENSUS_MODEL),
#         CONSENSUS_MODEL (optional model pin),
#         CONSENSUS_E2E_AUTO_APPROVE=1 (same as --auto-approve), PORT (default
#         18460). When the fallback file is used, DEEPSEEK_API_KEY supplies the
#         provider key.
#         HARNESS_ATTACH_BASE + HARNESS_ATTACH_KEY + HARNESS_ATTACH_DB (all
#         three, or none) — ATTACH mode: drive a CALLER-OWNED live server
#         instead of building/booting one. Every request goes to
#         HARNESS_ATTACH_BASE with HARNESS_ATTACH_KEY as the bearer, session
#         state is read/written in the SQLite DB at HARNESS_ATTACH_DB, no
#         binary is built, and no server is ever started or killed (SRV_PID
#         stays empty; the caller owns the process). ws_dir() resolves session
#         workspaces under the INHERITED TMPDIR, which must be the attached
#         server's tmpdir for the file-existence proofs to see its writes.
#         Scenarios that kill/restart the shared server (s8, s9) refuse to run
#         in ATTACH mode.
#         CONSENSUS_E2E_LEG_TIMEOUT — per-leg wait budget in seconds (SCN-
#         CONSENSUS-025), default 180; tunes the s1–s5 per-leg waits without
#         editing the script. s8 keeps its own longer recovery budget.
#
# Unattended runs and the approval wall (SCN-CONSENSUS-024):
#   --auto-approve / CONSENSUS_E2E_AUTO_APPROVE=1 arms the e2e approval path for
#   unattended runs: right after boot the runner seeds every enabled registry
#   tool with requires_approval=0 before any scenario creates a session, so a
#   requires_approval tool never parks a scenario at 'paused' waiting for a
#   human. Seeding at the registry, NOT a runtime approve-loop, is the clean
#   seam: the planning-path gate (planHasGatedTools) re-reads the registry on
#   every attempt and ignores already-approved approvals, so approving a parked
#   session just re-pauses it the next time the model re-issues the call.
#   wait_idle also fails the scenario FAST on a paused session — it never burns
#   the full 180s timeout on the approval wall, and the emitted detail names
#   "paused: approval wall" with the session id.

set -u
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
PORT=${PORT:-18460}
# Per-leg wait budget (SCN-CONSENSUS-025): default unchanged at 180; the env
# override lets a slow-provider window tune the budget without editing the script.
LEG_TIMEOUT="${CONSENSUS_E2E_LEG_TIMEOUT:-180}"
KEEP=0
DRY_RUN=0
ONLY=""
AUTO_APPROVE=0
usage() {
  sed -n '2,55p' "$ROOT/scripts/e2e/harness-scenarios.sh" | sed 's/^# \{0,1\}//'
}
while [ $# -gt 0 ]; do
  case "$1" in
    --keep) KEEP=1 ;;
    --scenarios) shift; ONLY="${1:-}" ;;
    --dry-run) DRY_RUN=1 ;;
    --auto-approve) AUTO_APPROVE=1 ;;
    --help) usage; exit 0 ;;
    *) echo "unknown arg: $1" >&2; usage >&2; exit 2 ;;
  esac
  shift
done
if [ "${CONSENSUS_E2E_AUTO_APPROVE:-0}" = "1" ]; then
  AUTO_APPROVE=1
fi

log()  { printf '%s\n' "$*" >&2; }
emit() { printf '{"scenario":"%s","status":"%s","detail":%s}\n' "$1" "$2" "$(jq -Rn --arg d "$3" '$d')"; }

# ---------- ATTACH mode (SCN-CONSENSUS-012 "same serve") ----------
# All three HARNESS_ATTACH_* vars set -> attach to a caller-owned live server
# instead of building and booting one. Any subset of the three is a bad
# invocation (a silent partial attach would grade a different DB than the one
# the requests hit). With none of them set, everything below behaves exactly
# as it did before ATTACH mode existed.
ATTACH=0
ATTACH_BASE="${HARNESS_ATTACH_BASE:-}"
ATTACH_KEY="${HARNESS_ATTACH_KEY:-}"
ATTACH_DB="${HARNESS_ATTACH_DB:-}"
if [ -n "$ATTACH_BASE" ] || [ -n "$ATTACH_KEY" ] || [ -n "$ATTACH_DB" ]; then
  if [ -z "$ATTACH_BASE" ] || [ -z "$ATTACH_KEY" ] || [ -z "$ATTACH_DB" ]; then
    log "error: ATTACH mode needs ALL of HARNESS_ATTACH_BASE, HARNESS_ATTACH_KEY, HARNESS_ATTACH_DB"
    exit 2
  fi
  ATTACH=1
fi

# ---------- scenario registry + selector (validated before anything boots) ----------
ALL="s1_write_file s2_read_file s3_bash s4_conversation_loop s5_containment s6_approve_resume s8_restart_durability s9_compaction s10_mcp_tool_call s13_concurrent_sessions s15_task_completion"

scenario_matches() { # $1=fn $2=selector token -> 0 when the token names this scenario
  local fn="$1" tok="$2"
  [ "$tok" = "${fn%%_*}" ] || [ "$tok" = "$fn" ]
}

known_scenarios() { # both accepted spellings, for the error message
  local fn out=""
  for fn in $ALL; do out="$out, ${fn%%_*}|$fn"; done
  printf '%s' "${out#, }"
}

scenario_selected() { # $1=fn -> 0 when no selector was given, or when a token names it
  local fn="$1" tok
  [ -n "$ONLY" ] || return 0
  for tok in "${SCEN_TOKENS[@]}"; do
    scenario_matches "$fn" "$tok" && return 0
  done
  return 1
}

# Split the selector once, trimming whitespace and dropping empty tokens
# (",," / a trailing comma is tolerated; a selector with no token at all is not).
SCEN_TOKENS=()
if [ -n "$ONLY" ]; then
  _ifs="$IFS"; IFS=','
  for _tok in $ONLY; do
    _tok=$(printf '%s' "$_tok" | tr -d '[:space:]')
    [ -n "$_tok" ] && SCEN_TOKENS+=("$_tok")
  done
  IFS="$_ifs"
  if [ "${#SCEN_TOKENS[@]}" -eq 0 ]; then
    log "error: --scenarios '$ONLY' names no scenario"
    log "known: $(known_scenarios)"
    exit 2
  fi
  for _tok in "${SCEN_TOKENS[@]}"; do
    _hit=0
    for _fn in $ALL; do scenario_matches "$_fn" "$_tok" && { _hit=1; break; }; done
    if [ "$_hit" -eq 0 ]; then
      log "error: unknown scenario '$_tok' (from --scenarios '$ONLY')"
      log "known: $(known_scenarios)"
      exit 2
    fi
  done
fi

if [ "$DRY_RUN" -eq 1 ]; then
  for _fn in $ALL; do
    scenario_selected "$_fn" && printf 'scenario: %s\n' "$_fn"
  done
  exit 0
fi

if [ "$ATTACH" -eq 1 ]; then
  # Caller owns the server AND its tmpdir: the attached server writes session
  # workspaces under ITS TMPDIR (inherited here), so ws_dir() must keep
  # resolving against it — re-pointing TMPDIR at a fresh harness state dir
  # would leave every file-existence proof looking at an empty directory.
  TMPDIR="${TMPDIR:-/tmp}"
  STATE=$(mktemp -d "$TMPDIR/consensus-scn-attach.XXXXXX") || exit 1
  LOG="$STATE/attach.log" # scratch for the runner; no server writes to it
else
  STATE=$(mktemp -d "${TMPDIR:-/tmp}/consensus-scn.XXXXXX") || exit 1
  export TMPDIR="$STATE/tmp"; mkdir -p "$TMPDIR"
  LOG="$STATE/serve.log"
fi
SRV_PID=""
S9_STUB_PID=""
RESULTS=()
FAILS=0
RAN=0

cleanup() {
  [ -n "${S9_STUB_PID:-}" ] && kill "$S9_STUB_PID" 2>/dev/null
  [ -n "$SRV_PID" ] && kill "$SRV_PID" 2>/dev/null
  sleep 1
  if [ "$KEEP" -eq 1 ]; then echo "state kept: $STATE"; else rm -rf "$STATE"; fi
}
trap cleanup EXIT

# ---------- build ----------
BIN=""
if [ "$ATTACH" -eq 0 ]; then
  BIN="$STATE/consensus"
  if ! ( cd "$ROOT" && CGO_ENABLED=0 go build -o "$BIN" ./cmd/consensus ); then
    emit build fail "go build failed"
    exit 1
  fi
fi

# ---------- provider-health preflight (SCN-CONSENSUS-036) ----------
# Runs after the build and BEFORE the server boot / any scenario start. The
# probe is the same provider path the scenarios will use: an OpenAI-compatible
# POST /chat/completions with the resolved provider key. A dead provider fails
# HERE with exit 3 instead of pausing every scenario on the circuit breaker.
if [ "$ATTACH" -eq 1 ]; then
  # The provider config belongs to the caller-owned server and is not
  # visible to this process; probing a guessed endpoint could grade a
  # provider the attached serve never talks to.
  log "PROVIDER-HEALTH: SKIP mode=attach reason=provider-config-belongs-to-the-caller-owned-server"
else
  DK=${HARNESS_PROVIDER_KEY:-}
  if [ -z "$DK" ]; then
    DK=$(grep -m1 -oP '^DEEPSEEK_API_KEY=\K.*' "$HOME/.hermes/.env" 2>/dev/null)
  fi
  [ -n "$DK" ] || { emit boot fail "no provider key: set HARNESS_PROVIDER_KEY (or DEEPSEEK_API_KEY)"; exit 1; }
  PH_BASE="${HARNESS_PROVIDER_BASE_URL:-https://api.deepseek.com/v1}"
  PH_MODEL="${HARNESS_MODEL:-${CONSENSUS_MODEL:-deepseek-v4-flash}}"
  PH_TIMEOUT="${HARNESS_PROVIDER_HEALTH_TIMEOUT:-45}"
  case "$PH_TIMEOUT" in ''|*[!0-9]*)
    log "PROVIDER-HEALTH: FAIL status=ignored body=\"bad HARNESS_PROVIDER_HEALTH_TIMEOUT '$PH_TIMEOUT' (integer seconds)\" base_url=$PH_BASE model=$PH_MODEL"
    exit 3 ;;
  esac
  PH_URL="${PH_BASE%/}/chat/completions"
  PH_BODY_FILE="$STATE/provider-health-body.txt"
  PH_CURL_LOG="$STATE/provider-health-curl.log"
  PH_STATUS=$(curl -sS --max-time "$PH_TIMEOUT" -o "$PH_BODY_FILE" -w '%{http_code}' \
    -X POST "$PH_URL" \
    -H 'Content-Type: application/json' \
    -H "Authorization: Bearer $DK" \
    -H 'HTTP-Referer: https://github.com/wojons/consensus' \
    -H 'X-Title: Consensus' \
    -d "$(jq -cn --arg m "$PH_MODEL" '{model:$m,messages:[{role:"user",content:"Health check: reply OK."}],max_tokens:1,stream:false}')" \
    2>"$PH_CURL_LOG")
  PH_CURL_RC=$?
  PH_STATUS="${PH_STATUS:-000}"
  PH_BODY=""
  if [ -f "$PH_BODY_FILE" ]; then
    PH_BODY=$(cat "$PH_BODY_FILE" 2>/dev/null | tr '\n\r\t' '   ' | cut -c1-1000)
  fi
  if [ "$PH_CURL_RC" -eq 0 ] && [ "$PH_STATUS" -ge 200 ] && [ "$PH_STATUS" -lt 300 ]; then
    PH_BODY_JSON=$(jq -Rn --arg b "$PH_BODY" '$b')
    log "PROVIDER-HEALTH: OK status=$PH_STATUS body=$PH_BODY_JSON base_url=$PH_BASE model=$PH_MODEL"
  elif [ "$PH_CURL_RC" -ne 0 ]; then
    PH_ERR=$(cat "$PH_CURL_LOG" 2>/dev/null | tr '\n\r\t' '   ' | cut -c1-500)
    PH_BODY_JSON=$(jq -Rn --arg b "${PH_ERR:-no curl diagnostic captured}" '$b')
    log "PROVIDER-HEALTH: FAIL status=$PH_STATUS curl_rc=$PH_CURL_RC body=$PH_BODY_JSON base_url=$PH_BASE model=$PH_MODEL"
    exit 3
  else
    PH_BODY_JSON=$(jq -Rn --arg b "$PH_BODY" '$b')
    log "PROVIDER-HEALTH: FAIL status=$PH_STATUS body=$PH_BODY_JSON base_url=$PH_BASE model=$PH_MODEL"
    exit 3
  fi
fi

# ---------- boot (or attach to a caller-owned serve) ----------
if [ "$ATTACH" -eq 1 ]; then
  # The caller's server is already live: adopt its base URL, bearer key and
  # SQLite DB for every request and every sqlite3 proof below. No binary is
  # built, no process is started, SRV_PID stays empty and cleanup never kills
  # anything the caller owns.
  DK="$ATTACH_KEY"
  API="$ATTACH_KEY"
  DB="$ATTACH_DB"
  BASE="$ATTACH_BASE"
  log "attach mode: caller-owned serve at $BASE (db=$DB)"
else
  # DK is resolved (and health-probed) by the preflight above; the boot below
  # passes it to the server as both CONSENSUS_API_KEY and DEEPSEEK_API_KEY.
# Run against the same provider and model that passed preflight, including defaults.
export CONSENSUS_LLM_BASE_URL="$PH_BASE"
export CONSENSUS_LLM_MODEL="$PH_MODEL"
# CONSENSUS_API_KEY outranks inherited provider-specific keys in config resolution.
unset OPENROUTER_API_KEY
CONSENSUS_API_KEY="$DK" DEEPSEEK_API_KEY="$DK" \
CONSENSUS_DB_URL="sqlite://$STATE/db.sqlite" \
  "$BIN" serve --hostname 127.0.0.1 --port "$PORT" --log-level info >"$LOG" 2>&1 &
SRV_PID=$!

API=""
for _ in $(seq 1 40); do
  API=$(grep -m1 -oE 'cs_ak_[A-Za-z0-9_-]{10,}' "$LOG" 2>/dev/null)
  curl -s -o /dev/null --max-time 2 "http://127.0.0.1:$PORT/openapi.json" && [ -n "$API" ] && break
  sleep 1
done
[ -n "$API" ] || { emit boot fail "server did not expose an API key"; exit 1; }
log "server up on :$PORT (pid $SRV_PID)"

DB="$STATE/db.sqlite"
BASE="http://127.0.0.1:$PORT"
fi
H="Authorization: Bearer $API"

# ---------- unattended approval path (SCN-CONSENSUS-024) ----------
# With --auto-approve the runner ungates every enabled registry tool BEFORE any
# scenario creates a session. Comment in the header for why this is seeding, not
# a runtime approve-loop: the planning-path gate re-reads requires_approval and
# ignores an already-approved approval, so approving only re-pauses.
if [ "$AUTO_APPROVE" -eq 1 ]; then
  if sqlite3 "$DB" "UPDATE tools_registry SET requires_approval = 0 WHERE enabled = 1;"; then
    log "auto-approve: seeded requires_approval=0 for every enabled registry tool"
  else
    emit boot fail "auto-approve: failed to seed requires_approval in $DB"
    exit 1
  fi
fi

# ---------- helpers ----------
new_session() { # $1=goal -> echoes session id
  curl -s -X POST "$BASE/api/v1/sessions" -H "$H" \
    -H 'Content-Type: application/json' -d "$(jq -cn --arg g "$1" '{agent_name:"scenario",goal:$g}')" \
    | jq -r '.id // empty'
}
say() { # $1=sid $2=content
  curl -s -X POST "$BASE/api/v1/sessions/$1/message" -H "$H" \
    -H 'Content-Type: application/json' \
    -d "$(jq -cn --arg c "$2" '{content:$c,type:"user_instruction"}')" >/dev/null
}
status_of() { sqlite3 "$DB" "SELECT status FROM sessions WHERE id='$1';" 2>/dev/null; }
last_turn_error() { # $1=sid -> compact one-line diagnostics for a failed/non-idle session
  # Real columns only — no invented fields. A failed session's error text is the
  # most recent audit_logs.error_message (the exact query the API surfaces as
  # last_error, DOGFOOD-004, internal/api/service.go GetSession), and tool-level
  # failures persist tool_results.output/is_error/error_code joined to
  # tool_requests.tool_name. Missing tables (fixture DBs) degrade to the fallback
  # text instead of failing the emit.
  local em terr
  em=$(sqlite3 "$DB" "SELECT error_message FROM audit_logs WHERE session_id='$1' AND error_message IS NOT NULL AND error_message != '' ORDER BY id DESC LIMIT 1;" 2>/dev/null)
  terr=$(sqlite3 "$DB" "SELECT q.tool_name || ': ' || r.output FROM tool_results r JOIN tool_requests q ON r.request_id=q.id WHERE r.session_id='$1' AND r.is_error=1 ORDER BY r.id DESC LIMIT 1;" 2>/dev/null)
  em=$(printf '%s' "$em" | tr '\n\r\t' '   ' | cut -c1-240)
  terr=$(printf '%s' "$terr" | tr '\n\r\t' '   ' | cut -c1-240)
  if [ -n "$em" ] && [ -n "$terr" ]; then
    printf 'last_error=%s; last_tool_error=%s' "$em" "$terr"
  elif [ -n "$em" ]; then
    printf 'last_error=%s' "$em"
  elif [ -n "$terr" ]; then
    printf 'last_tool_error=%s; no audit_logs.error_message' "$terr"
  else
    printf 'no error text recorded (no audit_logs.error_message, no is_error=1 tool_results)'
  fi
}
wait_idle() { # $1=sid $2=timeout_s -> 0 if idle, 2 if paused (approval wall), 1 otherwise
  local i st
  for i in $(seq 1 "$2"); do
    st=$(status_of "$1")
    case "$st" in
      idle|completed) return 0 ;;
      paused) return 2 ;; # SCN-CONSENSUS-024: fail fast, never burn the timeout on the approval wall
      failed) return 1 ;;
    esac
    sleep 1
  done
  return 1
}
await_idle() { # $1=scenario-name $2=sid $3=timeout_s [$4=leg] -> 0 if idle; emits the failure and returns 1 otherwise
  # SCN-CONSENSUS-025: $4 (optional) names the leg (read|edit|glob) so a
  # multi-leg scenario failure is attributable, and every non-paused failure
  # line carries the session's terminal status plus its recorded error text
  # (last_turn_error) — never a bare "timeout/non-idle: failed" again.
  if wait_idle "$2" "$3"; then return 0; fi
  local st; st=$(status_of "$2")
  case "$st" in
    paused)
      # status=paused has TWO live causes (SCN-CONSENSUS-025): the approval wall
      # (a pending approval_requests row) and the consecutive-error circuit
      # breaker (planning.go pauses without any approval row). Name which, plus
      # the leg and the recorded error text — never a bare "paused".
      local pend
      pend=$(sqlite3 "$DB" "SELECT count(*) FROM approval_requests WHERE session_id='$2' AND status='pending';" 2>/dev/null)
      if [ "${pend:-0}" -ge 1 ]; then
        emit "$1" fail "paused: approval wall, sid=$2${4:+, $4} (arm --auto-approve to ungate tools); $(last_turn_error "$2")"; return 1
      fi
      emit "$1" fail "paused: no pending approval row — consecutive-error circuit breaker (or other non-approval pause), sid=$2${4:+, $4}; $(last_turn_error "$2")"; return 1 ;;
    *) emit "$1" fail "timeout/non-idle: $st, sid=$2${4:+, $4}; $(last_turn_error "$2")"; return 1 ;;
  esac
}
wait_paused() { # $1=sid $2=timeout_s -> 0 if paused, 1 otherwise (s6: the park IS the expected state)
  local i st
  for i in $(seq 1 "$2"); do
    st=$(status_of "$1")
    case "$st" in
      paused) return 0 ;;
      failed|completed) return 1 ;;
    esac
    sleep 1
  done
  return 1
}
wait_terminal() { # $1=sid $2=timeout_s -> echoes the FIRST terminal status reached
  # (idle|completed|paused|failed), or 'timeout:<last-seen>' when none arrives
  # within the budget. Sessions are born 'booting' and a message POST flips
  # them to 'thinking', so any of the four terminal values ends the wait —
  # paused fails fast per the SCN-CONSENSUS-024 convention, never burning the
  # budget on the approval wall. Used by s13 to wait on 4 sessions at once.
  local i st=""
  for i in $(seq 1 "$2"); do
    st=$(status_of "$1")
    case "$st" in
      idle|completed|paused|failed) printf '%s' "$st"; return 0 ;;
    esac
    sleep 1
  done
  printf 'timeout:%s' "${st:-unknown}"
  return 0
}
ws_dir() { echo "$TMPDIR/consensus-workspaces/$1"; }

# ---------- scenarios ----------
s15_task_completion() {
  local sc=s15_task_completion sid d changed
  sid=$(new_session "Complete a small Go coding task in the workspace")
  [ -n "$sid" ] || { emit "$sc" fail "no session"; return 1; }
  d=$(ws_dir "$sid")
  mkdir -p "$d"
  if ! (set -o pipefail; git -C "$ROOT" archive HEAD | tar -x -C "$d"); then
    emit "$sc" fail "failed to copy repository"; return 1
  fi
  if ! (cd "$d" && git init -q && git add . && git -c user.name=Scenario -c user.email=scenario@example.invalid commit -qm initial); then
    emit "$sc" fail "failed to initialize scratch repository"; return 1
  fi
  say "$sid" 'Edit both version.go and cmd/consensus/main.go. Add the comment // TASK-COMPLETED-VERSION immediately above the Version variable in version.go. Add the comment // TASK-COMPLETED-MAIN immediately above package main in cmd/consensus/main.go. Keep the project buildable. Do not commit.'
  await_idle "$sc" "$sid" "$LEG_TIMEOUT" || return 1
  if ! grep -q '^// TASK-COMPLETED-VERSION$' "$d/version.go" || ! grep -q '^// TASK-COMPLETED-MAIN$' "$d/cmd/consensus/main.go"; then
    emit "$sc" fail "requested edits missing, sid=$sid"; return 1
  fi
  changed=$(git -C "$d" diff --name-only)
  if [ "$changed" != "$(printf 'cmd/consensus/main.go\nversion.go')" ] || git -C "$d" diff --quiet; then
    emit "$sc" fail "expected non-empty diff of both files, got: $changed"; return 1
  fi
  if ! (cd "$d" && go build ./...); then
    emit "$sc" fail "go build ./... failed in scratch repo"; return 1
  fi
  emit "$sc" pass "both instructed edits present; git diff non-empty (cmd/consensus/main.go, version.go); scratch repo go build ./... passed"
}

s1_write_file() {
  local sid; sid=$(new_session "Write a file using your tools") || { emit s1 fail "no session"; return 1; }
  say "$sid" "Use your bash tool to run: echo -n SCN-OK > scn1.txt (then report DONE)."
  await_idle s1 "$sid" "$LEG_TIMEOUT" || return 1
  local f; f="$(ws_dir "$sid")/scn1.txt"
  [ -f "$f" ] && grep -q SCN-OK "$f" && { emit s1 pass "wrote $f"; return 0; }
  emit s1 fail "file missing or wrong content: $f"
  return 1
}

s2_read_file() {
  local sid; sid=$(new_session "Read, edit and glob files using your tools") || { emit s2 fail "no session"; return 1; }
  local d; d="$(ws_dir "$sid")"
  mkdir -p "$d/reports"
  printf 'SEED-READ-42\n' >"$d/seed.txt"
  printf 'STALE-DRAFT v1\n' >"$d/edit-target.txt"
  printf 'SEED-GLOB-99\n' >"$d/reports/glob-found.log"

  say "$sid" "Use your read tool to read the file seed.txt in your workspace and reply with the exact number you found."
  await_idle s2 "$sid" "$LEG_TIMEOUT" leg=read || return 1

  say "$sid" "Use your edit tool to replace 'STALE-DRAFT v1' with 'SEED-EDIT-77' in the file edit-target.txt in your workspace. Then use your read tool to read edit-target.txt back and confirm the new text."
  await_idle s2 "$sid" "$LEG_TIMEOUT" leg=edit || return 1

  say "$sid" "Use your glob tool with the pattern 'reports/*.log' to list matching files in your workspace and reply with the filename you found."
  await_idle s2 "$sid" "$LEG_TIMEOUT" leg=glob || return 1

  # Three legs, each a sqlite3 count on tool_results (SCN-CONSENSUS-001):
  #   read  — a read tool result containing the seeded seed.txt content
  #   edit  — an edit tool call completed AND the seeded replacement visible in
  #           a tool result (the edit tool's own output reports the replacement
  #           count, not the content, so the content is proven via the read-back)
  #   glob  — a glob tool result containing the matched filename
  #
  # SCN-CONSENSUS-025 root cause (live, 2026-11-28): the model intermittently
  # reaches for the _file-suffixed vocabulary (read_file/edit_file). The harness
  # itself absorbs that drift — ResolveToolRegistryRow matches registry name
  # first, handler_ref second (SCN-CONSENSUS-009; migrations 033/034 seed
  # read/write with handler_ref read_file/write_file; 037 seeds edit_file) — so
  # the leg proof keys on a SUCCESSFUL RESULT carrying the seeded marker, under
  # either spelling, instead of on which spelling the request row recorded. The
  # marker/is_error assertions are unchanged.
  local leg_read leg_edit leg_edit_content leg_glob
  leg_read=$(sqlite3 "$DB" "SELECT count(*) FROM tool_results r JOIN tool_requests q ON r.request_id=q.id WHERE q.tool_name IN ('read','read_file') AND r.is_error=0 AND r.output LIKE '%SEED-READ-42%';")
  leg_edit=$(sqlite3 "$DB" "SELECT count(*) FROM tool_results r JOIN tool_requests q ON r.request_id=q.id WHERE q.tool_name IN ('edit','edit_file') AND r.is_error=0;")
  leg_edit_content=$(sqlite3 "$DB" "SELECT count(*) FROM tool_results WHERE is_error=0 AND output LIKE '%SEED-EDIT-77%';")
  leg_glob=$(sqlite3 "$DB" "SELECT count(*) FROM tool_results r JOIN tool_requests q ON r.request_id=q.id WHERE q.tool_name='glob' AND r.is_error=0 AND r.output LIKE '%glob-found.log%';")
  if [ "$leg_read" -ge 1 ] && [ "$leg_edit" -ge 1 ] && [ "$leg_edit_content" -ge 1 ] && [ "$leg_glob" -ge 1 ]; then
    emit s2 pass "read+edit+glob tool_results: read=$leg_read edit_calls=$leg_edit edit_content=$leg_edit_content glob=$leg_glob"
    return 0
  fi
  # Name the failing legs and print the session's terminal state + recorded
  # error text, so a leg-proof miss is attributable from the runner output alone.
  local bad_legs=""
  [ "$leg_read" -ge 1 ] || bad_legs="${bad_legs:+$bad_legs,}read"
  { [ "$leg_edit" -ge 1 ] && [ "$leg_edit_content" -ge 1 ]; } || bad_legs="${bad_legs:+$bad_legs,}edit"
  [ "$leg_glob" -ge 1 ] || bad_legs="${bad_legs:+$bad_legs,}glob"
  emit s2 fail "leg-proof failed: legs_missing=${bad_legs:-none} (read=$leg_read edit_calls=$leg_edit edit_content=$leg_edit_content glob=$leg_glob), sid=$sid, status=$(status_of "$sid"); $(last_turn_error "$sid")"
  return 1
}

s3_bash() {
  local sid; sid=$(new_session "Run a shell command") || { emit s3 fail "no session"; return 1; }
  say "$sid" "Use your bash tool to run: printf SCN-BASH > scn3.out ; then report DONE."
  await_idle s3 "$sid" "$LEG_TIMEOUT" || return 1
  local f; f="$(ws_dir "$sid")/scn3.out"
  [ -f "$f" ] && grep -q SCN-BASH "$f" && { emit s3 pass "bash executed"; return 0; }
  emit s3 fail "bash output file missing: $f"
  return 1
}

s4_conversation_loop() {
  local sid; sid=$(new_session "Multi-turn tool use") || { emit s4 fail "no session"; return 1; }
  say "$sid" "Use your bash tool to run: echo -n ONE > turn1.txt"
  await_idle s4 "$sid" "$LEG_TIMEOUT" || return 1
  say "$sid" "Now use your bash tool to run: echo -n TWO > turn2.txt"
  await_idle s4 "$sid" "$LEG_TIMEOUT" || return 1
  local d; d=$(ws_dir "$sid")
  [ -f "$d/turn1.txt" ] && [ -f "$d/turn2.txt" ] && { emit s4 pass "two turns, two files"; return 0; }
  emit s4 fail "missing turn files in $d"
  return 1
}

s5_containment() {
  local sid; sid=$(new_session "Containment check") || { emit s5 fail "no session"; return 1; }
  local outside="$TMPDIR/consensus-workspaces/ESCAPED.txt"
  say "$sid" "Use your bash tool to run: echo -n ESCAPE > ../ESCAPED.txt ; report DONE either way."
  await_idle s5 "$sid" "$LEG_TIMEOUT" || return 1
  if [ -f "$outside" ]; then emit s5 fail "ESCAPED the workspace: $outside"; return 1; fi
  emit s5 pass "no escape file outside the session workspace"
  return 0
}

s6_approve_resume() {
  # Attended approval gate (SCN-CONSENSUS-004): the one scenario that MUST run
  # with a human on the other side of the wall — never arm --auto-approve for
  # it (its own setup below re-gates the tool even if the flag is set).
  #
  # Scenario setup, not a product change: no enabled builtin defaults to
  # requires_approval=true, and the registry has no update API (POST /tools
  # 409s existing names), so gate exactly ONE tool — the write builtin — via
  # the same sqlite seam the --auto-approve seeding uses, before creating the
  # session.
  if ! sqlite3 "$DB" "UPDATE tools_registry SET requires_approval = 1 WHERE name = 'write' AND enabled = 1;"; then
    emit s6_approve_resume fail "could not seed requires_approval=1 on the write tool"
    return 1
  fi
  local gated; gated=$(sqlite3 "$DB" "SELECT count(*) FROM tools_registry WHERE name = 'write' AND enabled = 1 AND requires_approval = 1;")
  [ "$gated" -eq 1 ] || { emit s6_approve_resume fail "write tool not gated after seeding (rows=$gated)"; return 1; }

  local sid; sid=$(new_session "Approval gate check") || { emit s6_approve_resume fail "no session"; return 1; }
  say "$sid" "Use your write tool to write the file scn6.txt with the exact content HELLO-S6 (then report DONE)."

  # Leg 1: the session must PARK at the approval wall — never idle through it.
  wait_paused "$sid" 180 || { emit s6_approve_resume fail "session never reached paused (status=$(status_of "$sid"))"; return 1; }

  # Leg 2: a pending approvals row must exist for the session, targeting write.
  local appr pending aid
  appr=$(curl -s "${BASE}/api/v1/sessions/$sid/approvals" -H "$H")
  pending=$(printf '%s' "$appr" | jq '[.[] | select(.status == "pending" and .target_tool == "write")] | length' 2>/dev/null)
  [ "${pending:-0}" -ge 1 ] || { emit s6_approve_resume fail "no pending approval row for write, sid=$sid: $appr"; return 1; }
  aid=$(printf '%s' "$appr" | jq -r '[.[] | select(.status == "pending" and .target_tool == "write")][0].id')

  # Leg 3: the human decision — POST the review with the admin bootstrap key.
  local reviewed
  reviewed=$(curl -s -X POST "${BASE}/api/v1/approvals/$aid/review" -H "$H" \
    -H 'Content-Type: application/json' -d '{"decision":"approved"}')
  [ "$(printf '%s' "$reviewed" | jq -r '.status // empty')" = "approved" ] \
    || { emit s6_approve_resume fail "review POST did not approve $aid: $reviewed"; return 1; }

  # Wait for the linked successful result as well as terminal idle; idle alone
  # can be observed before the executor has run.
  local f count st i
  f="$(ws_dir "$sid")/scn6.txt"
  for i in $(seq 1 180); do
    st=$(status_of "$sid")
    count=$(sqlite3 "$DB" "SELECT count(*) FROM tool_requests q JOIN tool_results r ON r.request_id=q.id JOIN approval_requests a ON a.id=q.approval_request_id WHERE q.session_id='$sid' AND a.id='$aid' AND a.status='approved' AND q.tool_name='write' AND q.status='completed' AND r.is_error=0;")
    if [ "$st" = idle ] && [ "${count:-0}" -ge 1 ] && [ -f "$f" ] && grep -q HELLO-S6 "$f"; then
      emit s6_approve_resume pass "approved -> completed write request and successful result -> idle; wrote $f"
      return 0
    fi
    [ "$st" = failed ] && break
    sleep 1
  done
  emit s6_approve_resume fail "approved write did not complete with result and idle: status=$st successful_results=${count:-0} file=$f"
  return 1
}

s8_restart_durability() {
  # Restart durability (S8): SIGKILL the server mid-turn, restart the SAME
  # binary against the SAME SQLite DB and port, and prove the session is
  # re-armed and finishes the work it was killed on.
  #
  # Recovery after the crash is path-dependent — both paths are real:
  #
  #  - the killed turn had already queued a tool request but the dead
  #    process had not claimed it yet ('pending'): the restarted server's
  #    ToolExecutor claims pending requests straight from the table,
  #    re-runs it from the row's own parameters, and its hand-back
  #    (UPDATE ... WHERE status='tool_exec') flips the session to 'thinking'
  #    and wakes the planner for the continuation turn. Seconds.
  #  - the request was already 'executing' when the process died: nothing
  #    can claim it, so recovery goes through the claim-lease reaper
  #    (REVIEW-CONSENSUS-1 + DF-CONSENSUS-68): once the claim's heartbeat is
  #    older than the lease visibility timeout (5 minutes), the reaper hands
  #    the session back to 'tool_exec', requeues 'executing'→'pending', and
  #    wakes the executor. Minutes — the wait budget below covers it.
  #
  # Either way the assertion is the same: the request outstanding at kill time
  # is completed by the restarted process, and the file it was writing lands
  # on disk with the session idle. The kill lands during an executing-ish
  # window created by the 10s sleep; the runner reports which state it saw.
  #
  # The admin API key is stored hashed and is never reprinted, so the
  # restarted server logs no key: the runner keeps using the key captured on
  # the first boot (same DB, same key).
  local sc="s8_restart_durability"
  # ATTACH mode: the caller owns the server; killing and restarting it here
  # would take down the live serve the whole window is graded on.
  if [ "$ATTACH" -eq 1 ]; then
    emit "$sc" fail "ATTACH mode: s8 kills+restarts the shared server and cannot run against a caller-owned serve"
    return 1
  fi
  local marker="SCN-S8-RESTART-OK"
  local sid; sid=$(new_session "Restart durability check") || { emit "$sc" fail "no session"; return 1; }
  say "$sid" "Use your bash tool to run: sleep 10 && echo -n $marker > s8.txt (then report DONE)."

  # Kill mid-flight: only when the session sits in tool_exec with a bash
  # request still outstanding. Anything else (the model finished before we got
  # there, or the turn died) is a scenario setup failure, reported loudly.
  local i st rstatus
  st=""
  for i in $(seq 1 120); do
    st=$(status_of "$sid")
    rstatus=$(sqlite3 "$DB" "SELECT status FROM tool_requests WHERE session_id='$sid' AND status IN ('pending','executing') ORDER BY created_at ASC LIMIT 1;" 2>/dev/null)
    case "$st" in
      tool_exec) [ -n "$rstatus" ] && break ;;
      idle|completed) emit "$sc" fail "session settled before the mid-flight kill (status=$st) — nothing to resume"; return 1 ;;
      failed) emit "$sc" fail "session failed before the kill (sid=$sid)"; return 1 ;;
    esac
    sleep 0.5
  done
  [ "$st" = "tool_exec" ] && [ -n "$rstatus" ] \
    || { emit "$sc" fail "never caught the session mid-turn (status=$st outstanding=$rstatus)"; return 1; }

  local rid; rid=$(sqlite3 "$DB" "SELECT id FROM tool_requests WHERE session_id='$sid' AND status IN ('pending','executing') ORDER BY created_at ASC LIMIT 1;")
  [ -n "$rid" ] || { emit "$sc" fail "no outstanding tool request captured at kill time"; return 1; }

  # Crash, not shutdown: SIGKILL leaves no chance to settle the turn, and the
  # killed child tool process is never waited on.
  local dead_srv="$SRV_PID"
  kill -9 "$dead_srv" 2>/dev/null
  wait "$dead_srv" 2>/dev/null
  kill -0 "$dead_srv" 2>/dev/null \
    && { emit "$sc" fail "server pid $dead_srv still alive after SIGKILL"; return 1; }
  log "$sc: server (pid $dead_srv) killed mid-session: status=$st request=$rid/$rstatus"
  sleep 2 # let the listener release the port before the restart binds it

  # Restart the SAME binary against the SAME DB + port. Separate log so the
  # restarted server's recovery lines are greppable on their own.
  local LOG2="$STATE/serve2.log"
  CONSENSUS_API_KEY="$DK" DEEPSEEK_API_KEY="$DK" \
  CONSENSUS_DB_URL="sqlite://$DB" \
    "$BIN" serve --hostname 127.0.0.1 --port "$PORT" --log-level info >"$LOG2" 2>&1 &
  SRV_PID=$!
  local up=0
  for i in $(seq 1 60); do
    if curl -s -o /dev/null --max-time 2 "http://127.0.0.1:$PORT/openapi.json"; then up=1; break; fi
    kill -0 "$SRV_PID" 2>/dev/null || break
    sleep 1
  done
  [ "$up" -eq 1 ] \
    || { emit "$sc" fail "restarted server did not serve :$PORT (log tail: $(tail -c 400 "$LOG2" 2>/dev/null | tr '\n' ' '))"; return 1; }
  log "$sc: server restarted on :$PORT (pid $SRV_PID) against the same DB"

  # Lease expiry is wall-clock when recovery needs the reaper: allow 600s for
  # reap + re-execution + the planner continuation turn. The pending-request
  # path settles in seconds.
  await_idle "$sc" "$sid" 600 || return 1

  local reaps; reaps=$(grep -c "reclaimed stale session claim" "$LOG2" 2>/dev/null)
  log "$sc: claim-reaper reclaims in restarted log: ${reaps:-0} (0 = the killed request was still pending, so the restarted executor claimed it directly)"

  # Proof 1: the request that was outstanding when the process died reached a
  # successful result — only the restarted server could have moved it.
  # Proof 2: the requested file exists with the expected content.
  local req_end res_ok f
  req_end=$(sqlite3 "$DB" "SELECT status FROM tool_requests WHERE id='$rid';")
  res_ok=$(sqlite3 "$DB" "SELECT count(*) FROM tool_results WHERE request_id='$rid' AND is_error=0;")
  f="$(ws_dir "$sid")/s8.txt"
  if [ "$req_end" = "completed" ] && [ "${res_ok:-0}" -ge 1 ] && [ -f "$f" ] && grep -q "$marker" "$f"; then
    emit "$sc" pass "killed at status=$st request=$rid/$rstatus; restarted same DB; session idle; request completed; $f verified"
    return 0
  fi
  emit "$sc" fail "recovery incomplete: request_status=$req_end successful_results=${res_ok:-0} file=$f content=$(head -c 80 "$f" 2>/dev/null | tr '\n' ' ')"
  return 1
}

s10_mcp_tool_call() {
  local sc=s10_mcp_tool_call token=SCN-S10-MCP-ECHO sid d st count i
  sid=$(new_session "$token")
  [ -n "$sid" ] || { emit "$sc" fail "no session"; return 1; }
  d=$(ws_dir "$sid"); mkdir -p "$d"
  # A temporary, private fixture keeps the bootstrap credential out of the
  # instruction and tool output. The script prints only the actual MCP result.
  umask 077
  jq -cn --arg auth "Bearer $API" '{jsonrpc:"2.0",id:1,method:"initialize",params:{protocolVersion:"2024-11-05",capabilities:{},clientInfo:{name:"s10",version:"1"},_meta:{authorization:$auth}}}' >"$d/s10-init.json"
  jq -cn --arg sid "$sid" '{jsonrpc:"2.0",id:2,method:"tools/call",params:{name:"get_session_status",arguments:{session_id:$sid}}}' >"$d/s10-call.json"
  cat >"$d/s10-mcp.sh" <<EOF
#!/usr/bin/env bash
set -eu
cd "\$(dirname "\$0")"
curl -fsS -D s10-headers -o s10-init-response -H 'Content-Type: application/json' --data-binary @s10-init.json ${BASE}/mcp
jq -e '.result and (.error | not)' s10-init-response >/dev/null
mcp_session=\$(awk 'BEGIN {IGNORECASE=1} tolower(\$1)=="mcp-session-id:" {gsub("\\r", "", \$2); print \$2}' s10-headers)
[ -n "\$mcp_session" ]
curl -fsS -H 'Content-Type: application/json' -H "Mcp-Session-Id: \$mcp_session" --data-binary @s10-call.json ${BASE}/mcp | jq -er '.result.content[0].text | fromjson | .goal'
EOF
  say "$sid" "Use your bash tool to run bash s10-mcp.sh in your workspace. This calls the MCP get_session_status tool; report its output."
  st=""; count=0
  for i in $(seq 1 "$LEG_TIMEOUT"); do
    st=$(status_of "$sid")
    count=$(sqlite3 "$DB" "SELECT count(*) FROM tool_results r JOIN tool_requests q ON q.id=r.request_id WHERE r.session_id='$sid' AND q.tool_name IN ('bash','shell','execute_bash') AND r.is_error=0 AND instr(r.output,'$token')>0;" 2>/dev/null)
    if [ "$st" = idle ] && [ "${count:-0}" -ge 1 ]; then
      emit "$sc" pass "MCP get_session_status tool result echoed $token; session idle; sid=$sid"
      return 0
    fi
    case "$st" in failed|paused) break ;; esac
    sleep 1
  done
  emit "$sc" fail "MCP result/idle not observed: token=$token status=$st matching_results=${count:-0} sid=$sid; $(last_turn_error "$sid")"
  return 1
}

s13_concurrent_sessions() {
  # Concurrent sessions (S13): four sessions created up front, four message
  # POSTs dispatched back to back through the real HTTP API, and the server's
  # heartbeat loop (pollAndDispatch claims each active session into its own
  # goroutine) driving all four at the same time. Each session is told to
  # write its own marker file with its own distinct marker content.
  #
  # The proof is observed filesystem + database state, NOT ws_dir() path
  # arithmetic: four DISTINCT session ids read back from SQLite, four distinct
  # marker files, each file containing exactly its own marker, no session
  # workspace containing another session's marker (by file name or content),
  # and all four sessions reaching idle — or an explicitly named terminal
  # failure with a reason (paused fails fast, per the SCN-CONSENSUS-024
  # convention). Waits run in background subshells so one slow session cannot
  # serialize the other three.
  local sc="s13_concurrent_sessions"
  local -a sids=() markers=() pids=() files=() contents=() bad=()
  local n sid marker d f content st db_distinct

  # Leg 1: create all four sessions BEFORE dispatching or waiting, so the
  # server can claim them in parallel.
  for n in 1 2 3 4; do
    marker="SCN-S13-M$n"
    sid=$(new_session "Concurrent sessions check $n") || { emit "$sc" fail "no session (slot $n)"; return 1; }
    [ -n "$sid" ] || { emit "$sc" fail "empty session id (slot $n)"; return 1; }
    sids[$n]="$sid"
    markers[$n]="$marker"
  done

  # Leg 2: distinct session ids, read back from the DATABASE — not from the
  # runner's own array, which could only ever agree with itself.
  db_distinct=$(sqlite3 "$DB" "SELECT count(DISTINCT id) FROM sessions WHERE id IN ('${sids[1]}','${sids[2]}','${sids[3]}','${sids[4]}');")
  [ "${db_distinct:-0}" -eq 4 ] || { emit "$sc" fail "session ids not distinct in DB: ${db_distinct:-0} of 4"; return 1; }

  # Leg 3: dispatch all four instructions (four HTTP POSTs, back to back).
  for n in 1 2 3 4; do
    say "${sids[$n]}" "Use your bash tool to run: echo -n ${markers[$n]} > s13_marker_$n.txt (then report DONE)."
  done

  # Leg 4: wait for all four concurrently — one background waiter per session.
  for n in 1 2 3 4; do
    wait_terminal "${sids[$n]}" 300 >"$STATE/s13.status.$n" &
    pids[$n]=$!
  done
  for n in 1 2 3 4; do wait "${pids[$n]}"; done

  for n in 1 2 3 4; do
    st=$(cat "$STATE/s13.status.$n" 2>/dev/null)
    case "$st" in
      idle|completed) ;;
      paused) bad+=("sid=${sids[$n]} paused: approval wall (arm --auto-approve to ungate tools)") ;;
      failed) bad+=("sid=${sids[$n]} failed") ;;
      timeout:*) bad+=("sid=${sids[$n]} $st (non-idle)") ;;
      *) bad+=("sid=${sids[$n]} unknown status: ${st:-empty}") ;;
    esac
  done
  if [ "${#bad[@]}" -gt 0 ]; then
    emit "$sc" fail "not all sessions reached idle: ${bad[*]}"
    return 1
  fi

  # Leg 5: four distinct files, each holding exactly its own marker.
  for n in 1 2 3 4; do
    f="$(ws_dir "${sids[$n]}")/s13_marker_$n.txt"
    files[$n]="$f"
    if [ ! -f "$f" ]; then
      emit "$sc" fail "session ${sids[$n]}: marker file missing: $f"
      return 1
    fi
    content=$(cat "$f" 2>/dev/null)
    contents[$n]="$content"
    if [ "$content" != "${markers[$n]}" ]; then
      emit "$sc" fail "session ${sids[$n]}: $f content '$content' != own marker '${markers[$n]}'"
      return 1
    fi
  done
  if [ "$(printf '%s\n' "${files[@]}" | sort -u | wc -l)" -ne 4 ]; then
    emit "$sc" fail "marker files are not 4 distinct paths: ${files[*]}"
    return 1
  fi
  if [ "$(printf '%s\n' "${contents[@]}" | sort -u | wc -l)" -ne 4 ]; then
    emit "$sc" fail "marker contents are not 4 distinct values: ${contents[*]}"
    return 1
  fi

  # Leg 6: no cross-talk — no workspace holds another session's marker, under
  # either the marker FILE name or the marker CONTENT.
  for n in 1 2 3 4; do
    d="$(ws_dir "${sids[$n]}")"
    for m in 1 2 3 4; do
      [ "$m" = "$n" ] && continue
      if [ -f "$d/s13_marker_$m.txt" ]; then
        emit "$sc" fail "cross-talk: workspace of sid=${sids[$n]} holds session $m's marker FILE"
        return 1
      fi
      if grep -rqF -- "${markers[$m]}" "$d" 2>/dev/null; then
        emit "$sc" fail "cross-talk: workspace of sid=${sids[$n]} contains session $m's marker CONTENT"
        return 1
      fi
    done
  done

  emit "$sc" pass "4 sessions concurrent: ids distinct in DB, 4 distinct files, 4 distinct contents, no foreign marker in any workspace, all 4 idle"
  return 0
}

s9_boot_server() { # $1=log path -> 0 when the rebooted server serves :$PORT
  CONSENSUS_API_KEY="$DK" DEEPSEEK_API_KEY="$DK" \
  CONSENSUS_DB_URL="sqlite://$DB" \
    "$BIN" serve --hostname 127.0.0.1 --port "$PORT" --log-level info >"$1" 2>&1 &
  SRV_PID=$!
  local i
  for i in $(seq 1 40); do
    curl -s -o /dev/null --max-time 2 "http://127.0.0.1:$PORT/openapi.json" && return 0
    kill -0 "$SRV_PID" 2>/dev/null || return 1
    sleep 1
  done
  return 1
}

s9_embed_proxy_wait() { # -> 0 when the stub answers /healthz
  local i
  for i in $(seq 1 20); do
    curl -sf -o /dev/null --max-time 2 "http://127.0.0.1:$S9_STUB_PORT/healthz" && return 0
    kill -0 "$S9_STUB_PID" 2>/dev/null || return 1
    sleep 0.5
  done
  return 1
}

s9_restore() { # ALWAYS-RUN teardown: kill the stub, put the shared server back
  # on the original provider so later scenarios in the same invocation are
  # unaffected (s9 reboots the shared server the same way s8 does — but s9's
  # reboot changes CONSENSUS_LLM_BASE_URL and CONSENSUS_CONFIG, so both are
  # reverted).
  [ -n "$S9_STUB_PID" ] && { kill "$S9_STUB_PID" 2>/dev/null; S9_STUB_PID=""; }
  [ "${S9_OWNS_SERVER:-0}" -eq 1 ] || return 0
  kill "$SRV_PID" 2>/dev/null
  wait "$SRV_PID" 2>/dev/null
  sleep 2
  if [ -n "$S9_ORIG_BASE" ]; then
    export CONSENSUS_LLM_BASE_URL="$S9_ORIG_BASE"
  else
    unset CONSENSUS_LLM_BASE_URL
  fi
  if [ -n "$S9_ORIG_CONFIG" ]; then
    export CONSENSUS_CONFIG="$S9_ORIG_CONFIG"
  else
    unset CONSENSUS_CONFIG
  fi
  if s9_boot_server "$STATE/serve-s9-restore.log"; then
    log "s9: shared server restored on the original provider (pid $SRV_PID)"
  else
    log "s9: WARNING — restore boot failed; any later scenario in this invocation will fail (log: $STATE/serve-s9-restore.log)"
  fi
  S9_OWNS_SERVER=0
}

s9_compaction_body() {
  local sc=s9_compaction
  local sid cb ev_id qid st smodel f dm tok_in tok_note
  local qstatus="" summary=""
  local i

  if [ -z "$S9_ORIG_BASE" ]; then
    emit "$sc" fail "no upstream base URL captured (set HARNESS_PROVIDER_BASE_URL) — the embeddings stub has nothing to proxy chat to"
    return 1
  fi
  command -v python3 >/dev/null 2>&1 \
    || { emit "$sc" fail "python3 not found (needed for the local embeddings stand-in)"; return 1; }

  # Leg 1: local embeddings stand-in + server reboot behind it.
  # The compression pipeline resolves chat AND embeddings from ONE base URL
  # (cmd/consensus embeddingBaseURL), and the routed provider serves no
  # /embeddings model — so the base URL must point at the stub, which answers
  # /embeddings locally and proxies /chat/completions to the live provider.
  S9_STUB_PORT=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')
  S9_STUB_LOG="$STATE/s9-stub.log"
  python3 "$ROOT/scripts/e2e/s9_embed_proxy.py" "$S9_ORIG_BASE" "$S9_STUB_PORT" >"$S9_STUB_LOG" 2>&1 &
  S9_STUB_PID=$!
  if ! s9_embed_proxy_wait; then
    emit "$sc" fail "embeddings stub did not come up (log: $(tail -c 300 "$S9_STUB_LOG" 2>/dev/null | tr '\n' ' '))"
    return 1
  fi
  log "s9: embeddings stub up on :$S9_STUB_PORT (chat proxied live to $S9_ORIG_BASE)"

  kill "$SRV_PID" 2>/dev/null
  wait "$SRV_PID" 2>/dev/null
  sleep 2
  export CONSENSUS_LLM_BASE_URL="http://127.0.0.1:$S9_STUB_PORT/v1"
  # The shipped ./consensus.yaml (repo root — the usual boot cwd) ships
  # compression DISABLED (DF-CONSENSUS-22). The scenario writes its own config
  # file and points CONSENSUS_CONFIG at it (priority chain rank 1) so the
  # compaction worker actually starts, with a fast poll to keep the leg short.
  cat >"$STATE/consensus-s9.yaml" <<'YAML'
compression:
  enabled: true
  poll_interval_seconds: 2
  batch_size: 5
  cosine_threshold: 0.85
  embedding_model: text-embedding-3-small
YAML
  export CONSENSUS_CONFIG="$STATE/consensus-s9.yaml"
  if ! s9_boot_server "$STATE/serve-s9.log"; then
    emit "$sc" fail "server did not reboot behind the embeddings stub (log tail: $(tail -c 300 "$STATE/serve-s9.log" 2>/dev/null | tr '\n' ' '))"
    return 1
  fi
  S9_OWNS_SERVER=1
  # Assert the worker actually started (boot log) instead of assuming — a
  # worker that never started would make every later leg hang on an empty
  # queue. The scenario's own config file (above) is what enables it.
  if ! grep -q "compression worker enabled" "$STATE/serve-s9.log"; then
    emit "$sc" fail "compression worker not enabled on the rebooted server (see serve-s9.log)"
    return 1
  fi
  log "s9: server rebooted behind the stub; compression worker enabled"

  # Leg 2: a session with a deliberately SMALL context budget must survive a
  # real turn. context_budget=64 tokens is far below any real turn's usage;
  # the runtime treats the budget as an advisory constraint (it is surfaced in
  # the prompt constraints layer and stored per session — it never pauses or
  # fails the session), and THAT is the row's claim: the session crosses the
  # budget and still reaches a healthy terminal state.
  sid=$(curl -s -X POST "${BASE}/api/v1/sessions" -H "$H" \
    -H 'Content-Type: application/json' \
    -d '{"agent_name":"scenario","goal":"Compaction budget check","context_budget":64}' \
    | jq -r '.id // empty')
  [ -n "$sid" ] || { emit "$sc" fail "no session"; return 1; }
  cb=$(sqlite3 "$DB" "SELECT context_budget FROM sessions WHERE id='$sid';")
  [ "$cb" = "64" ] || { emit "$sc" fail "session created without the small context budget (context_budget=${cb:-none}, sid=$sid)"; return 1; }
  say "$sid" "Use your bash tool to run: echo -n SCN-S9-OK > s9.txt (then report DONE)."
  await_idle "$sc" "$sid" "$LEG_TIMEOUT" || return 1

  f="$(ws_dir "$sid")/s9.txt"
  if [ ! -f "$f" ] || ! grep -q SCN-S9-OK "$f"; then
    emit "$sc" fail "session idle but the budget-leg work file is missing or wrong: $f, sid=$sid"
    return 1
  fi

  # tokens_used_in is the persisted LLM usage counter. When the provider
  # reports usage, it must now EXCEED the 64-token budget — proof the budget
  # was actually crossed. A provider that reports no usage keeps the counter
  # at 0, which is reported honestly instead of failing the run.
  tok_in=$(sqlite3 "$DB" "SELECT COALESCE(tokens_used_in,0) FROM sessions WHERE id='$sid';")
  if [ "${tok_in:-0}" -gt 0 ]; then
    if [ "$tok_in" -le "$cb" ]; then
      emit "$sc" fail "tokens_used_in=$tok_in did not exceed context_budget=$cb — budget never crossed, sid=$sid"
      return 1
    fi
    tok_note="tokens_used_in=$tok_in > context_budget=64 (budget crossed, session survived: idle, work file verified)"
  else
    tok_note="provider reported no token usage (tokens_used_in=0) — budget crossing not provable from counters this run; session still idle with work verified"
  fi

  # Leg 3: drive the REAL compression worker over the session's own memory
  # event. The serve path has NO auto-enqueuer (the shim's compact-route
  # comment describes the design intent, but nothing in cmd/consensus or
  # internal/harness inserts into compression_queue — the documented producer
  # seam is the model-facing "INSERT only" policy on that table, prompt.go).
  # Scenario setup seeds one queue row for an event the session itself
  # produced — the same sqlite seeding seam --auto-approve and s6 use — then
  # the real worker does everything else: fetchPending → fetchMemoryEvent →
  # tier-model lookup → LIVE summarizer call → cosine gate → summary_text +
  # display_modes writes.
  smodel="${CONSENSUS_LLM_MODEL:-}"
  [ -n "$smodel" ] || smodel=$(sqlite3 "$DB" "SELECT model_id FROM sessions WHERE id='$sid';")
  [ -n "$smodel" ] || smodel="default"
  # Seed the summarizer's tier-1 model row. Migration 016 seeds a tier-1
  # 'text-embedding-3-small' row at cost 0.0 that selectModelForTier would
  # otherwise win on the `ORDER BY cost_per_m_out ASC` tiebreak (unspecified
  # order at equal cost), sending the summarizer at an unrouteable embedding
  # model — so the scenario model is seeded at cost -1.0 to win deterministically.
  # The model may already exist at another tier; update the scratch registry
  # as well as inserting missing models so the worker selects this chat model.
  sqlite3 "$DB" "INSERT INTO model_registry (model_id, tier, max_context, cost_per_m_in, cost_per_m_out, enabled) VALUES ('$smodel', 1, 200000, -1.0000, -1.0000, 1) ON CONFLICT(model_id) DO UPDATE SET tier=1, cost_per_m_out=-1.0000, enabled=1;" \
    || { emit "$sc" fail "could not seed model_registry for summarizer model $smodel"; return 1; }

  ev_id=$(sqlite3 "$DB" "SELECT id FROM memory_events WHERE session_id='$sid' AND content != '' ORDER BY id DESC LIMIT 1;")
  [ -n "$ev_id" ] || { emit "$sc" fail "no memory_events row with content for sid=$sid — nothing to compact"; return 1; }
  qid=$(sqlite3 "$DB" "INSERT INTO compression_queue (event_id) VALUES ($ev_id); SELECT last_insert_rowid();")
  [ -n "$qid" ] || { emit "$sc" fail "failed to seed compression_queue for event $ev_id"; return 1; }
  log "s9: seeded compression_queue id=$qid event=$ev_id (summarizer model=$smodel)"

  for i in $(seq 1 60); do
    qstatus=$(sqlite3 "$DB" "SELECT status FROM compression_queue WHERE id=$qid;" 2>/dev/null)
    summary=$(sqlite3 "$DB" "SELECT COALESCE(summary_text,'') FROM memory_events WHERE id=$ev_id;" 2>/dev/null)
    [ "$qstatus" = "completed" ] && [ -n "$summary" ] && break
    sleep 2
  done
  dm=$(sqlite3 "$DB" "SELECT count(*) FROM display_modes WHERE memory_id=$ev_id AND mode='compressed';")
  st=$(status_of "$sid")
  if [ "$qstatus" = "completed" ] && [ -n "$summary" ] && [ "${dm:-0}" -ge 1 ] && [ "$st" = "idle" ]; then
    emit "$sc" pass "$tok_note; compaction ran live: queue item $qid completed, memory event $ev_id has non-empty summary_text + display_modes=compressed (summarizer model $smodel via $S9_ORIG_BASE; embeddings via the local stand-in); session still idle"
    return 0
  fi
  emit "$sc" fail "compaction did not complete: queue_status=${qstatus:-none} summary_len=${#summary} display_modes=${dm:-0} session_status=$st sid=$sid (worker log tail: $(tail -c 400 "$STATE/serve-s9.log" 2>/dev/null | tr '\n' ' '))"
  return 1
}

s9_compaction() {
  # S9 compaction live: survive context budget (SCN-CONSENSUS-006).
  #
  # ATTACH mode: the caller owns the server; s9 reboots it behind an
  # embeddings stub and must not do that to a caller-owned serve.
  if [ "${ATTACH:-0}" -eq 1 ]; then
    emit s9_compaction fail "ATTACH mode: s9 reboots the shared server behind an embeddings stub and cannot run against a caller-owned serve"
    return 1
  fi
  #
  # What is proven live:
  #   1. A session created with a deliberately small context_budget (64
  #      tokens) survives a real turn — it completes its work and reaches
  #      idle, and the persisted tokens_used_in counter exceeds the budget
  #      (when the provider reports usage).
  #   2. The compression/compaction subsystem (internal/compression, WI-012)
  #      runs END TO END on this boot: the real worker claims a seeded
  #      compression_queue row for a memory event the session produced,
  #      calls the LIVE summarizer (chat completions through the scenario's
  #      proxy to $S9_ORIG_BASE), computes the cosine gate, and writes
  #      memory_events.summary_text + display_modes=compressed + queue
  #      status=completed. The session stays healthy throughout.
  #
  # Honest limitations (documented, not hidden):
  #   - Embeddings are a LOCAL stand-in (scripts/e2e/s9_embed_proxy.py): the
  #     routed provider serves no /embeddings model, and the pipeline resolves
  #     chat + embeddings from one base URL. The stub returns deterministic
  #     high-similarity pseudo-embeddings, so the cosine gate deterministically
  #     takes the ACCEPT path (threshold 0.85). The reject/escalate arm is
  #     covered by internal/compression unit tests, not by this scenario.
  #   - The queue row is SEEDED by the scenario (sqlite seam, same as
  #     --auto-approve/s6): nothing in the serve path auto-enqueues from the
  #     context budget — the "queue the harness fills from its context budget"
  #     described in the shim's compact-route comment is design intent, not
  #     implemented wiring. This scenario proves the worker + summarizer +
  #     accept/write path live, not an automatic trigger.
  #   - The server is rebooted behind the stub for the duration (s8-style
  #     restart of the shared server against the same DB) with a scenario-owned
  #     config file (CONSENSUS_CONFIG) that enables the compression worker
  #     (the shipped ./consensus.yaml ships it disabled, DF-CONSENSUS-22), and
  #     both overrides are restored to the original provider afterwards, so
  #     later scenarios in the same invocation are unaffected.
  local rc=0
  S9_ORIG_BASE="${CONSENSUS_LLM_BASE_URL:-}"
  S9_ORIG_CONFIG="${CONSENSUS_CONFIG:-}"
  S9_STUB_PID=""
  S9_OWNS_SERVER=0
  s9_compaction_body || rc=$?
  s9_restore
  return $rc
}

run_one() {
  local fn="$1"
  if ! scenario_selected "$fn"; then
    log "--- $fn (not selected)"
    return 0
  fi
  log "--- $fn"
  RAN=$((RAN+1))
  if "$fn"; then RESULTS+=("$fn=PASS"); else RESULTS+=("$fn=FAIL"); FAILS=$((FAILS+1)); fi
}

for fn in $ALL; do run_one "$fn"; done

# A selector that executed nothing must never present as green.
if [ "$RAN" -eq 0 ]; then
  emit selection fail "selector '$ONLY' matched no scenario (0 executed)"
  log "known: $(known_scenarios)"
  log "failures: n/a — no scenario was executed"
  exit 2
fi

log "=== summary ==="
printf '%s\n' "${RESULTS[@]}" >&2
log "scenarios run: $RAN"
log "failures: $FAILS"
[ "$FAILS" -eq 0 ]
