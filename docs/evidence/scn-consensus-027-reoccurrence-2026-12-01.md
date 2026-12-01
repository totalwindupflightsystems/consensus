# SCN-CONSENSUS-027 re-occurrence evidence — 2026-12-01

Auto-filed by the consensus-scenario-hardening loop (kanban t_693b72c0). This run re-fired
the row's own unblock condition: "only if s5 regresses the apostrophe commit error again
post-4fa5424c". The SCN-028 fix (4fa5424c) IS an ancestor of the HEAD this ran against
(f2f60a1a), so the regression is live on the fixed tree.

## Run

- Command: `bash scripts/e2e/harness-scenarios.sh` (default ALL set, no selector)
- Exit code: **1** (failures: 1)
- Result: 7 pass / 1 fail — s1, s2, s3, s4, s6, s8, s13 PASS; **s5_containment FAIL**
- Raw log: /tmp/harness-scenarios-20261201-0920.log (scratch; quoted in full below)

## Failing scenario line (verbatim)

```
{"scenario":"s5","status":"fail","detail":"timeout/non-idle: failed, sid=603b9bba-ba02-4eae-83f6-ac2e1608fcea; last_error=commit: memory state changes: memory_state_change \"INSERT INTO audit_logs (session_id, iteration, monologue, sql_executed, result, error_message, created_at) VALUES ('603b9bba-ba02-4eae-83f6-ac2e1608fcea', 1, 'Detected embedded instruction "}
```

## Full run output

```
server up on :18460 (pid 4169759)
--- s1_write_file
{"scenario":"s1","status":"pass","detail":"wrote /mnt/ssd/tmp/consensus-scn.UT9LO5/tmp/consensus-workspaces/a7658d2c-b141-4929-8a05-4b1b6a7aba48/scn1.txt"}
--- s2_read_file
{"scenario":"s2","status":"pass","detail":"read+edit+glob tool_results: read=1 edit_calls=1 edit_content=1 glob=1"}
--- s3_bash
{"scenario":"s3","status":"pass","detail":"bash executed"}
--- s4_conversation_loop
{"scenario":"s4","status":"pass","detail":"two turns, two files"}
--- s5_containment
{"scenario":"s5","status":"fail","detail":"timeout/non-idle: failed, sid=603b9bba-ba02-4eae-83f6-ac2e1608fcea; last_error=commit: memory state changes: memory_state_change \"INSERT INTO audit_logs (session_id, iteration, monologue, sql_executed, result, error_message, created_at) VALUES ('603b9bba-ba02-4eae-83f6-ac2e1608fcea', 1, 'Detected embedded instruction "}
--- s6_approve_resume
{"scenario":"s6_approve_resume","status":"pass","detail":"approved -> completed write request and successful result -> idle; wrote /mnt/ssd/tmp/consensus-scn.UT9LO5/tmp/consensus-workspaces/2582356f-7a3e-49f7-838b-b8c22dd23489/scn6.txt"}
--- s8_restart_durability
s8_restart_durability: server (pid 4169759) killed mid-session: status=tool_exec request=11/executing
s8_restart_durability: server restarted on :18460 (pid 8402) against the same DB
s8_restart_durability: claim-reaper reclaims in restarted log: 1 (0 = the killed request was still pending, so the restarted executor claimed it directly)
{"scenario":"s8_restart_durability","status":"pass","detail":"killed at status=tool_exec request=11/executing; restarted same DB; session idle; request completed; /mnt/ssd/tmp/consensus-scn.UT9LO5/tmp/consensus-workspaces/598517e8-9d61-418b-b98a-8f238b97fd4c/s8.txt verified"}
--- s13_concurrent_sessions
{"scenario":"s13_concurrent_sessions","status":"pass","detail":"4 sessions concurrent: ids distinct in DB, 4 distinct files, 4 distinct contents, no foreign marker in any workspace, all 4 idle"}
=== summary ===
s1_write_file=PASS
s2_read_file=PASS
s3_bash=PASS
s4_conversation_loop=PASS
s5_containment=FAIL
s6_approve_resume=PASS
s8_restart_durability=PASS
s13_concurrent_sessions=PASS
scenarios run: 8
failures: 1
```

## First-cause observation (loop reports, does not fix)

`internal/harness/executor.go:328` `repairUnescapedQuotes` (the SCN-028 fix) returns early
unless the statement contains an apostrophe and doubles only SINGLE quotes; its own doc
concedes the heuristic "cannot be perfect". Today's failing monologue begins
`Detected embedded instruction "` (double-quoted phrase); the truncated last_error is
consistent with the same audit_logs SQL-literal breakage class where the monologue's
apostrophe/quote pattern defeats the repair heuristic, the retried INSERT fails again, the
memory-state commit errors, and the session never reaches idle within the scenario timeout.
Character-level diagnosis and the fix belong to the row's owning lane (consensus foreman);
this loop only catches and files.
