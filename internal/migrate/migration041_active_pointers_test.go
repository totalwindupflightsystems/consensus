// Package migrate: SCN-CONSENSUS-034 — migration 041/042 give
// iteration_commits.active_pointers an explicit DEFAULT '[]' policy (NOT NULL
// retained). The failing shape is the agent-authored memory_state_change
// commit SQL observed in soak attempt8 (session 7c9d3579):
//
//	INSERT INTO iteration_commits (iteration_id, session_id, llm_response,
//	    sql_executed, rows_affected) VALUES (339, ...)
//	-> constraint failed: NOT NULL constraint failed:
//	   iteration_commits.active_pointers (1299)
//
// The harness's own WriteIterationSnapshot (internal/harness/audit.go)
// already supplies active_pointers='[]'; the schema default is the fix locus,
// not the writer. These tests run the REAL ladder on a scratch SQLite DB,
// both as an upgrade from a 040-state DB (existing rows must keep loading)
// and as a fresh 001..041 apply.
package migrate

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/wojons/consensus/internal/db"
	"github.com/wojons/consensus/internal/db/driver"
)

// failingShapeInsertSQL mirrors the exact failing statement shape from the
// soak audit_logs error_message: active_pointers (and display_rules) are
// OMITTED from the column list.
func failingShapeInsertSQL(iterationID int, sessionID string) string {
	return fmt.Sprintf(
		`INSERT INTO iteration_commits (iteration_id, session_id, llm_response, sql_executed, rows_affected) VALUES (%d, '%s', '{"internal_monologue":"iter %d","memory_state_changes":[]}', '["INSERT INTO memory_events VALUES (1)"]', 1)`,
		iterationID, sessionID, iterationID)
}

