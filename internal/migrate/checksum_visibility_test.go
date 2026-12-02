package migrate

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestChecksumVisibility(t *testing.T) {
	ctx := context.Background()
	database, cleanup := setupTestDB(t)
	defer cleanup()
	r := New(database)
	if err := r.Bootstrap(ctx); err != nil {
		t.Fatal(err)
	}
	r.migrations = []Migration{{Version: 1, Name: "match", Filename: "001_match.sql", SQL: "match"}, {Version: 2, Name: "legacy", Filename: "002_legacy.sql", SQL: "legacy"}, {Version: 3, Name: "drift", Filename: "003_drift.sql", SQL: "drift"}}
	for i, sum := range []string{migrationChecksum("match"), "abc", migrationChecksum("other")} {
		if err := database.Exec(ctx, `INSERT INTO schema_versions (version,name,applied_at,checksum) VALUES ($1,$2,$3,$4)`, i+1, r.migrations[i].Name, "now", sum); err != nil {
			t.Fatal(err)
		}
	}
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	defer slog.SetDefault(old)
	if _, err := r.Up(ctx); err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &record); err != nil {
		t.Fatalf("log %q: %v", logs.String(), err)
	}
	if record["version"] != float64(2) || record["old_checksum"] != "abc" || record["new_content_hash"] != migrationChecksum("legacy") {
		t.Fatalf("unexpected log: %v", record)
	}
	// A fresh runner demonstrates that provenance survives process restarts.
	r = New(database)
	r.migrations = []Migration{{Version: 1, SQL: "match"}, {Version: 2, SQL: "legacy"}, {Version: 3, SQL: "drift"}}
	state, err := r.GetState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"content-hash match", "legacy-normalized", "genuine drift"} {
		t.Run(want, func(t *testing.T) {
			got := state.Checksums[i]
			if got.Version != i+1 || got.Status != want {
				t.Fatalf("got %+v want %s", got, want)
			}
			t.Logf("%03d: %s", got.Version, got.Status)
		})
	}
	if !state.DriftDetected {
		t.Fatal("genuine drift not detected")
	}
}
