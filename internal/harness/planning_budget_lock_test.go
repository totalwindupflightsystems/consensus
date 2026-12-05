package harness

import (
	"context"
	"fmt"
	"testing"

	"github.com/wojons/consensus/internal/billing"
)

// A budget pause must release its planning writer before the pool updates the
// session and before deferred usage accounting starts another transaction.
func TestPlanningBudgetPauseReleasesWriter(t *testing.T) {
	llm := &blockingLLM{calls: map[string]int{}}
	th, err := newTestHarness(llm)
	if err != nil {
		t.Fatal(err)
	}
	defer th.close()
	th.BillingTracker = billing.NewTracker(th.conn)
	const n = 5
	for i := 0; i < n; i++ {
		sid := fmt.Sprintf("budget-lock-%d", i)
		if err := th.conn.Exec(th.ctx, `INSERT INTO sessions (id, agent_name, model_id, status, trust_level, goal, iteration, budget_limit_cents) VALUES ($1, $2, 'test-model', 'thinking', 'high', 'budget lock', 1, 1)`, sid, sid); err != nil {
			t.Fatal(err)
		}
		if err := th.conn.Exec(th.ctx, `INSERT INTO memory_events (type, content, session_id, iteration_created, created_at) VALUES ('user_message', 'question', $1, 1, CURRENT_TIMESTAMP)`, sid); err != nil {
			t.Fatal(err)
		}
		th.BillingTracker.RecordBilling(th.ctx, sid, 1, "test-model", "cognition", 1, 1, 0, 0, 0.02)
	}
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			_, err := th.RunInteractivePlanning(context.Background(), fmt.Sprintf("budget-lock-%d", i), DefaultPlanningConfig())
			errs <- err
		}(i)
	}
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Errorf("planning: %v", err)
		}
	}
	for i := 0; i < n; i++ {
		sid := fmt.Sprintf("budget-lock-%d", i)
		row, err := th.conn.QueryRow(th.ctx, `SELECT status, tokens_used_in FROM sessions WHERE id = $1`, sid)
		if err != nil {
			t.Fatal(err)
		}
		if got := toString(row["status"]); got != "paused" {
			t.Errorf("%s status = %s, want paused", sid, got)
		}
		if got := toInt64(row["tokens_used_in"]); got < 1 {
			t.Errorf("%s usage not recorded", sid)
		}
	}
}
