package migrate

import (
	"strings"
	"testing"
)

// TestFilterForSQLite_DropTriggerCarveout pins the DROP TRIGGER filter rule
// introduced with migration 038 (SCN-CONSENSUS-006): SQLite-native
// "DROP TRIGGER IF EXISTS <name>;" must SURVIVE the filter (so a later
// migration can replace an earlier SQLite trigger), while the PostgreSQL
// "DROP TRIGGER ... ON <table>;" spelling (migrations 015, 018) stays
// stripped, because SQLite has no ON clause on DROP TRIGGER.
func TestFilterForSQLite_DropTriggerCarveout(t *testing.T) {
	sqliteDrop := "DROP TRIGGER IF EXISTS trg_memory_events_append_only_update;"
	if got := filterForSQLite(sqliteDrop); !strings.Contains(got, "DROP TRIGGER") {
		t.Errorf("SQLite-native DROP TRIGGER was stripped; got %q", got)
	}

	pgDrop := "DROP TRIGGER IF EXISTS trg_memory_events_append_only_update ON memory_events;"
	if got := filterForSQLite(pgDrop); strings.Contains(got, "DROP TRIGGER") {
		t.Errorf("PostgreSQL DROP TRIGGER ... ON must stay stripped; got %q", got)
	}

	// Migration 015's PG drops live inside function bodies with the ON clause
	// — still stripped.
	pgDropIndented := "\tDROP TRIGGER IF EXISTS session_status_notify ON sessions;"
	if got := filterForSQLite(pgDropIndented); strings.Contains(got, "DROP TRIGGER") {
		t.Errorf("indented PG DROP TRIGGER ... ON must stay stripped; got %q", got)
	}
}
