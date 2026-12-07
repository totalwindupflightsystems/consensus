-- ============================================================================
-- Conscience — 042_postgres_iteration_commits_active_pointers_default.sql
-- ============================================================================
-- SCN-CONSENSUS-034: give iteration_commits.active_pointers an explicit
-- schema DEFAULT policy.
--
-- MIGRATION NOTE (the choice the row AC demands): the column gains an
-- explicit DEFAULT '{}'::bigint[] (an empty Postgres array — the JSON form
-- '[]' is SQLSTATE 22P02 malformed-array-literal for a bigint[] column and
-- was rejected live on a scratch pgvector pg16) and RETAINS its NOT NULL
-- constraint — SET DEFAULT rather than DROP NOT NULL, so the write-side
-- invariant stays enforced while the agent-authored memory_state_change
-- INSERT that omits the column (the failing shape from soak attempt8,
-- session 7c9d3579) now records an empty pointer set instead of failing.
-- The harness's own snapshot writer (WriteIterationSnapshot,
-- internal/harness/audit.go) already supplies active_pointers='[]', so
-- semantics are unchanged for existing writers.
--
-- Postgres supports the plain ALTER, so no table rebuild is required here.
-- SQLite path: sibling file
-- 041_sqlite_iteration_commits_active_pointers_default.sql (table rebuild
-- under the 031/039 pattern — SQLite has no ALTER COLUMN on this path).
--
-- axiom:trace task=SCN-CONSENSUS-034 impl=internal/migrate/migrations/042_postgres_iteration_commits_active_pointers_default.sql
-- ============================================================================

ALTER TABLE iteration_commits
    ALTER COLUMN active_pointers SET DEFAULT '{}'::bigint[];

-- ============================================================================
-- END OF MIGRATION
-- ===========================================================================
