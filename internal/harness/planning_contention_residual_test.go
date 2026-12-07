// INT-CI-017 residual contention tests (S9 soak attempt6, 16 busy errors).
//
// Attempt6 attribution after the turn-boundary CommitBurst + respond-persist
// retry (2a002e69) landed:
//
//   - 8 log lines: "planning: atomic claim failed" — the bare claim UPDATE
//     (pool write, no retry) logged the raw busy error on every hit before
//     requeueing.
//   - 2 log lines: "respond: persist assistant message: planning: begin tx:
//     sqlite: begin write tx: database is locked (5)" — the bounded retry
//     seam DID wrap the BEGIN IMMEDIATE (the failing statement is the lazy
//     transaction open inside the retried op), but its budget was exhausted:
//     each attempt gets exactly one busy_timeout (5s) of waiting, so the old
//     budget (3 retries) protected ≈20s. Attempt6's persist BEGINs starved
//     for ~14.6s (three 4.87s waits visible between the LLM reply timestamps
//     and the errors) — SQLite's busy queue gives a waiter no FIFO
//     guarantee, and five sessions continuously churning
//     requeue→claim→respond writes kept re-granting the lock to other
//     waiters. Two sessions exhausted the budget and hard-failed.
//
// Fixes pinned here, both at the write path:
//
//   - the atomic claim routes through the same bounded busy-retry seam;
//   - the shared seam's retry budget covers the observed starvation windows
//     (6 retries ≈ 35s of busy_timeout protection).
//
// These tests must FAIL pre-fix with the byte-identical production error
// strings.
package harness

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wojons/consensus/internal/db"
)

// persistBusyErrorText is the modernc.org/sqlite SQLITE_BUSY rendering that
// reaches serve.log through the wrapped error chain. The fake errors below
// reproduce the full production chain byte-for-byte:
//
//	respond: persist assistant message: planning: begin tx: sqlite: begin
//	write tx: database is locked (5) (SQLITE_BUSY)
const persistBusyErrorText = "database is locked (5) (SQLITE_BUSY)"

// busyLikeError matches the sqliteCodeError seam (Code() int, code 5) and
// renders exactly like the driver's busy error.
type busyLikeError struct{}

func (busyLikeError) Error() string { return persistBusyErrorText }
func (busyLikeError) Code() int     { return 5 }

// exhaustibleBeginDB behaves like busyRetryDB except the first failBegins
// BeginWriteTx calls fail with the production busy error chain (the exact
// shape planningTx.open produces under contention).
type exhaustibleBeginDB struct {
	busyRetryDB
	failBegins int
	begins     int
}

// succeedTx is a db.Tx whose writes succeed — used after the contended
// begin finally acquires, so the respond turn's INSERT/UPDATE/commit run.
type succeedTx struct{ active bool }

func (tx *succeedTx) Exec(context.Context, string, ...any) error { return nil }
func (*succeedTx) Query(context.Context, string, ...any) ([]db.Row, error) {
	return nil, nil
}
func (*succeedTx) QueryRow(context.Context, string, ...any) (db.Row, error) {
	return nil, nil
}
func (*succeedTx) SetSessionContext(context.Context, string) error { return nil }
func (tx *succeedTx) Commit() error                                { tx.active = false; return nil }
func (tx *succeedTx) Rollback() error                              { tx.active = false; return nil }
func (tx *succeedTx) IsActive() bool                               { return tx.active }

func (d *exhaustibleBeginDB) BeginWriteTx(context.Context) (db.Tx, error) {
	d.begins++
	if d.failBegins > 0 {
		d.failBegins--
		return nil, fmt.Errorf("sqlite: begin write tx: %w", busyLikeError{})
	}
	return &succeedTx{active: true}, nil
}

// failBusyExecDB behaves like busyRetryDB except the first failExecs Exec
// calls fail with the pool-exec busy rendering ("sqlite: exec: %w").
type failBusyExecDB struct {
	busyRetryDB
	failExecs int
	execCalls int
}

