package compression

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wojons/consensus/internal/db"
	"github.com/wojons/consensus/internal/db/driver"
)

func TestSCN039CompressionPersistence(t *testing.T) {
	for _, tc := range []struct {
		name, summary        string
		original, compressed []float64
		wantMode             bool
	}{
		{"accepted", "A genuine summary", []float64{1, 0}, []float64{1, 0}, true},
		{"rejected", "A genuine summary", []float64{1, 0}, []float64{0, 1}, false},
		{"empty", "", []float64{1, 0}, []float64{1, 0}, false},
		{"whitespace", "   ", []float64{1, 0}, []float64{1, 0}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			conn, err := driver.Open(ctx, db.Config{URL: "sqlite://" + filepath.Join(t.TempDir(), "test.db")})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			for _, stmt := range strings.Split(compressionBenchSchema, ";") {
				if strings.TrimSpace(stmt) != "" {
					if err := conn.Exec(ctx, stmt); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, stmt := range []string{
				`INSERT INTO memory_events (id, type, content, session_id) VALUES (7, 'text_block', 'original content', 'session')`,
				`INSERT INTO compression_queue (id, event_id) VALUES (1, 7)`,
			} {
				if err := conn.Exec(ctx, stmt); err != nil {
					t.Fatal(err)
				}
			}
			w := NewWorker(conn, &mockEmbedClient{vectors: map[string][]float64{"original content": tc.original, tc.summary: tc.compressed}}, fixedSummary(tc.summary), DefaultWorkerConfig())
			err = w.processOne(ctx, &QueueItem{ID: 1, EventID: 7, CurrentTier: 1, MaxAttempts: 3})
			if strings.TrimSpace(tc.summary) == "" {
				if err == nil {
					t.Fatal("empty summary accepted")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			row, err := conn.QueryRow(ctx, `SELECT COALESCE(summary_text, '') AS summary FROM memory_events WHERE id = 7`)
			if err != nil {
				t.Fatal(err)
			}
			modes, err := conn.Query(ctx, `SELECT mode FROM display_modes WHERE memory_id = 7 AND mode = 'compressed'`)
			if err != nil {
				t.Fatal(err)
			}
			if (len(modes) == 1) != tc.wantMode {
				t.Fatalf("compressed modes = %v, want %v", modes, tc.wantMode)
			}
			if tc.wantMode && row["summary"] != tc.summary {
				t.Fatalf("summary = %v, want %q", row["summary"], tc.summary)
			}
			if !tc.wantMode && row["summary"] != "" {
				t.Fatalf("unexpected stored summary: %v", row["summary"])
			}
		})
	}
}

type fixedSummary string

func (s fixedSummary) Summarize(context.Context, string, string, string) (string, error) {
	return string(s), nil
}

func TestSCN039MissingPersistedSummaryDoesNotSetMode(t *testing.T) {
	var writes []string
	w := NewWorker(&mockDB{
		execFn: func(_ context.Context, query string, _ ...any) error {
			writes = append(writes, query)
			return nil
		},
		queryRowFn: func(context.Context, string, ...any) (db.Row, error) {
			return db.Row{"summary_text": ""}, nil
		},
	}, nil, nil, DefaultWorkerConfig())
	if err := w.acceptSummary(context.Background(), &QueueItem{EventID: 1}, "session", "genuine summary", TierCompressed); err == nil {
		t.Fatal("accepted an unpersisted summary")
	}
	for _, query := range writes {
		if strings.Contains(query, "display_modes") {
			t.Fatal("wrote display mode without persisted summary")
		}
	}
}

func TestSCN039AcceptRejectsEmptyDirectly(t *testing.T) {
	w := NewWorker(&mockDB{execFn: func(context.Context, string, ...any) error { t.Error("unexpected write"); return nil }}, nil, nil, DefaultWorkerConfig())
	if err := w.acceptSummary(context.Background(), &QueueItem{EventID: 1}, "session", " \n", TierCompressed); err == nil {
		t.Fatal("accepted whitespace summary")
	}
}
