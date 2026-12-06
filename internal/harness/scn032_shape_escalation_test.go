// Package harness: SCN-CONSENSUS-032 regression tests.
//
// A provider that persistently returns reasoning_content-shaped output (empty
// content, CoT only) makes every AgentOutput parse fail. SCN-CONSENSUS-030
// made those failures breaker-free so transient shape noise cannot pause a
// soak session — but that also made the failure UNBOUNDED: the planning path
// reset the session to 'thinking' on every failure, the heartbeat re-claimed
// it, turn 1 re-ran, and the session never reached a terminal state (attempt6
// evidence: sessions 2/4/5 stayed 'planning' for the whole 3600s window,
// thousands of "promoted reasoning_content (last-resort) parse AgentOutput
// JSON" warnings each).
//
// The bounded escalation: consecutive provider-shape parse failures persist a
// provider_shape_parse breaker counter; below the threshold the session still
// retries (SCN-030 transient tolerance preserved); when the threshold is
// reached the session is driven TERMINAL — status 'failed' carrying the parse
// reason in audit_logs (planning path) or the task marked 'failed'
// (executor path) — instead of re-entering turn 1 forever. A successful
// planning commit resets the streak.
//
// axiom:trace task=SCN-CONSENSUS-032 test=internal/harness/scn032_shape_escalation_test.go
package harness

import (
	"context"
	"strings"
	"testing"
)

// shapeBreakerRow reads the persisted provider-shape breaker row.
func shapeBreakerRow(t *testing.T, th *testHarness, sessionID string) (count int, tripped bool, exists bool) {
	t.Helper()
	rows, err := th.conn.Query(th.ctx,
		`SELECT current_count, tripped_at FROM agent_circuit_breakers WHERE session_id = $1 AND breaker_type = $2`,
		sessionID, string(BreakerProviderShape))
	if err != nil {
		t.Fatalf("provider-shape breaker row query: %v", err)
	}
	if len(rows) == 0 {
		return 0, false, false
	}
	tripped = rows[0]["tripped_at"] != nil
	return toInt(rows[0]["current_count"]), tripped, true
}

// auditHasEscalationReason checks the audit trail carries the terminal
// escalation reason (the shape parse error the soak grader reads as
// terminal-failure-with-reason).
func auditHasEscalationReason(t *testing.T, th *testHarness, sessionID string) bool {
	t.Helper()
	rows, err := th.conn.Query(th.ctx,
		`SELECT error_message FROM audit_logs WHERE session_id = $1`, sessionID)
	if err != nil {
		t.Fatalf("audit query: %v", err)
	}
	for _, row := range rows {
		if row["error_message"] != nil {
			msg := toString(row["error_message"])
			if strings.Contains(msg, "parse AgentOutput JSON") && strings.Contains(msg, "provider-shape parse failures") {
				return true
			}
		}
	}
	return false
}

