-- ============================================================================
-- Conscience — 039_sqlite_provider_shape_breaker_type.sql
-- ============================================================================
-- SCN-CONSENSUS-032: widen agent_circuit_breakers.breaker_type CHECK with
-- 'provider_shape_parse'.
--
-- The bounded provider-shape parse escalation (SCN-CONSENSUS-032) persists a
-- dedicated breaker counter via CheckCircuitBreaker; migration 003's inline
-- CHECK only allows ('consecutive_errors','iterations','budget'), so every
-- upsert fails with `CHECK constraint failed: breaker_type IN (...) (275)`
-- and the counter silently stays at 0 — the escalation would never trip.
--
-- SQLite has no ALTER TABLE ... DROP CONSTRAINT, so the standard table-rebuild
-- procedure is used (same pattern as migration 031): create *_new, copy rows,
-- drop original, rename. agent_circuit_breakers has no child tables (nothing
-- references it), so no child rebuild is needed. The four breaker types are
-- what the Go code writes across circuit.go (BreakerConsecutiveErrors,
-- BreakerIterations, BreakerBudget, BreakerProviderShape).
--
-- axiom:trace task=SCN-CONSENSUS-032 impl=internal/migrate/migrations/039_sqlite_provider_shape_breaker_type.sql
-- ============================================================================
BEGIN;

CREATE TABLE agent_circuit_breakers_new (
    session_id   TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    breaker_type TEXT NOT NULL CHECK (breaker_type IN ('consecutive_errors', 'iterations', 'budget', 'provider_shape_parse')),
    threshold    INTEGER NOT NULL DEFAULT 5,
    current_count INTEGER NOT NULL DEFAULT 0,
    tripped_at   TIMESTAMP,
    reset_at     TIMESTAMP,
    PRIMARY KEY (session_id, breaker_type)
);

INSERT INTO agent_circuit_breakers_new (session_id, breaker_type, threshold, current_count, tripped_at, reset_at)
    SELECT session_id, breaker_type, threshold, current_count, tripped_at, reset_at
    FROM agent_circuit_breakers;

DROP TABLE agent_circuit_breakers;
ALTER TABLE agent_circuit_breakers_new RENAME TO agent_circuit_breakers;

COMMIT;

-- ============================================================================
-- END OF MIGRATION
-- ===========================================================================
