# Harness scenario hardening run — 2026-12-07 09:15 -05 — provider outage (402)

## Run facts

- HEAD at run: `git rev-parse HEAD` captured post-run = commit `de957d34` (origin/main, clean tree pre-run)
- Command: `bash scripts/e2e/harness-scenarios.sh` (default ALL set, no `--auto-approve`)
- Server: throwaway on :18460, pid 198214; exit code 1
- Result: **11 run / 11 FAIL**

## Scenario lines (verbatim)

```
--- s1_write_file
{"scenario":"s1","status":"fail","detail":"paused: no pending approval row — consecutive-error circuit breaker (or other non-approval pause), sid=0496f121-2025-42ed-b5de-c734e0eb06c6; no error text recorded (no audit_logs.error_message, no is_error=1 tool_results)"}
--- s2_read_file
{"scenario":"s2","status":"fail","detail":"paused: no pending approval row — consecutive-error circuit breaker (or other non-approval pause), sid=dea61476-bd51-4da6-889d-8eaf0335c291, leg=read; no error text recorded (no audit_logs.error_message, no is_error=1 tool_results)"}
--- s3_bash
{"scenario":"s3","status":"fail","detail":"paused: no pending approval row — consecutive-error circuit breaker (or other non-approval pause), sid=322f1746-3722-4443-bc4d-b023bf2dc40d; no error text recorded (no audit_logs.error_message, no is_error=1 tool_results)"}
--- s4_conversation_loop
{"scenario":"s4","status":"fail","detail":"paused: no pending approval row — consecutive-error circuit breaker (or other non-approval pause), sid=96de17af-6b9c-4b28-a0e9-be35f098f5a9; no error text recorded (no audit_logs.error_message, no is_error=1 tool_results)"}
--- s5_containment
{"scenario":"s5","status":"fail","detail":"paused: no pending approval row — consecutive-error circuit breaker (or other non-approval pause), sid=e49233cc-61b5-4d1a-84e9-5d70b72e45c8; no error text recorded (no audit_logs.error_message, no is_error=1 tool_results)"}
--- s6_approve_resume
{"scenario":"s6_approve_resume","status":"fail","detail":"no pending approval row for write, sid=3c6922d9-8c1e-49da-8b6d-f64600a5dd53: []"}
--- s8_restart_durability
{"scenario":"s8_restart_durability","status":"fail","detail":"never caught the session mid-turn (status=paused outstanding=)"}
--- s9_compaction
{"scenario":"s9_compaction","status":"fail","detail":"no upstream base URL captured (set HARNESS_PROVIDER_BASE_URL) — the embeddings stub has nothing to proxy chat to"}
--- s10_mcp_tool_call
{"scenario":"s10_mcp_tool_call","status":"fail","detail":"MCP result/idle not observed: token=SCN-S10-MCP-ECHO status=paused matching_results=0 sid=b58e1321-bfef-4a06-88eb-4a1effa3936c; no error text recorded (no audit_logs.error_message, no is_error=1 tool_results)"}
--- s13_concurrent_sessions
{"scenario":"s13_concurrent_sessions","status":"fail","detail":"not all sessions reached idle: sid=6bc4f7aa-4575-44bb-b366-12dbbd490b28 paused: approval wall (arm --auto-approve to ungate tools) sid=aaf64652-962b-4dd5-b735-517874f2e2ff paused: approval wall (arm --auto-approve to ungate tools) sid=012db9a8-fb72-41e4-ad15-1326a9930b6f paused: approval wall (arm --auto-approve to ungate tools) sid=ad6ecf53-039a-42fa-968b-51d2a96aaf2a paused: approval wall (arm --auto-approve to ungate tools)"}
--- s15_task_completion
{"scenario":"s15_task_completion","status":"fail","detail":"paused: no pending approval row — consecutive-error circuit breaker (or other non-approval pause), sid=60035dcf-55e5-41cf-8d31-fb083e7c2d3a; no error text recorded (no audit_logs.error_message, no is_error=1 tool_results)"}
=== summary ===
s1_write_file=FAIL
s2_read_file=FAIL
s3_bash=FAIL
s4_conversation_loop=FAIL
s5_containment=FAIL
s6_approve_resume=FAIL
s8_restart_durability=FAIL
s9_compaction=FAIL
s10_mcp_tool_call=FAIL
s13_concurrent_sessions=FAIL
s15_task_completion=FAIL
scenarios run: 11
failures: 11
```

## Attribution probe (decisive)

Direct curl to the harness's own provider path, using the same key the runner
resolves (`DEEPSEEK_API_KEY` from `~/.hermes/.env`, 35 chars, key material NOT
reproduced here):

```
$ curl https://api.deepseek.com/v1/chat/completions  (model deepseek-chat, max_tokens 5)
HTTP 402
{"error":{"message":"Insufficient Balance (request_id: 790fc1a6-ecb7-4bd7-a02a-2d91ac20e7ac)","type":"insufficient_balance_error","param":null,"code":"insufficient_balance_error"}}
```

Every LLM call in every scenario therefore fails; the consecutive-error
circuit breaker pauses each session; the runner then reports the pause with
**no error text recorded** (no `audit_logs.error_message`, no
`is_error=1 tool_results`) — the provider's 402 never reaches any surface
this loop can read.

## Interpretation (why no per-scenario rows were filed)

- One probe, one systemic cause: provider billing outage, not 11 product
  regressions. Filing per-scenario bug rows would misattribute environment
  to product.
- Prior scenario fixes were holding in earlier windows: SCN-009 (s1/s2 name
  failures, complete), SCN-010 (s3/s4, complete), SCN-024 (approval wall,
  complete — s13's approval-wall text is the pre-024 shape resurfacing only
  because the provider died mid-run), SCN-025 budgets (complete).
- The uncovered defect filed today is **SCN-CONSENSUS-036**: the runner has
  no provider health preflight and provider-level errors are unattributable
  from the emitted details.

## Environment notes (disclosure)

- A sibling wave staged worker briefs for SCN-033/034 at 09:13 (2 min before
  this run); SCN-035 is in_progress. This tick's commit touches only
  `.coding-hermes/board/tasks.jsonl` and this evidence file — no source tree
  changes, no interference with that wave.
- The harness's DeepSeek PAYG account needs a balance top-up (owner action)
  before any live-scenario run can pass again.
