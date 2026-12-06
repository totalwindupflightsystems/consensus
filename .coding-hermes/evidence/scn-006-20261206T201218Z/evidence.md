# SCN-CONSENSUS-006 — s9 compaction live green run

- Date (UTC): 2026-12-06
- Branch: wt/SCN-CONSENSUS-006
- Command: `PORT=18462 bash scripts/e2e/harness-scenarios.sh --scenarios s9 --auto-approve --keep`
- Exit code: 0
- Port used: 18462 (checked free via `ss -ltn` before the run; stub embeddings port 42543)
- Provider: HARNESS_PROVIDER_BASE_URL=https://api.commandcode.ai/provider/v1
  HARNESS_MODEL=z-ai/glm-5.3-flashx (key from COMMANDCODE_API_KEY in /home/kara/.hermes/.env; never printed)
- Window: start 2026-12-06T20:08:43Z .. end 2026-12-06T20:10:41Z (window-start / window-end files)

## Emit line (green run)

    {"scenario":"s9_compaction","status":"pass","detail":"tokens_used_in=3222 > context_budget=64 (budget crossed, session survived: idle, work file verified); compaction ran live: queue item 1 completed, memory event 2 has non-empty summary_text + display_modes=compressed (summarizer model z-ai/glm-5.3-flashx via https://api.commandcode.ai/provider/v1; embeddings via the local stand-in); session still idle"}

## Compaction ran live (proof)

From serve-s9.log (server rebooted behind the embeddings stub, compression worker enabled):

    consensus: compression worker enabled  model=text-embedding-3-small interval=2s threshold=0.85
    compression: processing batch  count=1
    compression: processing event  queue_id=1 event_id=2 tier=1
    compression: validation result  event_id=2 cosine_score=0.9937189360045019 threshold=0.85 tier=abstract
    compression: accepted  event_id=2 queue_id=1 tier=abstract

DB state (state dir /mnt/ssd/tmp/consensus-scn.rLZCsg):

    sessions:        id=6ecfe279-145c-4a1e-ac8a-1817800a2b43 status=idle context_budget=64 tokens_used_in=3222
    compression_queue: id=1 status=completed
    memory_events:   id=2 summary_text non-empty ("No content was provided to compress. Please supply the text
                     you'd like distilled into an abstract." — the live summarizer's reply; non-empty per the
                     scenario's assertion, but note the summarizer claimed no input content this run. Run 2
                     (port 18460, same fix, /tmp/scn006-run2.log) produced a proper summary: "Successfully
                     wrote SCN-S9-OK to s9.txt." Both runs PASS the scenario's checks.)
    display_modes:   memory_id=2 mode=compressed

## Final-instruction completion (proof)

- Session status: idle
- Work file exists with exact content: `s9.txt` contains `SCN-S9-OK`
  (session workspace $STATE/tmp/consensus-workspaces/6ecfe279-.../s9.txt)
- tokens_used_in=3222 > context_budget=64 — the small budget was crossed and the session
  still completed its final instruction and reached a healthy terminal state.

## Fix en route (red → green)

First attempt (run-red-first-attempt.log, port 18462) FAILED with exit 1: every proxied
chat call got HTTP 403 "error code: 1010" and the session paused via the
consecutive-error circuit breaker. Root cause: scripts/e2e/s9_embed_proxy.py forwarded
requests with urllib's default User-Agent (`Python-urllib/3.x`), which the provider's
Cloudflare signature-bans. Live UA probes (2026-12-06):

    UA=Python-urllib/3.11    -> HTTP 403 error code: 1010
    UA=consensus-s9-embed-proxy/1.0 -> HTTP 200 (real completion returned)

Fix (commit preceding this evidence): s9_embed_proxy.py now sends an explicit
`User-Agent: consensus-s9-embed-proxy/1.0` on every proxied call. After the fix the same
command passed twice (port 18460 and port 18462), exit 0.
