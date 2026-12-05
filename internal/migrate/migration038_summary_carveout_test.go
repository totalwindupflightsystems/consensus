package migrate

import (
	"context"
	"testing"
)

// ============================================================================
// Regression: migration 038 — compression summary_text carve-out (SCN-CONSENSUS-006)
// ============================================================================

// TestAutoMigrate_SummaryTextCarveoutOnAppendOnlyLedger proves the column-
// scoped append-only trigger installed by migration 038: the compression
// worker's accept path (UPDATE memory_events SET summary_text) is allowed,
// while every other column stays append-only. Migration 017's blanket trigger
// rejected ALL updates, so compaction could never complete on SQLite: the
// worker computed the summary, passed the cosine gate, then died on
// "memory_events is append-only: UPDATE is not permitted" (found live by the
// s9 compaction e2e scenario, 2026-12-05). The Postgres side has the
// equivalent carve-out by role since migration 001 (GRANT UPDATE
// summary_text ON memory_events TO compression_worker).
func TestAutoMigrate_SummaryTextCarveoutOnAppendOnlyLedger(t *testing.T) {
	ctx := context.Background()
	database, cleanup := setupTestDB(t)
	defer cleanup()

	runner := New(database)
	if _, err := runner.AutoMigrate(ctx); err != nil {
		t.Fatalf("AutoMigrate failed: %v", err)
	}

	if err := database.Exec(ctx,
		`INSERT INTO sessions (id, agent_name, model_id, status) VALUES ('sess-s9', 't', 'm', 'idle')`); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if err := database.Exec(ctx,
		`INSERT INTO memory_events (type, content, session_id, iteration_created) VALUES ('text_block', 'SCN-S9-LEDGER', 'sess-s9', 1)`); err != nil {
		t.Fatalf("seed memory event: %v", err)
	}

	// ALLOWED: summary_text-only update — the compression worker's accept path.
	if err := database.Exec(ctx,
		`UPDATE memory_events SET summary_text = 'compressed summary' WHERE session_id = 'sess-s9'`); err != nil {
		t.Fatalf("summary_text-only UPDATE must be allowed by the migration 038 carve-out: %v", err)
	}

	// REJECTED: content stays immutable.
	if err := database.Exec(ctx,
		`UPDATE memory_events SET content = 'HACKED' WHERE session_id = 'sess-s9'`); err == nil {
		t.Error("content UPDATE must still be rejected by the append-only trigger")
	}

	// REJECTED: a summary_text update riding along with a protected-column
	// change must not sneak the protected change through.
	if err := database.Exec(ctx,
		`UPDATE memory_events SET summary_text = 'sneaky', content = 'HACKED' WHERE session_id = 'sess-s9'`); err == nil {
		t.Error("mixed summary_text+content UPDATE must be rejected by the append-only trigger")
	}

	// REJECTED: the primary key stays immutable too (judge reproduction:
	// UPDATE memory_events SET id=2 WHERE id=1 must not be accepted).
	if err := database.Exec(ctx,
		`UPDATE memory_events SET id = id + 1000 WHERE session_id = 'sess-s9'`); err == nil {
		t.Error("id UPDATE must be rejected by the append-only trigger (primary key is append-only)")
	}

	// REJECTED: DELETE stays append-only.
	if err := database.Exec(ctx,
		`DELETE FROM memory_events WHERE session_id = 'sess-s9'`); err == nil {
		t.Error("DELETE must still be rejected by the append-only trigger")
	}
}
