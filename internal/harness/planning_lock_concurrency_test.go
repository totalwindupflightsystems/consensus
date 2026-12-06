// INT-CI-017 regression: SQLITE_BUSY across planning LLM calls.
//
// Repro signature (S9 soak, 5 concurrent sessions):
//
//	planning: atomic claim failed ... database is locked
//	respond: persist assistant message: planning: begin tx: sqlite: begin
//	write tx: database is locked (5)
//
// Root cause: the planning transaction opened as BEGIN IMMEDIATE at turn
// 1's markUserMessagesRead and stayed open until the terminal action, so
// one session held SQLite's single write lock across EVERY LLM call in the
// planning loop. This test drives 5 concurrent planning runs against ONE
// sqlite database with a deliberately blocking mock LLM client and asserts
// that while one session's planning LLM call is blocked, the other sessions
// claim and persist without waiting for its LLM latency — and that no run
// observes "database is locked" / SQLITE_BUSY.
package harness

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wojons/consensus/internal/db"
)

// blockingLLM is a deliberately blocking mock LLM client. It parses the
// session id out of the planning system prompt and holds the designated
// session's SECOND call — the turn after its first write burst
// (markUserMessagesRead) — until released. That is the exact window in
// which the planning transaction used to pin SQLite's write lock across
// LLM latency: with the pre-fix shape, every other session's atomic claim
// UPDATE waited on busy_timeout and failed with "database is locked (5)".
type blockingLLM struct {
	blockedSID string
	entered    chan struct{} // closed when the blocked call is in flight
	release    chan struct{} // closed by the test to unblock the call

	mu       sync.Mutex
	calls    map[string]int
	signalMu sync.Once
}

// promptSessionID extracts the session id the planning system prompt
// carries ("Session: <id>" on its own line).
func promptSessionID(messages []Message) string {
	for _, m := range messages {
		if m.Role != "system" {
			continue
		}
		idx := strings.Index(m.Content, "Session: ")
		if idx < 0 {
			continue
		}
		rest := m.Content[idx+len("Session: "):]
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			rest = rest[:nl]
		}
		return strings.TrimSpace(rest)
	}
	return ""
}

