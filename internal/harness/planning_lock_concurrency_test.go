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
