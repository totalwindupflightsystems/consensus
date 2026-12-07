-- ============================================================================
-- Conscience — 041_sqlite_iteration_commits_active_pointers_default.sql
-- ============================================================================
-- SCN-CONSENSUS-034: give iteration_commits.active_pointers an explicit
-- schema DEFAULT policy.
--
-- MIGRATION NOTE (the choice the row AC demands): the column gains an
-- explicit DEFAULT '[]' and RETAINS its NOT NULL constraint. The harness's
-- own snapshot writer (WriteIterationSnapshot, internal/harness/audit.go)
-- already supplies active_pointers='[]' on its INSERT, so the empty-array
-- default matches existing semantics exactly: a commit that omits the
-- column now records an empty pointer set instead of failing. The writer
-- side (agent-authored memory_state_change SQL) is deliberately left
-- untouched — the schema default is the fix locus.
--
-- Failing shape (soak attempt8, session 7c9d3579, audit_logs.error_message):
--   INSERT INTO iteration_commits (iteration_id, session_id, llm_response,
--       sql_executed, rows_affected) VALUES (339, ...)
--   -> constraint failed: NOT NULL constraint failed:
--      iteration_commits.active_pointers (1299)
--
-- SQLite cannot ALTER TABLE ... DROP NOT NULL / SET DEFAULT on this path,
-- so the documented table-rebuild procedure is used (same pattern as
-- migrations 031/039): create *_new with the default, copy rows, drop the
-- original, rename, then recreate BOTH indexes exactly as
-- 001_initial_schema.sql declares them
-- (idx_iteration_session, idx_session_iteration). Nothing references
-- iteration_commits (no child tables), and the active_context enhanced view
-- is Postgres-only (stripped by filterForSQLite on SQLite), so no view
-- rebuild is needed. Existing rows are preserved byte-for-byte.
--
-- Postgres path: sibling file
-- 042_postgres_iteration_commits_active_pointers_default.sql (plain
-- ALTER COLUMN ... SET DEFAULT; no rebuild needed there).
--
-- axiom:trace task=SCN-CONSENSUS-034 impl=internal/migrate/migrations/041_sqlite_iteration_commits_active_pointers_default.sql
-- ============================================================================
BEGIN;

CREATE TABLE iteration_commits_new (
    iteration_id      INTEGER PRIMARY KEY,
    session_id        TEXT NOT NULL REFERENCES sessions(id),
    active_pointers   TEXT NOT NULL DEFAULT '[]',
    display_rules     TEXT NOT NULL DEFAULT '{}',
    llm_response      TEXT,
    sql_executed      TEXT,
    rows_affected     INTEGER NOT NULL DEFAULT 0,
    created_at        TEXT NOT NULL DEFAULT (datetime('now'))
);

INSERT INTO iteration_commits_new (iteration_id, session_id, active_pointers, display_rules, llm_response, sql_executed, rows_affected, created_at)
    SELECT iteration_id, session_id, active_pointers, display_rules, llm_response, sql_executed, rows_affected, created_at
    FROM iteration_commits;

DROP TABLE iteration_commits;
ALTER TABLE iteration_commits_new RENAME TO iteration_commits;

CREATE INDEX idx_iteration_session ON iteration_commits(session_id, iteration_id DESC);
CREATE UNIQUE INDEX idx_session_iteration ON iteration_commits(session_id, iteration_id);

COMMIT;

-- ============================================================================
-- END OF MIGRATION
-- ===========================================================================