func (d *failBusyExecDB) Exec(context.Context, string, ...any) error {
	d.execCalls++
	if d.failExecs > 0 {
		d.failExecs--
		return fmt.Errorf("sqlite: exec: %w", busyLikeError{})
	}
	return nil
}

// slogCapture collects every record flowing through the default logger so
// tests can assert that no "database is locked" text reaches serve.log-class
// output (the soak gate greps serve.log for exactly that string).
type slogCapture struct {
	mu      sync.Mutex
	entries []string
}

// Enabled mirrors serve.log's INFO threshold: the seam's DEBUG retry lines
// never reach serve.log, so they must not trip the serve.log-equivalence
// assertions below.
func (c *slogCapture) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelInfo
}

func (c *slogCapture) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		fmt.Fprintf(&b, " %s=%v", a.Key, a.Value.Resolve())
		return true
	})
	c.mu.Lock()
	c.entries = append(c.entries, b.String())
	c.mu.Unlock()
	return nil
}

func (c *slogCapture) WithAttrs([]slog.Attr) slog.Handler { return c }

func (c *slogCapture) WithGroup(string) slog.Handler { return c }

func (c *slogCapture) all() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.entries...)
}

func (c *slogCapture) contains(needle string) bool {
	for _, e := range c.all() {
		if strings.Contains(e, needle) {
			return true
		}
	}
	return false
}

// installSlogCapture swaps the default logger for a capturing one and
// restores it at test end.
func installSlogCapture(t *testing.T) *slogCapture {
	t.Helper()
	capture := &slogCapture{}
	prev := slog.Default()
	slog.SetDefault(slog.New(capture))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return capture
}

// seedClaimSession inserts a claimable session with one pending user message
// so a planning run can claim it and complete a respond turn.
func seedClaimSession(t *testing.T, th *testHarness, sid, goal string, i int) {
	t.Helper()
	if err := th.conn.Exec(th.ctx, `
		INSERT INTO sessions (id, agent_name, model_id, status, trust_level, goal, iteration)
		VALUES ($1, $2, 'test-model', 'thinking', 'high', $3, 1)
	`, sid, fmt.Sprintf("agent-%d", i), goal); err != nil {
		t.Fatalf("create session %s: %v", sid, err)
	}
	if err := th.conn.Exec(th.ctx, `
		INSERT INTO memory_events (type, content, session_id, iteration_created, created_at)
		VALUES ('user_message', $1, $2, 1, CURRENT_TIMESTAMP)
	`, fmt.Sprintf("question %d", i), sid); err != nil {
		t.Fatalf("seed user message %s: %v", sid, err)
	}
}

// respondAlwaysLLM answers every call with a respond action, so each seeded
// session completes: claim → consume → respond persist → idle.
type respondAlwaysLLM struct{}

