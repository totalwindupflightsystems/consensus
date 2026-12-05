// Package api: BUG-014 / INT-CI-CONSENSUS-005 regression — the
// idle/booting → thinking transition in MessageService.SendMessage is a
// compare-and-set keyed on the status+iteration observed before the
// user_message insert, so a turn that COMPLETED (and settled the session
// back to idle at an advanced iteration) in the insert→transition window
// can never be overwritten back to 'thinking'.
//
// Pre-fix defect (internal/api/service.go, the blind
// `UPDATE sessions SET status='thinking', iteration=iteration+1`):
// under host load a fast publisher observed the inserted user_message,
// wrote its text_block, and settled the session to idle BEFORE the
// delayed UPDATE ran; the UPDATE then clobbered idle → thinking and the
// opencode shim waiter (internal/shim/opencode/service_adapter.go —
// text_block is only accepted while status == "idle") starved to its
// context budget: the full-suite-only 504s in
// TestBUG014_IterationDriftBetweenCaptureAndResponseResolves and
// TestSendMessageStoresRawUserText.
package api

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/wojons/consensus/internal/db"
	"github.com/wojons/consensus/internal/db/driver"
)

// newCASTestDB opens a minimal file-backed SQLite store with exactly the
// tables MessageService.SendMessage touches.
func newCASTestDB(t *testing.T) db.DB {
	t.Helper()
	ctx := context.Background()
	conn, err := driver.Open(ctx, db.Config{
		URL:          "sqlite://" + t.TempDir() + "/cas.db",
		MaxOpenConns: 4,
	})
	if err != nil {
		t.Fatalf("open CAS test database: %v", err)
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
	} {
		if err := conn.Exec(ctx, stmt); err != nil {
			t.Fatalf("prepare CAS test database: %v", err)
		}
	}
	return conn
}

func sessionState(t *testing.T, conn db.DB, sessionID string) (string, int64) {
	t.Helper()
	row, err := conn.QueryRow(context.Background(),
		`SELECT status, iteration FROM sessions WHERE id = $1`, sessionID)
	if err != nil || row == nil {
		t.Fatalf("read session %s: %v", sessionID, err)
	}
	return toString(row["status"]), toInt64(row["iteration"])
}

// TestTransitionToThinkingIfUnchanged_AppliesWhenRowUntouched pins the
// normal path: the row is exactly as observed, so the CAS transitions it
// and advances the iteration exactly once.
func TestTransitionToThinkingIfUnchanged_AppliesWhenRowUntouched(t *testing.T) {
	conn := newCASTestDB(t)
	ctx := context.Background()
	if err := conn.Exec(ctx,
		`INSERT INTO sessions (id, status, iteration) VALUES ('s1', 'idle', 3)`); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	svc := &MessageService{db: conn}
	applied, err := svc.transitionToThinkingIfUnchanged(ctx, "s1", "idle", 3, "2026-12-05T00:00:00Z")
	if err != nil {
		t.Fatalf("transition: %v", err)
	}
	if !applied {
		t.Fatal("CAS must apply when the row still carries the observed status+iteration")
	}
	status, iteration := sessionState(t, conn, "s1")
	if status != "thinking" || iteration != 4 {
		t.Fatalf("after CAS: status=%q iteration=%d, want thinking/4", status, iteration)
	}
}

// TestTransitionToThinkingIfUnchanged_SkipsWhenTurnCompleted is the core
// regression: the observed (idle, 3) is STALE because a turn completed and
// settled the session (idle, 4) — the CAS must match zero rows and leave
// the settled state untouched. Pre-fix the blind UPDATE forced this row
// back to thinking/5.
func TestTransitionToThinkingIfUnchanged_SkipsWhenTurnCompleted(t *testing.T) {
	conn := newCASTestDB(t)
	ctx := context.Background()
	if err := conn.Exec(ctx,
		`INSERT INTO sessions (id, status, iteration) VALUES ('s1', 'idle', 4)`); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	svc := &MessageService{db: conn}
	applied, err := svc.transitionToThinkingIfUnchanged(ctx, "s1", "idle", 3, "2026-12-05T00:00:00Z")
	if err != nil {
		t.Fatalf("transition: %v", err)
	}
	if applied {
		t.Fatal("CAS must NOT apply against a stale observed iteration")
	}
	status, iteration := sessionState(t, conn, "s1")
	if status != "idle" || iteration != 4 {
		t.Fatalf("completed turn was overwritten: status=%q iteration=%d, want idle/4", status, iteration)
	}
}

// publisherInterleavingDB forces the exact BUG-014 interleaving
// deterministically: the moment SendMessage's user_message INSERT lands,
// a "fast publisher" writes its text_block and settles the session to idle
// at an advanced iteration (the handleCommitV2/handleRespond settle
// shape) — BEFORE SendMessage issues its thinking transition. Everything
// else delegates to the wrapped connection.
type publisherInterleavingDB struct {
	db.DB
	settleOnce sync.Once
	settleErr  error
}

func (p *publisherInterleavingDB) Exec(ctx context.Context, query string, args ...any) error {
	err := p.DB.Exec(ctx, query, args...)
	if err == nil && strings.Contains(query, "INSERT INTO memory_events") && strings.Contains(query, "'user_message'") {
		p.settleOnce.Do(func() {
			p.settleErr = p.settleCompletedTurn(ctx)
		})
	}
	return err
}

// settleCompletedTurn mimics a completed planning turn: the assistant's
// text_block persists and the session settles idle with the iteration
// bumped — atomically in one transaction in production (handleRespond,
// internal/harness/planning.go).
func (p *publisherInterleavingDB) settleCompletedTurn(ctx context.Context) error {
	if err := p.DB.Exec(ctx,
		`INSERT INTO memory_events (type, content, session_id, iteration_created)
		 VALUES ('text_block', 'publisher answer', 's1', 1)`); err != nil {
		return err
	}
	return p.DB.Exec(ctx,
		`UPDATE sessions SET status = 'idle', iteration = iteration + 1 WHERE id = 's1'`)
}

// TestSendMessage_CompletedTurnCannotBeOverwrittenByStaleTransition drives
// the full SendMessage path through the forced interleaving: session
// observed idle/0, message inserted, publisher completes and settles
// idle/1, THEN the thinking transition runs. Post-fix the CAS sees the
// stale observation and leaves the completed turn alone. Pre-fix this test
// fails with status=thinking iteration=2 (the reported
// "completed publisher was overwritten" shape).
func TestSendMessage_CompletedTurnCannotBeOverwrittenByStaleTransition(t *testing.T) {
	conn := newCASTestDB(t)
	ctx := context.Background()
	if err := conn.Exec(ctx,
		`INSERT INTO sessions (id, status, iteration) VALUES ('s1', 'idle', 0)`); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	interleaved := &publisherInterleavingDB{DB: conn}
	svc := &MessageService{db: interleaved}

	if err := svc.SendMessage(ctx, SendMessageInput{
		SessionID: "s1",
		Content:   "answer before my status update lands",
	}); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if interleaved.settleErr != nil {
		t.Fatalf("forced publisher settle: %v", interleaved.settleErr)
	}

	status, iteration := sessionState(t, conn, "s1")
	if status != "idle" {
		t.Fatalf("completed publisher was overwritten: status=%q (iteration %d), want idle/1", status, iteration)
	}
	if iteration != 1 {
		t.Fatalf("iteration = %d, want 1 (exactly the completed turn's settle)", iteration)
	}
}
