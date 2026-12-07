// Package harness: INT-CI-017 Arm B regression tests (S9 soak attempt7).
//
// Attempt7 diagnosis (DB evidence, /mnt/ssd/tmp/consensus-soak-s9.7fjZQW):
//
//   - All 5 sessions graded non-terminal 'planning'; final log lines are the
//     shutdown-cancelled in-flight turns.
//   - 2908 "message arrived while the turn was in flight — session requeued"
//     lines vs only 688 user_message inserts: the requeue fired from a
//     SELF-SUSTAINING loop, not from driver posts.
//   - 200 user_message rows had NO display_modes row — permanently
//     unconsumed. Per session the unconsumed streak starts at a fixed point
//     (e.g. 51aa1180: ack[100] onward) and never recovers.
//   - Root cause: readMemoryEventsTx ordered `ORDER BY me.iteration_created,
//     me.id LIMIT 100` — the OLDEST 100 events. Each turn writes one
//     user_message + one text_block, so around turn 50 a session crosses 100
//     ledger rows and every NEW user message falls OUTSIDE the window: the
//     planning run never sees it, markUserMessagesRead never stamps it, and
//     requeueArrivedUserMessages finds it unconsumed after EVERY settle →
//     respond → requeue → respond forever (the attempt7 tail shows requeue
//     cycles ~1s apart at 22:07:53-22:08:03 with the last driver insert at
//     22:06:55). A session in this loop can never settle, so it grades
//     non-terminal at the window end.
//
// The counter-reset hypothesis (driver requeues resetting the SCN-CONSENSUS-
// 032 parse-streak) is REFUTED as the dominant mechanism: only 14 provider-
// shape parse failures occurred in the whole window (never 3 consecutive;
// 3100 clean replies reset the streak by design), and the census below pins
// that the streak survives requeues.
package harness

import (
	"context"
	"fmt"
	"testing"
)

// seedLedgerPastWindowLimit inserts a session ('thinking', claimable) plus
// pastLimit old text_block events and ONE unread user_message as the newest
// ledger row — the exact shape of a soak session that crossed the context
// window with a pending question.
func seedLedgerPastWindowLimit(t *testing.T, th *testHarness, sid string, pastLimit int) {
	t.Helper()
	if err := th.conn.Exec(th.ctx, `
		INSERT INTO sessions (id, agent_name, model_id, status, trust_level, goal, iteration)
		VALUES ($1, 'ctx-agent', 'test-model', 'thinking', 'high', 'window limit regression', 1)
	`, sid); err != nil {
		t.Fatalf("create session: %v", err)
	}
	for i := 1; i <= pastLimit; i++ {
		if err := th.conn.Exec(th.ctx, `
			INSERT INTO memory_events (type, content, session_id, iteration_created, created_at)
			VALUES ('text_block', $1, $2, $3, CURRENT_TIMESTAMP)
		`, fmt.Sprintf("old reply %d", i), sid, i); err != nil {
			t.Fatalf("seed old event %d: %v", i, err)
		}
	}
	if err := th.conn.Exec(th.ctx, `
		INSERT INTO memory_events (type, content, session_id, iteration_created, created_at)
		VALUES ('user_message', 'the pending question', $1, $2, CURRENT_TIMESTAMP)
	`, sid, pastLimit+1); err != nil {
		t.Fatalf("seed pending user message: %v", err)
	}
}