func (l *blockingLLM) Call(ctx context.Context, messages []Message) (*LLMResponse, error) {
	sid := promptSessionID(messages)
	l.mu.Lock()
	l.calls[sid]++
	n := l.calls[sid]
	l.mu.Unlock()

	if sid == l.blockedSID {
		if n == 2 {
			// Announce once that the blocking call is in flight, then
			// hold until the test releases it (or the run's deadline).
			l.signalMu.Do(func() { close(l.entered) })
			select {
			case <-l.release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if n == 1 {
			// First turn: take no action so the loop continues to the
			// second (blocking) call. The turn-1 write burst
			// (markUserMessagesRead) already opened the write
			// transaction — under the old shape it stayed open through
			// this call.
			return &LLMResponse{
				Output: &AgentOutput{
					InternalMonologue: "keep planning; no action yet",
					SystemActions:     []string{},
				},
				ModelID: "test-model",
				Usage:   LLMUsage{PromptTokens: 1, CompletionTokens: 1},
			}, nil
		}
	}
	return &LLMResponse{
		Output: &AgentOutput{
			InternalMonologue: "answer the user",
			SystemActions:     []string{"respond"},
			MessageToUser:     "ack",
		},
		ModelID: "test-model",
		Usage:   LLMUsage{PromptTokens: 1, CompletionTokens: 1},
	}, nil
}

func TestPlanningReleasesWriteLockAcrossLLMCalls(t *testing.T) {
	sids := []string{
		"lock0-aaa1-1111-1111-a11111111111",
		"lock0-bbb2-2222-2222-b22222222222",
		"lock0-ccc3-3333-3333-c33333333333",
		"lock0-ddd4-4444-4444-d44444444444",
		"lock0-eee5-5555-5555-e55555555555",
	}

	llm := &blockingLLM{
		blockedSID: sids[0],
		entered:    make(chan struct{}),
		release:    make(chan struct{}),
		calls:      map[string]int{},
	}

	th, err := newTestHarness(llm)
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	// Each session is claimable ('thinking') and carries one pending user
	// message, so turn 1's markUserMessagesRead performs the write that
	// used to open the long-lived write transaction.
	for i, sid := range sids {
		if err := th.conn.Exec(th.ctx, `
			INSERT INTO sessions (id, agent_name, model_id, status, trust_level, goal, iteration)
			VALUES ($1, $2, 'test-model', 'thinking', 'high', 'lock regression', 1)
		`, sid, fmt.Sprintf("agent-%d", i)); err != nil {
			t.Fatalf("create session %s: %v", sid, err)
		}
		if err := th.conn.Exec(th.ctx, `
			INSERT INTO memory_events (type, content, session_id, iteration_created, created_at)
			VALUES ('user_message', $1, $2, 1, CURRENT_TIMESTAMP)
		`, fmt.Sprintf("question %d", i), sid); err != nil {
			t.Fatalf("seed user message %s: %v", sid, err)
		}
	}

	type runResult struct {
		sid    string
		result *IterationResult
		err    error
	}
	results := make(chan runResult, len(sids))
	for _, sid := range sids {
		go func(sessionID string) {
			result, err := th.RunInteractivePlanning(context.Background(), sessionID, DefaultPlanningConfig())
			results <- runResult{sid: sessionID, result: result, err: err}
		}(sid)
	}

	// checkRun asserts the run claimed and persisted with no lock error.
	checkRun := func(r runResult) {
		t.Helper()
		if r.err != nil {
			msg := strings.ToLower(r.err.Error())
			if strings.Contains(msg, "database is locked") || strings.Contains(msg, "sqlite_busy") ||
				strings.Contains(msg, "sqlite: begin write tx") {
				t.Errorf("session %s observed SQLITE_BUSY: %v", r.sid, r.err)
			}
			t.Errorf("session %s: planning returned error: %v", r.sid, r.err)
			return
		}
		if r.result == nil {
			t.Errorf("session %s: nil result", r.sid)
			return
		}
		if r.result.Status != "success" {
			t.Errorf("session %s: status = %q, want success (injected: %s)", r.sid, r.result.Status, r.result.ErrorInjected)
		}
	}

	// The blocked session must reach its second (blocking) LLM call.
	select {
	case <-llm.entered:
	case <-time.After(30 * time.Second):
		t.Fatal("blocked session never reached its second LLM call")
	}

	// While at least one planning LLM call is blocked, every other session
	// must claim and persist without waiting for the first session's LLM
	// latency. busy_timeout is 5000ms, so under the old shape each of
	// these runs would fail here after ~5s with "database is locked".
	remaining := map[string]bool{}
	for _, sid := range sids[1:] {
		remaining[sid] = true
	}
	deadline := time.After(15 * time.Second)
	for len(remaining) > 0 {
		select {
		case r := <-results:
			if r.sid == sids[0] {
				t.Fatalf("blocked session %s finished while its LLM call was still blocked", r.sid)
			}
			checkRun(r)
			delete(remaining, r.sid)
		case <-deadline:
			t.Fatalf("sessions %v did not finish while peer's LLM call was blocked", remaining)
		}
	}

	// Release the blocked call; the session must then complete cleanly.
	close(llm.release)
	select {
	case r := <-results:
		if r.sid != sids[0] {
			t.Fatalf("unexpected extra result for session %s", r.sid)
		}
		checkRun(r)
	case <-time.After(15 * time.Second):
		t.Fatal("blocked session did not finish after release")
	}

	// Every run claimed its session and persisted its reply.
	for _, sid := range sids {
		row, err := th.conn.QueryRow(th.ctx, `SELECT status FROM sessions WHERE id = $1`, sid)
		if err != nil {
			t.Fatalf("query session %s: %v", sid, err)
		}
		if got := toString(row["status"]); got != "idle" {
			t.Errorf("session %s final status = %q, want idle (claim persisted)", sid, got)
		}
		rows, err := th.conn.Query(th.ctx, `
			SELECT COUNT(*) AS cnt FROM memory_events
			WHERE session_id = $1 AND type = 'text_block'`, sid)
		if err != nil {
			t.Fatalf("query replies %s: %v", sid, err)
		}
		if got := toInt(rows[0]["cnt"]); got != 1 {
			t.Errorf("session %s persisted replies = %d, want 1 (respond path durable)", sid, got)
		}
	}
}

// contentionLLM drives the INT-CI-017 respond-path contention scenario: the
// designated session's SECOND LLM call (the respond turn, whose persist
// reopens the planning transaction lazily after the turn-boundary commit)
// grabs SQLite's single write lock on a dedicated connection and holds it
// past busy_timeout, releasing it in the background. Every session's
// respond persist therefore hits "begin tx: database is locked (5)" — the
// exact production signature (S9 soak attempt5, 4 errors, 2 sessions
// hard-failed).
type contentionLLM struct {
	contentionSID string
	holdFor       time.Duration

	th      *testHarness // wired after newTestHarness, before any Call
	grabbed chan struct{}
	grabErr chan error
	// released closes when the contention hold has been rolled back.
	// Sibling sessions start their runs after it: the atomic claim (a pool
	// write, deliberately out of this fix's scope) has no busy retry, so a
	// sibling claiming inside the hold window would fail for an unrelated,
	// already-measured-healthy reason (soak claim_bail_count=0).
	released chan struct{}

	mu    sync.Mutex
	calls map[string]int
	once  sync.Once
}

func (l *contentionLLM) Call(ctx context.Context, messages []Message) (*LLMResponse, error) {
	sid := promptSessionID(messages)
	l.mu.Lock()
	l.calls[sid]++
	n := l.calls[sid]
	l.mu.Unlock()

	if sid == l.contentionSID && n == 2 {
		l.once.Do(func() {
			// Hold SQLite's write lock past busy_timeout (5000ms) while
			// the respond action is being returned, so handleRespond's
			// lazy BEGIN IMMEDIATE waits out busy_timeout and fails —
			// retryable contention, not a genuine failure.
			holder, err := l.th.conn.(db.WriteTxBeginner).BeginWriteTx(context.Background())
			if err != nil {
				l.grabErr <- err
				return
			}
			close(l.grabbed)
			go func() {
				time.Sleep(l.holdFor)
				_ = holder.Rollback()
				close(l.released)
			}()
		})
	}
	if n == 1 {
		// Turn 1 takes no action so the loop continues to the respond
		// turn (whose persist lazily reopens the write transaction after
		// the turn-boundary CommitBurst — the exact contested shape).
		return &LLMResponse{
			Output: &AgentOutput{
				InternalMonologue: "keep planning; no action yet",
				SystemActions:     []string{},
			},
			ModelID: "test-model",
			Usage:   LLMUsage{PromptTokens: 1, CompletionTokens: 1},
		}, nil
	}
	return &LLMResponse{
		Output: &AgentOutput{
			InternalMonologue: "answer the user",
			SystemActions:     []string{"respond"},
			MessageToUser:     "ack",
		},
		ModelID: "test-model",
		Usage:   LLMUsage{PromptTokens: 1, CompletionTokens: 1},
	}, nil
}

// TestRespondPersistRetriesUnderWriteContention is the INT-CI-017 residual
// regression: the respond path's assistant-message persist reopens the
// planning transaction lazily (BEGIN IMMEDIATE) after the final LLM call.
// Under concurrent write contention that BEGIN can wait out busy_timeout
// and fail with "database is locked (5)", which used to propagate and
// HARD-FAIL the session (S9 soak attempt5: sessions f9ba3efb / 518738dc
// went status=failed directly from it). The persist now routes through the
// same bounded busy-retry seam as turn-boundary writes, so a session whose
// BEGIN lost the race retries and completes instead of failing.
//
// Determinism: the hold (busy_timeout + 400ms) guarantees attempt 1's
// BEGIN IMMEDIATE expires at busy_timeout while the lock is still held —
// pre-fix that failure propagated and failed the session. The retry
// attempt begins ~10ms later and acquires the lock as soon as the holder
// releases (well within its own busy_timeout), so post-fix every session
// completes. Sibling sessions run their full respond flows concurrently
// against the same database; their contended turn-1 consumption writes are
// already covered by the existing consumption retry.
func TestRespondPersistRetriesUnderWriteContention(t *testing.T) {
	sids := []string{
		"lock1-aaa1-1111-1111-a11111111111",
		"lock1-bbb2-2222-2222-b22222222222",
		"lock1-ccc3-3333-3333-c33333333333",
		"lock1-ddd4-4444-4444-d44444444444",
	}

	llm := &contentionLLM{
		contentionSID: sids[0],
		// busy_timeout is 5000ms (internal/db/sqlite Open default). Hold
		// 400ms past it: attempt 1 must fail while the lock is held, and
		// the retry must still find the lock released well within its own
		// busy_timeout budget.
		holdFor:  5400 * time.Millisecond,
		grabbed:  make(chan struct{}),
		grabErr:  make(chan error, 1),
		released: make(chan struct{}),
		calls:    map[string]int{},
	}

	th, err := newTestHarness(llm)
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()
	llm.th = th

	for i, sid := range sids {
		if err := th.conn.Exec(th.ctx, `
			INSERT INTO sessions (id, agent_name, model_id, status, trust_level, goal, iteration)
			VALUES ($1, $2, 'test-model', 'thinking', 'high', 'respond contention regression', 1)
		`, sid, fmt.Sprintf("agent-%d", i)); err != nil {
			t.Fatalf("create session %s: %v", sid, err)
		}
		if err := th.conn.Exec(th.ctx, `
			INSERT INTO memory_events (type, content, session_id, iteration_created, created_at)
			VALUES ('user_message', $1, $2, 1, CURRENT_TIMESTAMP)
		`, fmt.Sprintf("question %d", i), sid); err != nil {
			t.Fatalf("seed user message %s: %v", sid, err)
		}
	}

	type runResult struct {
		sid    string
		result *IterationResult
		err    error
	}
	results := make(chan runResult, len(sids))
	for _, sid := range sids {
		go func(sessionID string) {
			if sessionID != llm.contentionSID {
				// Siblings start only after the contention hold releases:
				// their claims must not race the held write lock (the
				// claim seam is out of scope). They still run their full
				// respond flows concurrently against the same database.
				<-llm.released
			}
			result, err := th.RunInteractivePlanning(context.Background(), sessionID, DefaultPlanningConfig())
			results <- runResult{sid: sessionID, result: result, err: err}
		}(sid)
	}

	// The contention lock must actually have been grabbed; otherwise the
	// test proves nothing about the persist path.
	select {
	case err := <-llm.grabErr:
		t.Fatalf("contention lock grab failed: %v", err)
	case <-llm.grabbed:
	case <-time.After(30 * time.Second):
		t.Fatal("contention session never reached its respond LLM call")
	}

	checkRun := func(r runResult) {
		t.Helper()
		if r.err != nil {
			msg := strings.ToLower(r.err.Error())
			if strings.Contains(msg, "database is locked") || strings.Contains(msg, "sqlite_busy") ||
				strings.Contains(msg, "sqlite: begin write tx") {
				t.Errorf("session %s observed SQLITE_BUSY: %v", r.sid, r.err)
			}
			t.Errorf("session %s: planning returned error: %v", r.sid, r.err)
			return
		}
		if r.result == nil {
			t.Errorf("session %s: nil result", r.sid)
			return
		}
		if r.result.Status != "success" {
			t.Errorf("session %s: status = %q, want success (injected: %s)",
				r.sid, r.result.Status, r.result.ErrorInjected)
		}
	}

	deadline := time.After(30 * time.Second)
	remaining := map[string]bool{}
	for _, sid := range sids {
		remaining[sid] = true
	}
	for len(remaining) > 0 {
		select {
		case r := <-results:
			checkRun(r)
			delete(remaining, r.sid)
		case <-deadline:
			t.Fatalf("sessions %v did not finish under write contention", remaining)
		}
	}

	// Every session must end idle with its reply durable and no SQLITE_BUSY
	// recorded anywhere — a session that hard-failed from the persist would
	// show status=failed with the busy message in audit_logs.error_message.
	for _, sid := range sids {
		row, err := th.conn.QueryRow(th.ctx, `SELECT status FROM sessions WHERE id = $1`, sid)
		if err != nil {
			t.Fatalf("query session %s: %v", sid, err)
		}
		if got := toString(row["status"]); got != "idle" {
			t.Errorf("session %s final status = %q, want idle", sid, got)
		}
		rows, err := th.conn.Query(th.ctx, `
			SELECT COUNT(*) AS cnt FROM memory_events
			WHERE session_id = $1 AND type = 'text_block'`, sid)
		if err != nil {
			t.Fatalf("query replies %s: %v", sid, err)
		}
		if got := toInt(rows[0]["cnt"]); got != 1 {
			t.Errorf("session %s persisted replies = %d, want 1 (respond path durable)", sid, got)
		}
		rows, err = th.conn.Query(th.ctx, `
			SELECT error_message FROM audit_logs
			WHERE session_id = $1 AND error_message IS NOT NULL AND error_message != ''`, sid)
		if err != nil {
			t.Fatalf("query audit errors %s: %v", sid, err)
		}
		for _, row := range rows {
			if msg := strings.ToLower(toString(row["error_message"])); strings.Contains(msg, "database is locked") {
				t.Errorf("session %s: SQLITE_BUSY recorded in audit_logs: %s", sid, toString(row["error_message"]))
			}
		}
	}
}
