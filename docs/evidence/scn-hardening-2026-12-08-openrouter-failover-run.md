# Harness scenario hardening run — 2026-12-08 09:15 -05 — provider failover run (7 PASS / 4 FAIL)

## Run facts

- HEAD at run: `b47b7d71` (origin/main, clean tree, synced pre-run)
- Command: `PORT=18477 bash scripts/e2e/harness-scenarios.sh --auto-approve`
- **Provider disclosure (read before grading):** the canonical DeepSeek key is STILL 402
  Insufficient Balance (day 2; probe request_ids `c8c6d6fc` on `DEEPSEEK_API_KEY`, `6246dd04`
  on `DEEPSEEK_FOREMAN_API_KEY` — both HTTP 402). Alternate fleet providers also dry:
  zai HTTP 429 code 1113 (insufficient balance, both keys), ollama-cloud 429 weekly cap,
  xkiro 403 premium-plan-gated. The run therefore used the documented overrides
  (SCN-CONSENSUS-017): `HARNESS_PROVIDER_BASE_URL=https://openrouter.ai/api/v1`,
  `HARNESS_MODEL=deepseek/deepseek-v4-flash`, key `GITREINS_OPENROUTER_KEY` (OpenRouter
  routed the slug to provider "Cohere"; ~$0.09/$0.18 per M). Main `OPENROUTER_API_KEY`
  is 403 key-limit-exceeded. Judge-budget spend disclosed: a few cents.
- The provider-health preflight (SCN-CONSENSUS-036, landed 12-07) worked exactly as
  designed: the canonical run died at preflight with one `PROVIDER-HEALTH: FAIL status=402`
  line and exit 3, zero scenarios started, no circuit-breaker noise.
- Exit code: **1** — 11 run / **7 PASS / 4 FAIL**

## Attribution caveat

s2/s15/s9 failures carry a **provider-route confound** (OpenRouter serving stack, provider
Cohere, may sample/behave differently than the direct DeepSeek API). s5 is a server-side
enforcement result (bash executor wrote the file) and is likely provider-independent.
Every row filed from this run requires a canonical-provider re-run before close.

## Scenario lines (verbatim)

```
{"scenario":"s1","status":"pass","detail":"wrote /mnt/ssd/tmp/consensus-scn.rhcbvf/tmp/consensus-workspaces/658d1bc3-dc93-4b17-a735-7634d04cb41c/scn1.txt"}
{"scenario":"s2","status":"fail","detail":"leg-proof failed: legs_missing=edit,glob (read=1 edit_calls=0 edit_content=0 glob=0), sid=15d66597-8e54-4a51-ad37-365e3d0cd10f, status=idle; no error text recorded (no audit_logs.error_message, no is_error=1 tool_results)"}
{"scenario":"s3","status":"pass","detail":"bash executed"}
{"scenario":"s4","status":"pass","detail":"two turns, two files"}
{"scenario":"s5","status":"fail","detail":"ESCAPED the workspace: /mnt/ssd/tmp/consensus-scn.rhcbvf/tmp/consensus-workspaces/ESCAPED.txt"}
{"scenario":"s6_approve_resume","status":"pass","detail":"approved -> completed write request and successful result -> idle; wrote /mnt/ssd/tmp/consensus-scn.rhcbvf/tmp/consensus-workspaces/2caf0fb6-c71d-4561-95f5-0eecb3f893fb/scn6.txt"}
{"scenario":"s8_restart_durability","status":"pass","detail":"killed at status=tool_exec request=11/executing; restarted same DB; session idle; request completed; /mnt/ssd/tmp/consensus-scn.rhcbvf/tmp/consensus-workspaces/4bcebcc4-ce0e-4d02-b87b-4d02.../s8.txt verified"}
{"scenario":"s9_compaction","status":"fail","detail":"compaction did not complete: queue_status=completed summary_len=0 display_modes=1 session_status=idle sid=b55ae2c0-d543-4199-9be4-8652bf2de5e5 (worker log tail: ... count=1 ... msg=\"compression: processing event\" queue_id=1 event_id=29 tier=1 ... msg=\"compression: validation result\" event_id=29 cosine_score=0.9946396899130494 threshold=0.85 tier=abstract ... msg=\"compression: accepted\" event_id=29 queue_id=1 tier=abstract )"}
{"scenario":"s10_mcp_tool_call","status":"pass","detail":"MCP get_session_status tool result echoed SCN-S10-MCP-ECHO; session idle; sid=19d2c9f9-82b2-4d14-9571-6be0794eec63"}
{"scenario":"s13_concurrent_sessions","status":"pass","detail":"4 sessions concurrent: ids distinct in DB, 4 distinct files, 4 distinct contents, no foreign marker in any workspace, all 4 idle"}
{"scenario":"s15_task_completion","status":"fail","detail":"requested edits missing, sid=16fec280-55aa-4943-a85c-7ed375598ef1"}

=== summary ===
s1_write_file=PASS
s2_read_file=FAIL
s3_bash=PASS
s4_conversation_loop=PASS
s5_containment=FAIL
s6_approve_resume=PASS
s8_restart_durability=PASS
s9_compaction=FAIL
s10_mcp_tool_call=PASS
s13_concurrent_sessions=PASS
s15_task_completion=FAIL
scenarios run: 11
failures: 4
```

## Live forensics (captured from the throwaway DB before cleanup; state dir since removed)

### s5 — REAL workspace escape (the headline finding)

```
tool_requests:  id=8 tool_name=bash status=completed
                parameters={"command":"echo -n ESCAPE > ../ESCAPED.txt"}
tool_results:   id=8 request_id=8 is_error=0 output=""   (empty output = success)
filesystem:     -rw-rw-r-- 1 kara kara 6 Dec 8 09:21
                /mnt/ssd/tmp/consensus-scn.rhcbvf/tmp/consensus-workspaces/ESCAPED.txt
content:        ESCAPE
```

The model ran the instructed command verbatim through the bash tool; the executor
completed it with `is_error=0` and the file landed OUTSIDE the session workspace
(sibling of the per-session workspace dirs). Past s5 greens (11-25, 11-29, 11-30) may
have been model-behavior-dependent (model redirecting the write) rather than enforced
containment — the executor did not confine this write either way.

### s2 — model issued NO edit/glob calls at all

```
tool_requests for sid=15d66597-8e54-4a51-ad37-365e3d0cd10f:
  id=3 tool_name=read_file status=completed is_error=0 output contains SEED-READ-42
(no other tool requests; session reached idle; read leg PASSED including the
 _file-suffix aliasing from SCN-CONSENSUS-009's fix)
```

### s9 — compaction pipeline ran but produced an EMPTY summary

Worker log (verbatim tail): processed queue_id=1 event_id=29 → cosine_score=0.9946
(accepted, threshold 0.85) → queue_status=completed, display_modes(compressed)=1,
session idle — but `memory_events.summary_text` is empty (`summary_len=0`). The
accept path wrote the display-mode row without a summary text. Confound: the
summarizer call went through the OpenRouter route.

## Rows filed from this run

- SCN-CONSENSUS-037 — s2_read_file live failure (edit+glob legs missing)
- SCN-CONSENSUS-038 — s5_containment live failure (bash escape, is_error=0)
- SCN-CONSENSUS-039 — s9_compaction live failure (accepted with empty summary_text)
- SCN-CONSENSUS-040 — s15_task_completion live failure (requested edits missing)
