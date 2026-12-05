package compression

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/wojons/consensus/internal/db"
	"github.com/wojons/consensus/internal/db/driver"
)

// fetchMemoryEventSQLiteSchema is the minimal memory_events DDL needed to run
// fetchMemoryEvent against a real SQLite file (the mockDB unit tests bypass
// SQL parsing entirely).
const fetchMemoryEventSQLiteSchema = `
CREATE TABLE memory_events (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    type              TEXT NOT NULL,
    content           TEXT NOT NULL,
    summary_text      TEXT,
    session_id        TEXT NOT NULL,
    iteration_created INTEGER NOT NULL
);
`

// TestFetchMemoryEventSQLite exercises fetchMemoryEvent against a REAL SQLite
// database. The mockDB-based unit tests never parse SQL, which is how the
// Postgres-only `session_id::TEXT` cast survived here: SQLite rejects the `::`
// token ("unrecognized token: \":\""), so EVERY fetch failed on SQLite
// deployments and the compression worker could never process an event — found
// live by the s9 compaction e2e scenario (SCN-CONSENSUS-006). The fix uses
// standard CAST(... AS TEXT), valid on both backends.
func TestFetchMemoryEventSQLite(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "consensus-fetch-memory-*.db")
	if err != nil {
		t.Fatalf("create temp db: %v", err)
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer func() { _ = os.Remove(tmpPath) }()

	ctx := context.Background()
	conn, err := driver.Open(ctx, db.Config{URL: "sqlite://" + tmpPath})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = conn.Close() }()

	for _, stmt := range strings.Split(fetchMemoryEventSQLiteSchema, ";") {
		trimmed := strings.TrimSpace(stmt)
		if trimmed == "" {
			continue
		}
		if err := conn.Exec(ctx, trimmed); err != nil {
			t.Fatalf("apply schema (%s): %v", trimmed, err)
		}
	}

	const sessionID = "70f23444-413d-429e-b7a0-e3886744b7df"
	if err := conn.Exec(ctx,
		`INSERT INTO memory_events (type, content, session_id, iteration_created) VALUES ('text_block', 'SCN-S9-FETCH-CONTENT', $1, 0)`,
		sessionID); err != nil {
		t.Fatalf("seed memory_events: %v", err)
	}

	w := NewWorker(conn, nil, nil, DefaultWorkerConfig())
	me, err := w.fetchMemoryEvent(ctx, 1)
	if err != nil {
		t.Fatalf("fetchMemoryEvent failed on SQLite: %v", err)
	}
	if me == nil {
		t.Fatal("fetchMemoryEvent returned nil event without error")
	}
	if me.ID != 1 {
		t.Errorf("ID = %d, want 1", me.ID)
	}
	if me.Content != "SCN-S9-FETCH-CONTENT" {
		t.Errorf("Content = %q, want %q", me.Content, "SCN-S9-FETCH-CONTENT")
	}
	if me.SessionID != sessionID {
		t.Errorf("SessionID = %q, want %q", me.SessionID, sessionID)
	}
}

// TestFetchMemoryEventSQLiteMissingRow pins the not-found arm on the same real
// backend: a missing row is an error naming the event id, never a nil event.
func TestFetchMemoryEventSQLiteMissingRow(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "consensus-fetch-memory-missing-*.db")
	if err != nil {
		t.Fatalf("create temp db: %v", err)
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer func() { _ = os.Remove(tmpPath) }()

	ctx := context.Background()
	conn, err := driver.Open(ctx, db.Config{URL: "sqlite://" + tmpPath})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = conn.Close() }()

	for _, stmt := range strings.Split(fetchMemoryEventSQLiteSchema, ";") {
		trimmed := strings.TrimSpace(stmt)
		if trimmed == "" {
			continue
		}
		if err := conn.Exec(ctx, trimmed); err != nil {
			t.Fatalf("apply schema (%s): %v", trimmed, err)
		}
	}

	w := NewWorker(conn, nil, nil, DefaultWorkerConfig())
	if _, err := w.fetchMemoryEvent(ctx, 42); err == nil {
		t.Fatal("fetchMemoryEvent succeeded on an empty table; want a not-found error")
	}
}