// TestReadMemoryEventsWindowDeliversUnreadUserMessagePastLedgerLimit is the
// red-proof for the window fix: with >100 ledger rows, the newest UNREAD
// user_message must still be delivered to the planning run. Pre-fix the
// oldest-100 window starved it (it simply was not in the result); post-fix
// the window pins unread user messages ahead of the LIMIT cut.
func TestReadMemoryEventsWindowDeliversUnreadUserMessagePastLedgerLimit(t *testing.T) {
	th, err := newTestHarness(respondAlwaysLLM{})
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sid := "ctxwin-aaa1-1111-1111-a11111111111"
	seedLedgerPastWindowLimit(t, th, sid, 105)

	tx, err := th.conn.BeginTx(th.ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	memories, err := th.readMemoryEventsTx(th.ctx, tx, sid, 1)
	if err != nil {
		t.Fatalf("readMemoryEventsTx: %v", err)
	}

	if len(memories) == 0 {
		t.Fatal("readMemoryEventsTx returned no rows")
	}
	// The result is capped at 100 rows, but the pending question must be one
	// of them — it is the message turn 1 consumes and stamps.
	found := false
	for _, m := range memories {
		if m.Type == "user_message" && m.Content == "the pending question" {
			found = true
		}
	}
	if !found {
		t.Fatalf("pending user_message missing from the context window (%d rows, oldest-100): the planning run can never see or consume it — the requeue loop of S9 attempt7", len(memories))
	}
}

// TestRequeuedFollowupSettlesPastLedgerLimit is the deterministic settlement
// test (AC: sessions reach idle in bounded turns): a session past the ledger
// window limit with a pending message runs ONE planning turn, the turn
// consumes (stamps) the message, and the settle-time requeue check finds
// nothing left — the session idles instead of looping respond→requeue
// forever. Pre-fix the message was invisible to the run (window starvation),
// never stamped, and requeueArrivedUserMessages returned true after EVERY
// settle — the unbounded loop.
func TestRequeuedFollowupSettlesPastLedgerLimit(t *testing.T) {
	th, err := newTestHarness(respondAlwaysLLM{})
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sid := "ctxwin-bbb2-2222-2222-b22222222222"
	seedLedgerPastWindowLimit(t, th, sid, 105)

	result, err := th.RunInteractivePlanning(context.Background(), sid, DefaultPlanningConfig())
	if err != nil {
		t.Fatalf("planning run: %v", err)
	}
	if result == nil || result.Status != "success" {
		t.Fatalf("planning status = %v, want success", result)
	}

	// The turn consumed the pending message: it is stamped read.
	rows, err := th.conn.Query(th.ctx, `
		SELECT COUNT(*) AS cnt FROM display_modes dm
		JOIN memory_events me ON me.id = dm.memory_id
		WHERE me.session_id = $1 AND me.type = 'user_message'
	`, sid)
	if err != nil {
		t.Fatalf("query consumption stamp: %v", err)
	}
	if got := toInt(rows[0]["cnt"]); got != 1 {
		t.Fatalf("stamped user messages = %d, want 1 (the run must SEE and CONSUME the pending question past the window limit)", got)
	}

	// The settle-time requeue check finds nothing unconsumed: no follow-up
	// turn, the session is settled for grading.
	if requeued := th.requeueArrivedUserMessages(th.ctx, sid); requeued {
		t.Fatal("requeueArrivedUserMessages = true after the follow-up turn consumed the message — the respond→requeue loop would never settle")
	}
	if status := sessionStatus(t, th, sid); status != "idle" {
		t.Fatalf("session status = %q, want idle (settled)", status)
	}
}

// TestProviderShapeStreakSurvivesRequeueFlip pins the refuted-hypothesis
// invariant: the SCN-CONSENSUS-032 provider-shape parse streak lives in the
// persisted breaker row and is reset ONLY by a successful planning commit —
// a mid-turn arrival requeue (idle→thinking flip) and the restart it triggers
// must NOT reset the counter, so a persistently failing provider still
// escalates to terminal 'failed' in bounded turns even across requeues.
func TestProviderShapeStreakSurvivesRequeueFlip(t *testing.T) {
	th, err := newTestHarness(newMockLLM(minimalOutput()))
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sid := "ctxwin-ccc3-3333-3333-c33333333333"
	if err := th.conn.Exec(th.ctx, `
		INSERT INTO sessions (id, agent_name, model_id, status, trust_level, goal, iteration)
		VALUES ($1, 'streak-agent', 'test-model', 'idle', 'high', 'streak survival regression', 1)
	`, sid); err != nil {
		t.Fatalf("create session: %v", err)
	}
	if err := th.conn.Exec(th.ctx, `
		INSERT INTO memory_events (type, content, session_id, iteration_created, created_at)
		VALUES ('user_message', 'pending during streak', $1, 1, CURRENT_TIMESTAMP)
	`, sid); err != nil {
		t.Fatalf("seed user message: %v", err)
	}

	// Two consecutive shape failures: the persisted streak is 2.
	for i := 1; i <= 2; i++ {
		if _, runErr := th.handleLLMPlanningError(th.ctx, inactiveTx{}, sid, shapeParseError("hiccup")); runErr != nil {
			t.Fatalf("shape failure %d: %v", i, runErr)
		}
	}
	if count, _, exists := shapeBreakerRow(t, th, sid); !exists || count != 2 {
		t.Fatalf("after two shape failures: breaker count = %d exists = %v, want 2/true", count, exists)
	}

	// Back to idle (as a settle would leave it) so the requeue check applies.
	if err := th.conn.Exec(th.ctx, `UPDATE sessions SET status = 'idle' WHERE id = $1`, sid); err != nil {
		t.Fatalf("settle session to idle: %v", err)
	}

	// A mid-turn arrival requeue (the DF-CONSENSUS-084 idle→thinking flip)
	// must leave the streak untouched.
	if requeued := th.requeueArrivedUserMessages(th.ctx, sid); !requeued {
		t.Fatal("requeueArrivedUserMessages = false, want true (a queued message flips the session)")
	}
	if count, _, _ := shapeBreakerRow(t, th, sid); count != 2 {
		t.Fatalf("after the requeue flip: breaker count = %d, want 2 (requeues must NOT reset the escalation streak)", count)
	}
	if status := sessionStatus(t, th, sid); status != "thinking" {
		t.Fatalf("after the requeue flip: status = %q, want thinking", status)
	}
}
