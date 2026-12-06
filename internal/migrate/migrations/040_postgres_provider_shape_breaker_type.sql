-- ============================================================================
-- Conscience — 040_postgres_provider_shape_breaker_type.sql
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
-- Postgres path: drop the auto-named inline CHECK (Postgres names inline
-- CHECKs <table>_<column>_check) and re-add it with the fourth value.
-- The SQLite path is the sibling file 039_sqlite_provider_shape_breaker_type.sql
-- (SQLite has no ALTER TABLE ... DROP CONSTRAINT).
--
-- axiom:trace task=SCN-CONSENSUS-032 impl=internal/migrate/migrations/040_postgres_provider_shape_breaker_type.sql
-- ============================================================================

ALTER TABLE agent_circuit_breakers
    DROP CONSTRAINT IF EXISTS agent_circuit_breakers_breaker_type_check;

ALTER TABLE agent_circuit_breakers
    ADD CONSTRAINT agent_circuit_breakers_breaker_type_check
    CHECK (breaker_type IN ('consecutive_errors', 'iterations', 'budget', 'provider_shape_parse'));

-- ============================================================================
-- END OF MIGRATION
-- ===========================================================================