// TestSCN032_PlanningShapeFailuresEscalateToTerminal: repeated promoted
// reasoning_content parse failures on the planning path must drive the
// session to a TERMINAL 'failed' status (with the reason in audit_logs)
// instead of re-entering turn 1 forever. Below the threshold the session
// still retries via 'thinking' (SCN-030 transient tolerance).
func TestSCN032_PlanningShapeFailuresEscalateToTerminal(t *testing.T) {
	th, err := newTestHarness(newMockLLM(minimalOutput()))
	if err != nil {
		t.Fatalf("failed to create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("failed to create test session: %v", err)
	}

	threshold := th.maxProviderShapeParseRetries()
	if threshold < 2 {
		t.Fatalf("provider-shape retry threshold = %d, want >= 2 for a bounded retry", threshold)
	}

	// Failures below the threshold: retry via 'thinking', counter persists.
	for i := 1; i < threshold; i++ {
		result, runErr := th.handleLLMPlanningError(th.ctx, inactiveTx{}, sessionID, shapeParseError("reasoning-only output"))
		if runErr != nil {
			t.Fatalf("shape failure %d: unexpected Go error: %v", i, runErr)
		}
		if result.Status != "error" {
			t.Fatalf("shape failure %d: expected status 'error', got %q", i, result.Status)
		}
		if status := sessionStatus(t, th, sessionID); status != "thinking" {
			t.Fatalf("shape failure %d (< threshold): session status = %q, want 'thinking' retry", i, status)
		}
		if count, tripped, _ := shapeBreakerRow(t, th, sessionID); count != i || tripped {
			t.Fatalf("shape failure %d: provider-shape breaker count = %d tripped = %v, want count=%d not tripped", i, count, tripped, i)
		}
	}

	// The threshold failure: TERMINAL 'failed', never 'thinking' again.
	result, runErr := th.handleLLMPlanningError(th.ctx, inactiveTx{}, sessionID, shapeParseError("promoted reasoning_content (last-resort)"))
	if runErr != nil {
		t.Fatalf("shape failure at threshold: unexpected Go error: %v", runErr)
	}
	if result.Status != "error" {
		t.Fatalf("shape failure at threshold: expected status 'error', got %q", result.Status)
	}
	if status := sessionStatus(t, th, sessionID); status != "failed" {
		t.Fatalf("shape failure at threshold: session status = %q, want terminal 'failed' (SCN-CONSENSUS-032)", status)
	}
	if _, tripped, exists := shapeBreakerRow(t, th, sessionID); !exists || !tripped {
		t.Fatalf("provider-shape breaker must be persisted as tripped at the threshold (exists=%v tripped=%v)", exists, tripped)
	}
	if !auditHasEscalationReason(t, th, sessionID) {
		t.Error("terminal escalation must carry the parse reason in audit_logs")
	}

	// A later shape failure must NOT resurrect the failed session into the
	// retry loop.
	if _, runErr := th.handleLLMPlanningError(th.ctx, inactiveTx{}, sessionID, shapeParseError("still reasoning-only")); runErr != nil {
		t.Fatalf("post-terminal shape failure: unexpected Go error: %v", runErr)
	}
	if status := sessionStatus(t, th, sessionID); status != "failed" {
		t.Fatalf("post-terminal shape failure: session status = %q, want still 'failed'", status)
	}
}

// TestSCN032_SuccessResetsShapeStreak: a successful planning commit clears the
// provider-shape counter, so a session that occasionally sees one shape hiccup
// between good turns never accumulates a stale streak.
func TestSCN032_SuccessResetsShapeStreak(t *testing.T) {
	th, err := newTestHarness(newMockLLM(minimalOutput()))
	if err != nil {
		t.Fatalf("failed to create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("failed to create test session: %v", err)
	}

	for i := 1; i <= 2; i++ {
		if _, runErr := th.handleLLMPlanningError(th.ctx, inactiveTx{}, sessionID, shapeParseError("hiccup")); runErr != nil {
			t.Fatalf("shape failure %d: unexpected Go error: %v", i, runErr)
		}
	}
	if count, _, exists := shapeBreakerRow(t, th, sessionID); !exists || count != 2 {
		t.Fatalf("after two shape failures: breaker count = %d exists = %v, want 2/true", count, exists)
	}

	// Successful planning commit — the streak resets.
	th.resetProviderShapeParse(th.ctx, sessionID)
	if count, _, exists := shapeBreakerRow(t, th, sessionID); exists && count != 0 {
		t.Fatalf("after success reset: breaker count = %d, want 0", count)
	}

	// Two more failures: the streak restarts, session still retrying.
	for i := 1; i <= 2; i++ {
		if _, runErr := th.handleLLMPlanningError(th.ctx, inactiveTx{}, sessionID, shapeParseError("hiccup again")); runErr != nil {
			t.Fatalf("post-reset shape failure %d: unexpected Go error: %v", i, runErr)
		}
	}
	if status := sessionStatus(t, th, sessionID); status != "thinking" {
		t.Fatalf("post-reset shape failures must stay below the escalation threshold, session status = %q, want 'thinking'", status)
	}
}

// TestSCN032_ExecutorShapeFailuresTerminateTask: on the executor path a
// persistent provider-shape parse failure must eventually mark the claimed
// task 'failed' (terminal) instead of requeueing it to 'pending' forever.
// The session must not be paused on the early retries (SCN-030 preserved).
func TestSCN032_ExecutorShapeFailuresTerminateTask(t *testing.T) {
	th, err := newTestHarness(failingMockLLM(shapeParseError("reasoning-only output")))
	if err != nil {
		t.Fatalf("failed to create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("failed to create test session: %v", err)
	}
	taskID := "task-scn032-exec"
	if err := th.conn.Exec(th.ctx, `
		INSERT INTO tasks (id, session_id, title, description, status)
		VALUES ($1, $2, 'Shape escalation task', 'Persistent shape failures must terminate the task', 'in_progress')
	`, taskID, sessionID); err != nil {
		t.Fatalf("failed to insert in_progress task: %v", err)
	}

	threshold := th.maxProviderShapeParseRetries()

	// Below the threshold: requeue to 'pending' for retry (SCN-030).
	for i := 1; i < threshold; i++ {
		if _, runErr := th.RunAgentIteration(context.Background(), sessionID); runErr != nil {
			t.Fatalf("iteration %d: unexpected Go error: %v", i, runErr)
		}
		if status := th.taskStatusFor(t, taskID); status != "pending" {
			t.Fatalf("iteration %d (< threshold): task status = %q, want 'pending' retry", i, status)
		}
		if status := sessionStatus(t, th, sessionID); status == "paused" {
			t.Fatalf("iteration %d: session paused on provider-shape parse failure", i)
		}
	}

	// The threshold iteration: the task reaches a terminal 'failed' status.
	if _, runErr := th.RunAgentIteration(context.Background(), sessionID); runErr != nil {
		t.Fatalf("iteration at threshold: unexpected Go error: %v", runErr)
	}
	if status := th.taskStatusFor(t, taskID); status != "failed" {
		t.Fatalf("iteration at threshold: task status = %q, want terminal 'failed' (SCN-CONSENSUS-032)", status)
	}
	if _, tripped, exists := shapeBreakerRow(t, th, sessionID); !exists || !tripped {
		t.Fatalf("provider-shape breaker must be tripped at the threshold (exists=%v tripped=%v)", exists, tripped)
	}
	if !auditHasParseFailure(t, th, sessionID) {
		t.Error("executor escalation must keep the parse failure observable in the audit log")
	}
}