// TestSqliteMigration041_ActivePointersDefault_UpgradeFrom040 walks the
// upgrade: 040-state DB → RED (failing shape rejected) → apply 041 → GREEN
// (same shape succeeds, defaulting to '[]') while pre-existing rows survive
// the table rebuild byte-for-byte.
func TestSqliteMigration041_ActivePointersDefault_UpgradeFrom040(t *testing.T) {
	ctx := context.Background()
	database, cleanup := setupTestDB(t)
	defer cleanup()

	// --- 040 state: apply the pre-fix embedded set only (001..040). ---
	runner := New(database)
	if err := runner.Bootstrap(ctx); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	if err := runner.LoadMigrations(); err != nil {
		t.Fatalf("LoadMigrations failed: %v", err)
	}
	var pre041 []Migration
	for _, m := range runner.migrations {
		if m.Version <= 40 {
			pre041 = append(pre041, m)
		}
	}
	runner.migrations = pre041
	if _, err := runner.Up(ctx); err != nil {
		t.Fatalf("Up (001..040) failed: %v", err)
	}

	if err := database.Exec(ctx,
		`INSERT INTO sessions (id, agent_name, model_id, status) VALUES ('sess-scn-034', 't', 'm', 'idle')`); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	// A pre-041 commit row written the schema-correct way (column supplied) —
	// this row must survive the rebuild.
	if err := database.Exec(ctx,
		`INSERT INTO iteration_commits (iteration_id, session_id, active_pointers, display_rules, llm_response, sql_executed, rows_affected) VALUES (1, 'sess-scn-034', '[7]', '{}', '{"thought":"legacy"}', '["SELECT 1"]', 1)`); err != nil {
		t.Fatalf("seed legacy iteration commit: %v", err)
	}

	// --- RED: the exact failing shape must be rejected on the 040 schema. ---
	redErr := database.Exec(ctx, failingShapeInsertSQL(339, "sess-scn-034"))
	if redErr == nil {
		t.Fatal("pre-041: failing-shape INSERT unexpectedly succeeded on the 040 schema")
	}
	if !strings.Contains(redErr.Error(), "NOT NULL constraint failed: iteration_commits.active_pointers") {
		t.Fatalf("pre-041: expected the soak's NOT NULL constraint error, got: %v", redErr)
	}

	// --- Apply 041 (the full embedded set now includes it). ---
	if err := runner.LoadMigrations(); err != nil {
		t.Fatalf("LoadMigrations (post-041) failed: %v", err)
	}
	applied, err := runner.Up(ctx)
	if err != nil {
		t.Fatalf("Up (041) failed: %v", err)
	}
	applied041 := false
	for _, fn := range applied {
		if strings.Contains(fn, "iteration_commits_active_pointers_default") {
			applied041 = true
		}
	}
	if !applied041 {
		t.Fatalf("expected the 041 iteration_commits migration to apply, applied=%v", applied)
	}

	// --- Existing rows keep loading: the legacy commit survives verbatim. ---
	rows, err := database.Query(ctx,
		`SELECT iteration_id, active_pointers, display_rules, llm_response, sql_executed, rows_affected FROM iteration_commits WHERE session_id = 'sess-scn-034' AND iteration_id = 1`)
	if err != nil {
		t.Fatalf("query legacy row: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("legacy iteration_commits rows = %d, want exactly 1 (existing DB rows must keep loading)", len(rows))
	}
	if got := toString(rows[0]["active_pointers"]); got != "[7]" {
		t.Errorf("legacy active_pointers = %q, want [7] (rebuild must preserve data)", got)
	}

	// --- GREEN: the exact failing shape now succeeds, defaulting to '[]'. ---
	if err := database.Exec(ctx, failingShapeInsertSQL(340, "sess-scn-034")); err != nil {
		t.Fatalf("post-041: failing-shape INSERT must succeed via the schema default: %v", err)
	}
	greenRows, err := database.Query(ctx,
		`SELECT active_pointers FROM iteration_commits WHERE session_id = 'sess-scn-034' AND iteration_id = 340`)
	if err != nil {
		t.Fatalf("query defaulted row: %v", err)
	}
	if len(greenRows) != 1 {
		t.Fatalf("defaulted rows = %d, want exactly 1", len(greenRows))
	}
	if got := toString(greenRows[0]["active_pointers"]); got != "[]" {
		t.Errorf("defaulted active_pointers = %q, want [] (explicit schema default)", got)
	}
}

// TestSqliteMigration041_FreshLadder asserts a fresh 001..041 apply lands the
// default, keeps both 001 indexes, leaves no rebuild residue, and accepts the
// failing shape from a clean DB.
func TestSqliteMigration041_FreshLadder(t *testing.T) {
	ctx := context.Background()
	database, cleanup := setupTestDB(t)
	defer cleanup()

	runner := New(database)
	if _, err := runner.AutoMigrate(ctx); err != nil {
		t.Fatalf("AutoMigrate failed: %v", err)
	}

	if err := database.Exec(ctx,
		`INSERT INTO sessions (id, agent_name, model_id, status) VALUES ('sess-scn-034-fresh', 't', 'm', 'idle')`); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if err := database.Exec(ctx, failingShapeInsertSQL(339, "sess-scn-034-fresh")); err != nil {
		t.Fatalf("failing-shape INSERT must succeed on a fresh migrated DB: %v", err)
	}

	rows, err := database.Query(ctx,
		`SELECT active_pointers FROM iteration_commits WHERE session_id = 'sess-scn-034-fresh' AND iteration_id = 339`)
	if err != nil {
		t.Fatalf("query iteration commit: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("iteration_commits rows = %d, want exactly 1", len(rows))
	}
	if got := toString(rows[0]["active_pointers"]); got != "[]" {
		t.Errorf("active_pointers = %q, want []", got)
	}

	// Both 001 indexes must exist on the rebuilt table.
	idxRows, err := database.Query(ctx,
		`SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = 'iteration_commits'`)
	if err != nil {
		t.Fatalf("query sqlite_master indexes: %v", err)
	}
	have := map[string]bool{}
	for _, row := range idxRows {
		if n, ok := row["name"].(string); ok {
			have[n] = true
		}
	}
	for _, want := range []string{"idx_iteration_session", "idx_session_iteration"} {
		if !have[want] {
			t.Errorf("index %s MISSING from rebuilt iteration_commits", want)
		}
	}

	// No rebuild residue.
	leftover, err := database.Query(ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'iteration_commits_new'`)
	if err != nil {
		t.Fatalf("query sqlite_master residue: %v", err)
	}
	if len(leftover) != 0 {
		t.Errorf("iteration_commits_new still exists — rebuild residue must be dropped")
	}

	// The rebuilt DDL carries the explicit default (the migration note's choice).
	ddlRows, err := database.Query(ctx,
		`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'iteration_commits'`)
	if err != nil || len(ddlRows) == 0 {
		t.Fatalf("query iteration_commits DDL: %v (rows=%d)", err, len(ddlRows))
	}
	ddl, _ := ddlRows[0]["sql"].(string)
	if !strings.Contains(ddl, "DEFAULT '[]'") {
		t.Errorf("rebuilt DDL lacks the explicit DEFAULT '[]' on active_pointers:\n%s", ddl)
	}
	if !strings.Contains(ddl, "NOT NULL") {
		t.Errorf("rebuilt DDL must retain NOT NULL on active_pointers:\n%s", ddl)
	}
}

// TestPostgresMigration042_ActivePointersDefault drives the same failing
// shape against a real Postgres once migration 042 applied. Gated by
// CONSENSUS_TEST_POSTGRES_URL (skips gracefully when unset), mirroring
// postgres_test.go.
func TestPostgresMigration042_ActivePointersDefault(t *testing.T) {
	pgURL := os.Getenv("CONSENSUS_TEST_POSTGRES_URL")
	if pgURL == "" {
		t.Skip("CONSENSUS_TEST_POSTGRES_URL not set; skipping Postgres integration test")
	}

	ctx := context.Background()
	database, err := driver.Open(ctx, db.Config{URL: pgURL})
	if err != nil {
		t.Fatalf("failed to connect to Postgres: %v", err)
	}
	defer func() { _ = database.Close() }()

	runner := New(database)
	if _, err := runner.AutoMigrate(ctx); err != nil {
		t.Fatalf("AutoMigrate failed: %v", err)
	}

	// A valid UUID literal: sessions.id is a UUID column on Postgres.
	const sess = "0197cd11-33aa-7334-9eee-000000000339"
	defer func() {
		_ = database.Exec(ctx, `DELETE FROM iteration_commits WHERE session_id = $1`, sess)
		_ = database.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, sess)
	}()
	_ = database.Exec(ctx, `DELETE FROM iteration_commits WHERE session_id = $1`, sess)
	_ = database.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, sess)

	// model_id must satisfy fk_sessions_model -> model_registry(model_id).
	if err := database.Exec(ctx,
		`INSERT INTO model_registry (model_id, tier, max_context, cost_per_m_in, cost_per_m_out, enabled)
		 VALUES ('sess-scn-034-m', 1, 8192, 0.0, 0.0, true)
		 ON CONFLICT (model_id) DO NOTHING`); err != nil {
		t.Fatalf("seed model_registry: %v", err)
	}
	if err := database.Exec(ctx,
		`INSERT INTO sessions (id, agent_name, model_id, status) VALUES ($1, 't', 'sess-scn-034-m', 'idle')`, sess); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	// On PG the explicit-id INSERT mirrors the failing shape (column list
	// omitting active_pointers); values are dialect-bound: text[] literal
	// for sql_executed on Postgres (the JSON form is 22P02 there).
	if err := database.Exec(ctx,
		`INSERT INTO iteration_commits (iteration_id, session_id, llm_response, sql_executed, rows_affected) VALUES (339, $1, '{"thought":"ok"}', '{"SELECT 1"}', 1)`, sess); err != nil {
		t.Fatalf("failing-shape INSERT must succeed after migration 042: %v", err)
	}
	rows, err := database.Query(ctx,
		`SELECT active_pointers::text AS ap FROM iteration_commits WHERE session_id = $1 AND iteration_id = 339`, sess)
	if err != nil {
		t.Fatalf("query iteration commit: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("iteration_commits rows = %d, want exactly 1", len(rows))
	}
	// On Postgres an empty bigint[] renders as '{}' in ::text (the JSON
	// '[]' spelling is SQLite's); this leg only runs with pgURL set.
	if got := toString(rows[0]["ap"]); got != "{}" {
		t.Errorf("active_pointers = %q, want {} (migration 042 SET DEFAULT)", got)
	}
}
