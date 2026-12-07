# SCN-CONSENSUS-035 graded soak verdict

Fix: agent-authored audit_logs.result DML mapping (commit 709e451d,
internal/harness/scn035_audit_result_domain.go) — policy layer maps the
`result` literal of INSERT INTO audit_logs into the schema's
committed/rolled_back domain before exec; unrecognised values map
conservatively to rolled_back. No schema change.

Provider note: DEEPSEEK_API_KEY returned HTTP 402 Insufficient Balance
(request_id 683c0a49) at probe time, so the soak ran against the
OpenAI-compatible fallback HARNESS_PROVIDER_BASE_URL=https://ollama.com/v1,
HARNESS_MODEL=gpt-oss:120b (OLLAMA_CLOUD_API_KEY). First attempt with
gpt-oss:20b failed the s4 gate arm on model competence (turn2 bash not run);
120b passed.

Result: scripts/e2e/soak-s9.sh, PORT=18088, SOAK_SECONDS=600,
SOAK_SESSIONS=5, exit 0.

- window: 2026-12-07T10:58:29Z .. 11:08:29Z
- gate arm: s4_conversation_loop PASS (rc=0, "two turns, two files")
- same-serve witness: ONE server process (pid 780336) for gate + all 5 sessions
- claim_bail_count=0, database_locked_count=0
- sessions: 2,3,4,5 idle; 1 terminal failed WITH recorded reason
  ("respond action requires message_to_user" — model emitted a malformed
  respond action; audit iteration 313, result=rolled_back; unrelated to
  audit_logs.result CHECK)
- grep -c 'CHECK constraint failed' serve.log = 0 (full window, see serve.log)

VERDICT=PASS
