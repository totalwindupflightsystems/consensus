package opencode

// BUG-014 / INT-CI-CONSENSUS-005, adapter-level regression: when a fast
// publisher completes the turn and settles the session to idle INSIDE the
// window between SendMessage's user_message insert and its thinking
// transition, the stale transition must not fire — otherwise the waiter
// below refuses the already-present text_block (it only accepts one while
// the session is idle) and spins until the response budget expires. That
// starvation is what produced the full-suite-only 504s under host load;
// it is timing-dependent, so this test forces the interleaving
// deterministically at the db.DB seam instead of racing goroutines.

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wojons/consensus/internal/api"
	"github.com/wojons/consensus/internal/db"
	"github.com/wojons/consensus/internal/db/driver"
)

// settleOnUserMessageInsert wraps a real connection and, exactly once,
// completes the turn (text_block + idle settle at the next iteration) as
// soon as the user_message row lands — before SendMessage issues its
// thinking transition.
type settleOnUserMessageInsert struct {
	db.DB
	settleOnce sync.Once
	settleErr  error
}

func (w *settleOnUserMessageInsert) Exec(ctx context.Context, query string, args ...any) error {
	err := w.DB.Exec(ctx, query, args...)
	if err == nil && strings.Contains(query, "INSERT INTO memory_events") && strings.Contains(query, "'user_message'") {
		w.settleOnce.Do(func() {
			w.settleErr = w.completeTurn(ctx)
		})
	}
	return err
}

func (w *settleOnUserMessageInsert) completeTurn(ctx context.Context) error {
	if err := w.DB.Exec(ctx,
		`INSERT INTO memory_events (type, content, session_id, iteration_created)
		 VALUES ('text_block', 'fast publisher answer', 's1', 1)`); err != nil {
		return err
	}
	return w.DB.Exec(ctx,
		`UPDATE sessions SET status = 'idle', iteration = iteration + 1 WHERE id = 's1'`)
}

// TestBUG014_CompletedTurnSurvivesStaleThinkingTransition proves the
// waiter returns the completed turn's text_block and the session is left
// idle. Against the pre-fix blind UPDATE the transition fires with the
// stale observation, the session reads 'thinking' forever after, and this
// test fails with "waiting for agent response ... context deadline
// exceeded" — the production starvation signature.
func TestBUG014_CompletedTurnSurvivesStaleThinkingTransition(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "stale-overwrite.db")
	conn, err := driver.Open(ctx, db.Config{
		URL:          "sqlite://" + path,
		MaxOpenConns: 4,
	})
	if err != nil {
		t.Fatalf("open stale-overwrite test database: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	for _, stmt := range []string{
		`CREATE TABLE sessions (
			id TEXT PRIMARY KEY,
			status TEXT NOT NULL,
			iteration INTEGER NOT NULL DEFAULT 0,
			heartbeat_at TEXT,
			completed_at TEXT,
			deleted_at TEXT
		)`,
		`CREATE TABLE memory_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			type TEXT NOT NULL,
			content TEXT NOT NULL,
			session_id TEXT NOT NULL,
			iteration_created INTEGER NOT NULL,
			created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`INSERT INTO sessions (id, status, iteration) VALUES ('s1', 'idle', 0)`,
	} {
		if err := conn.Exec(ctx, stmt); err != nil {
			t.Fatalf("prepare stale-overwrite test database: %v", err)
		}
	}

	interleaved := &settleOnUserMessageInsert{DB: conn}
	adapter := NewServiceAdapter(api.NewService(interleaved, nil, nil))

	// Same 2s budget arm as TestBUG014_IterationDriftBetweenCaptureAndResponseResolves.
	sendCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result, err := adapter.SendMessage(sendCtx, MessageSendInput{
		SessionID: "s1",
		Content:   "answer faster than my status update",
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if interleaved.settleErr != nil {
		t.Fatalf("forced publisher settle: %v", interleaved.settleErr)
	}
	if result == nil || result.Content != "fast publisher answer" {
		t.Fatalf("waiter result = %#v, want the completed turn's text_block", result)
	}

	row, err := conn.QueryRow(ctx, `SELECT status, iteration FROM sessions WHERE id = 's1'`)
	if err != nil || row == nil {
		t.Fatalf("read settled session: %v", err)
	}
	if status := row["status"]; status != "idle" {
		t.Fatalf("completed publisher was overwritten: status=%v, want idle", status)
	}
	if iteration := row["iteration"]; iteration != int64(1) {
		t.Fatalf("iteration = %v, want 1 (the completed turn's settle only)", iteration)
	}
}