func (respondAlwaysLLM) Call(context.Context, []Message) (*LLMResponse, error) {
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

// holdWriteLock grabs SQLite's write lock on a dedicated connection (BEGIN
// IMMEDIATE, exactly like a planning writeTx) and releases it after holdFor.
// The grab is synchronous so the caller knows contention is live.
func holdWriteLock(t *testing.T, th *testHarness, holdFor time.Duration) {
	t.Helper()
	holder, err := th.conn.(db.WriteTxBeginner).BeginWriteTx(context.Background())
	if err != nil {
		t.Fatalf("grab write lock: %v", err)
	}
	go func() {
		time.Sleep(holdFor)
		_ = holder.Rollback()
	}()
}

// TestAtomicClaimRetriesUnderWriteContention is the claim-arm regression:
// five concurrent planning runs claim against one database while a writer
// holds SQLite's write lock past busy_timeout. Pre-fix, each claim was a
// bare pool UPDATE — it waited out busy_timeout, failed, and logged the raw
// error ("planning: atomic claim failed ... database is locked") before
// requeueing (S9 soak attempt6: 4 claim failures, 8 log lines). Post-fix the
// claim retries through the bounded busy-retry seam and acquires the lock
// once the holder releases, without surfacing any busy text.
func TestAtomicClaimRetriesUnderWriteContention(t *testing.T) {
	captured := installSlogCapture(t)

	sids := []string{
		"claim1-aaa1-1111-1111-a11111111111",
		"claim1-bbb2-2222-2222-b22222222222",
		"claim1-ccc3-3333-3333-c33333333333",
		"claim1-ddd4-4444-4444-d44444444444",
		"claim1-eee5-5555-5555-e55555555555",
	}

	th, err := newTestHarness(respondAlwaysLLM{})
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()
	for i, sid := range sids {
		seedClaimSession(t, th, sid, "claim contention regression", i)
	}

	// Hold the write lock from BEFORE the first claim until just past one
	// full busy_timeout (5000ms): pre-fix every claim's single attempt
	// expires while the lock is still held and fails; post-fix the first
	// retry begins ~10ms later and acquires the lock the moment the holder
	// releases (well within its own busy_timeout budget).
	holdWriteLock(t, th, 5400*time.Millisecond)

	type runResult struct {
		sid string
		err error
	}
	results := make(chan runResult, len(sids))
	for _, sid := range sids {
		go func(sessionID string) {
			_, err := th.RunInteractivePlanning(context.Background(), sessionID, DefaultPlanningConfig())
			results <- runResult{sid: sessionID, err: err}
		}(sid)
	}

	deadline := time.After(45 * time.Second)
	remaining := map[string]bool{}
	for _, sid := range sids {
		remaining[sid] = true
	}
	for len(remaining) > 0 {
		select {
		case r := <-results:
			if r.err != nil {
				t.Errorf("session %s: planning returned error: %v", r.sid, r.err)
			}
			delete(remaining, r.sid)
		case <-deadline:
			t.Fatalf("sessions %v did not finish under claim contention", remaining)
		}
	}

	// No busy text anywhere in the log surface — these are the exact
	// strings the soak gate greps serve.log for.
	for _, needle := range []string{"database is locked", "planning: atomic claim failed"} {
		if captured.contains(needle) {
			t.Errorf("log surface contains %q after the claim retry fix:\n%s", needle, strings.Join(captured.all(), "\n"))
		}
	}

	// Every run claimed its session (status planning→idle) and persisted
	// its reply.
	for _, sid := range sids {
		row, err := th.conn.QueryRow(th.ctx, `SELECT status FROM sessions WHERE id = $1`, sid)
		if err != nil {
			t.Fatalf("query session %s: %v", sid, err)
		}
		if got := toString(row["status"]); got != "idle" {
			t.Errorf("session %s final status = %q, want idle (claim survived contention)", sid, got)
		}
	}
}

// TestClaimSessionWithRetryRecoversAndStaysBounded pins the claim seam's
// attempt arithmetic without wall-clock busy_timeout costs: the guarded
// UPDATE is retried on busy until it succeeds, the budget is bounded, and a
// permanently busy writer returns the busy error to the caller (which logs
// "planning: atomic claim failed" and requeues, as before).
func TestClaimSessionWithRetryRecoversAndStaysBounded(t *testing.T) {
	t.Run("recovers after old-budget exhaustion", func(t *testing.T) {
		// Four contended attempts — exactly what killed the old un-retried
		// claim and what the old 3-retry seam budget allowed through — must
		// now recover on attempt 5.
		database := &failBusyExecDB{failExecs: 4}
		h := &Harness{db: database}
		if err := h.claimSessionWithRetry(context.Background(), "session-1"); err != nil {
			t.Fatalf("claim after 4 busy attempts: %v", err)
		}
		if database.execCalls != 5 {
			t.Errorf("claim attempts = %d, want 5 (4 busy + 1 success)", database.execCalls)
		}
	})

	t.Run("exhaustion stays bounded and busy-typed", func(t *testing.T) {
		database := &failBusyExecDB{failExecs: 1000}
		h := &Harness{db: database}
		err := h.claimSessionWithRetry(context.Background(), "session-1")
		if err == nil || !isSQLiteBusyError(err) {
			t.Fatalf("claim error = %v, want a busy-class error", err)
		}
		if got, want := database.execCalls, sqliteBusyMaxRetries+1; got != want {
			t.Errorf("claim attempts = %d, want %d (bounded by sqliteBusyMaxRetries)", got, want)
		}
	})
}

// TestRespondPersistBeginTxRetriesPastOldBudget is the persist-arm seam test:
// the respond persist's lazily reopened BEGIN IMMEDIATE is contended for the
// first four attempts — the exact exhaustion depth that killed soak sessions
// 1+3 under the old budget. The seam must recover on a later attempt and
// complete the respond turn.
func TestRespondPersistBeginTxRetriesPastOldBudget(t *testing.T) {
	database := &exhaustibleBeginDB{failBegins: 4}
	h := &Harness{db: database}
	tx := newPlanningTx(database)
	plan := TurnPlan{MessageToUser: "hello", Monologue: "answer"}

	result, err := h.handleRespond(context.Background(), tx, "session-1", 1, plan)
	if err != nil {
		t.Fatalf("handleRespond returned error: %v", err)
	}
	if result == nil || result.Status != "success" {
		t.Fatalf("persist BEGIN exhausted its retry budget after 4 contended attempts: status=%q err=%q",
			resultStatus(result), resultError(result))
	}
	if database.begins != 5 {
		t.Errorf("BeginWriteTx attempts = %d, want 5 (4 contended + 1 success)", database.begins)
	}
}

// TestRespondPersistBeginTxSurfacesByteIdenticalProductionError pins the
// exact error chain a budget-exhausted persist produces, so any refactor
// that changes the surfaced string (the string the soak AC greps for) fails
// loudly.
func TestRespondPersistBeginTxSurfacesByteIdenticalProductionError(t *testing.T) {
	database := &exhaustibleBeginDB{failBegins: 1000}
	h := &Harness{db: database}
	tx := newPlanningTx(database)
	plan := TurnPlan{MessageToUser: "hello", Monologue: "answer"}

	result, err := h.handleRespond(context.Background(), tx, "session-1", 1, plan)
	if err != nil {
		t.Fatalf("handleRespond returned error: %v", err)
	}
	const want = "respond: persist assistant message: planning: begin tx: sqlite: begin write tx: " + persistBusyErrorText
	if got := resultError(result); got != want {
		t.Errorf("persist exhaustion error =\n  %q\nwant byte-identical:\n  %q", got, want)
	}
}

func resultStatus(r *IterationResult) string {
	if r == nil {
		return "<nil>"
	}
	return r.Status
}

func resultError(r *IterationResult) string {
	if r == nil || r.Error == nil {
		return ""
	}
	return r.Error.Error()
}

// gateLLM releases a designated session's SECOND call only when the test
// closes the gate, so the test controls exactly when that session's respond
// persist (a lazily reopened BEGIN IMMEDIATE on turn ≥2) hits the writer.
type gateLLM struct {
	gatedSID string

	// entered closes (once) when the gated session reaches its second call;
	// by then its turn-1 transaction is committed (turn 1 answered no-op and
	// the turn-boundary CommitBurst ran).
	entered    chan struct{}
	signalOnce sync.Once
	release    chan struct{}

	mu    sync.Mutex
	calls map[string]int
}

func (l *gateLLM) Call(_ context.Context, messages []Message) (*LLMResponse, error) {
	sid := promptSessionID(messages)
	l.mu.Lock()
	l.calls[sid]++
	n := l.calls[sid]
	l.mu.Unlock()

	if sid == l.gatedSID && n == 1 {
		// Turn 1: no action so the loop continues to the gated respond turn.
		return &LLMResponse{
			Output:  &AgentOutput{InternalMonologue: "keep planning; no action yet", SystemActions: []string{}},
			ModelID: "test-model",
			Usage:   LLMUsage{PromptTokens: 1, CompletionTokens: 1},
		}, nil
	}
	if sid == l.gatedSID && n == 2 {
		l.signalOnce.Do(func() { close(l.entered) })
		select {
		case <-l.release:
		case <-time.After(60 * time.Second):
			// fall through: the run's own timeout will surface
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

// TestRespondPersistBeginTxOutlastsExtendedWriterContention is the
// end-to-end residual regression on a real SQLite database: a turn-2 respond
// persist races a writer that holds the single write lock for ~4 full
// busy_timeout budgets — the ≥15s starvation window observed in soak
// attempt6 (three consecutive 4.87s waits before each failure). Pre-fix the
// seam's 4 attempts expired while the lock was still held and the session
// hard-failed with the byte-identical production string; post-fix the
// deepened budget (6 retries) keeps an attempt waiting through the hold and
// completes the turn as soon as the lock frees.
//
// Determinism: a STATIC holder never releases mid-attempt, so every attempt
// started while the lock is held expires exactly one busy_timeout later.
// Attempts begin at ≈0/5.01/10.02/15.03/20.04s against a hold that ends at
// 22s: pre-fix the last attempt (window 15.03–20.03) expires ≥2s before the
// release; post-fix the fifth attempt (window 20.04–25.04) acquires ≈22.0s.
func TestRespondPersistBeginTxOutlastsExtendedWriterContention(t *testing.T) {
	captured := installSlogCapture(t)

	gatedSID := "hold1-aaa1-1111-1111-a11111111111"
	llm := &gateLLM{
		gatedSID: gatedSID,
		entered:  make(chan struct{}),
		release:  make(chan struct{}),
		calls:    map[string]int{},
	}

	th, err := newTestHarness(llm)
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()
	seedClaimSession(t, th, gatedSID, "persist hold regression", 0)

	results := make(chan error, 1)
	go func() {
		_, err := th.RunInteractivePlanning(context.Background(), gatedSID, DefaultPlanningConfig())
		results <- err
	}()

	// Wait until the run is parked on its (gated) respond turn, with its
	// turn-1 transaction already committed — the persist is then the turn's
	// first write and goes through the lazy BEGIN IMMEDIATE.
	select {
	case <-llm.entered:
	case <-time.After(30 * time.Second):
		t.Fatal("gated session never reached its respond turn")
	}

	// Hold the write lock across ~4 full busy_timeout budgets, then let the
	// respond turn through.
	holdWriteLock(t, th, 22*time.Second)
	close(llm.release)

	select {
	case err := <-results:
		if err != nil {
			t.Fatalf("planning returned error: %v", err)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("gated session did not finish")
	}

	if captured.contains("database is locked") {
		t.Errorf("log surface contains 'database is locked' after the budget fix:\n%s", strings.Join(captured.all(), "\n"))
	}
	if captured.contains("respond: persist assistant message") {
		t.Errorf("log surface contains the persist failure signature:\n%s", strings.Join(captured.all(), "\n"))
	}

	// The respond turn must have completed durably.
	row, err := th.conn.QueryRow(th.ctx, `SELECT status FROM sessions WHERE id = $1`, gatedSID)
	if err != nil {
		t.Fatalf("query session: %v", err)
	}
	if got := toString(row["status"]); got != "idle" {
		t.Errorf("session final status = %q, want idle (respond survived the extended hold)", got)
	}
	rows, err := th.conn.Query(th.ctx, `
		SELECT COUNT(*) AS cnt FROM memory_events
		WHERE session_id = $1 AND type = 'text_block'`, gatedSID)
	if err != nil {
		t.Fatalf("query replies: %v", err)
	}
	if got := toInt(rows[0]["cnt"]); got != 1 {
		t.Errorf("persisted replies = %d, want 1 (respond path durable)", got)
	}
}
