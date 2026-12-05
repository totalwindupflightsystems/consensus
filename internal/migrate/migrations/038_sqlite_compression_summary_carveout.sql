-- 038_compression_summary_carveout_sqlite.sql
-- Replace migration 017's blanket memory_events UPDATE trigger with a
-- column-scoped one: every column EXCEPT summary_text stays immutable
-- (the SPEC-002 §2.1/§2.4 append-only ledger invariant), while a
-- summary_text-only UPDATE — and only that — is allowed through.
--
-- Why: the compression worker's accept path (internal/compression
-- acceptSummary) writes memory_events.summary_text — the exact carve-out the
-- Postgres side grants by role (migration 001 §GRANTs: UPDATE summary_text ON
-- memory_events TO compression_worker). Migration 017's blanket SQLite
-- trigger blocked that write, so on SQLite deployments compaction could NEVER
-- complete: the worker fetched the event, called the summarizer, passed the
-- cosine gate, then died on "memory_events is append-only: UPDATE is not
-- permitted". Found live by the s9 compaction e2e scenario
-- (SCN-CONSENSUS-006, 2026-12-05).
--
-- Same-name REPLACE keeps the migration-017 trigger names intact, so the
-- startup repair path (repairAppendOnlyTriggers re-applies 017 only when a
-- trigger is MISSING) never resurrects the blanket version.
-- Single-line body to avoid semicolon splitting in the migration runner
-- (same convention as 017). SQLite only — Postgres enforcement stays in 018.
DROP TRIGGER IF EXISTS trg_memory_events_append_only_update;
CREATE TRIGGER trg_memory_events_append_only_update
BEFORE UPDATE ON memory_events
FOR EACH ROW
WHEN OLD.type IS NOT NEW.type
  OR OLD.content IS NOT NEW.content
  OR OLD.session_id IS NOT NEW.session_id
  OR OLD.iteration_created IS NOT NEW.iteration_created
  OR OLD.created_at IS NOT NEW.created_at
  OR OLD.linked_memory_pages IS NOT NEW.linked_memory_pages
  OR OLD.embedding IS NOT NEW.embedding
  OR OLD.id IS NOT NEW.id
BEGIN SELECT RAISE(ABORT, 'memory_events is append-only: UPDATE is not permitted (only summary_text may change — compression carve-out, migration 038)'); END;
