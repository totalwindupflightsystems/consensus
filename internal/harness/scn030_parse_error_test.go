// Package harness: SCN-CONSENSUS-030 regression tests.
//
// Provider-shape LLM parse failures (empty / non-JSON content) must NOT
// increment the consecutive-errors circuit breaker — soak sessions must
// survive transient provider shape noise without reaching status 'paused'.
// Genuine repeated hard failures (3 consecutive) must still trip the breaker
// and pause the session. Parse failures stay observable via the audit log.
//
// axiom:trace task=SCN-CONSENSUS-030 test=internal/harness/scn030_parse_error_test.go
package harness

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/wojons/consensus/internal/db"
)

// shapeParseError builds a ProviderShapeError the same way the LLM client
// surfaces wrap their AgentOutput decode failures.
func shapeParseError(content string) *ProviderShapeError {
	return &ProviderShapeError{
		Source: "openai",
		Raw:    content,
		Err:    fmt.Errorf("invalid character 'p' looking for beginning of value"),
	}
}

// TestProviderShapeParse_Classification verifies the errors.As classifier:
// provider-shape parse errors (including wrapped ones) are recognized; plain
// infrastructure failures are not.
func TestProviderShapeParse_Classification(t *testing.T) {
	if !IsProviderShapeParse(shapeParseError("{\"broken\"")) {
		t.Error("ProviderShapeError should be classified as provider-shape")
	}
	wrapped := fmt.Errorf("llm call failed: %w", shapeParseError("hello prose"))
	if !IsProviderShapeParse(wrapped) {
		t.Error("wrapped ProviderShapeError should be classified as provider-shape")
	}
	for _, err := range []error{
		errors.New("llm: http 429: rate limited"),
		errors.New("connection refused"),
		context.DeadlineExceeded,
	} {
		if IsProviderShapeParse(err) {
			t.Errorf("genuine failure %v must NOT be classified as provider-shape", err)
		}
	}
}

// breakerRow reads the persisted consecutive-errors breaker row.
func breakerRow(t *testing.T, th *testHarness, sessionID string) (count int, tripped bool, exists bool) {
	t.Helper()
	rows, err := th.conn.Query(th.ctx,
		`SELECT current_count, tripped_at FROM agent_circuit_breakers WHERE session_id = $1 AND breaker_type = $2`,
		sessionID, string(BreakerConsecutiveErrors))
	if err != nil {
		t.Fatalf("breaker row query: %v", err)
	}
	if len(rows) == 0 {
		return 0, false, false
	}
	tripped = rows[0]["tripped_at"] != nil
	return toInt(rows[0]["current_count"]), tripped, true
}

// sessionStatus reads sessions.status.
func sessionStatus(t *testing.T, th *testHarness, sessionID string) string {
	t.Helper()
	rows, err := th.conn.Query(th.ctx, `SELECT status FROM sessions WHERE id = $1`, sessionID)
	if err != nil || len(rows) == 0 {
		t.Fatalf("session status query: %v", err)
	}
	return toString(rows[0]["status"])
}

// auditHasParseFailure checks the audit trail recorded the parse failure.
func auditHasParseFailure(t *testing.T, th *testHarness, sessionID string) bool {
	t.Helper()
	rows, err := th.conn.Query(th.ctx,
		`SELECT error_message FROM audit_logs WHERE session_id = $1`, sessionID)
	if err != nil {
		t.Fatalf("audit query: %v", err)
	}
	for _, row := range rows {
		if row["error_message"] != nil && strings.Contains(toString(row["error_message"]), "parse AgentOutput JSON") {
			return true
		}
	}
	return false
}

// TestSCN030_ParseFailuresDoNotTripBreaker_RunAgentIteration: consecutive
// provider-shape parse failures on the task-claim path (handleLLMError) must
// leave the consecutive-ERRORS breaker counter untouched and the session
// unpaused, and must keep the failure observable in the audit log.
// SCN-CONSENSUS-032 bounds the retry: only the iterations BELOW the
// provider-shape threshold stay 'pending'; at the threshold the task is
// driven terminal 'failed' (covered by scn032_shape_escalation_test.go) —
// this test asserts the below-threshold behavior only.
func TestSCN030_ParseFailuresDoNotTripBreaker_RunAgentIteration(t *testing.T) {
	th, err := newTestHarness(failingMockLLM(shapeParseError("I am prose, not JSON")))
	if err != nil {
		t.Fatalf("failed to create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("failed to create test session: %v", err)
	}

	// Simulate a claimed task so RunAgentIteration routes into handleLLMError.
	taskID := "task-scn030-parse"
	if err := th.conn.Exec(th.ctx, `
		INSERT INTO tasks (id, session_id, title, description, status)
		VALUES ($1, $2, 'Parse breaker task', 'Provider-shape parse failures must not trip the breaker', 'in_progress')
	`, taskID, sessionID); err != nil {
		t.Fatalf("failed to insert in_progress task: %v", err)
	}

	for i := 1; i < th.maxProviderShapeParseRetries(); i++ {
		result, runErr := th.RunAgentIteration(context.Background(), sessionID)
		if runErr != nil {
			t.Fatalf("iteration %d: unexpected Go error: %v", i, runErr)
		}
		if result.Status != "error" {
			t.Fatalf("iteration %d: expected status 'error', got %q", i, result.Status)
		}

		count, tripped, exists := breakerRow(t, th, sessionID)
		if exists {
			t.Fatalf("iteration %d: breaker row exists (count=%d tripped=%v) — parse failure was counted", i, count, tripped)
		}
		if status := sessionStatus(t, th, sessionID); status == "paused" {
			t.Fatalf("iteration %d: session paused on provider-shape parse failure", i)
		}
		if status := th.taskStatusFor(t, taskID); status != "pending" {
			t.Fatalf("iteration %d: task status = %q, want 'pending' for retry", i, status)
		}
	}

	if !auditHasParseFailure(t, th, sessionID) {
		t.Error("parse failures must remain observable in the audit log")
	}
}

// taskStatusFor reads tasks.status for a task id.
func (th *testHarness) taskStatusFor(t *testing.T, taskID string) string {
	t.Helper()
	rows, err := th.conn.Query(th.ctx, `SELECT status FROM tasks WHERE id = $1`, taskID)
	if err != nil || len(rows) == 0 {
		t.Fatalf("task status query: %v", err)
	}
	return toString(rows[0]["status"])
}

// TestSCN030_GenuineFailuresStillTripBreaker_RunAgentIteration: the counter-test.
// Three consecutive genuine failures still increment, trip, and pause.
func TestSCN030_GenuineFailuresStillTripBreaker_RunAgentIteration(t *testing.T) {
	th, err := newTestHarness(failingMockLLM(errors.New("repeated provider failure")))
	if err != nil {
		t.Fatalf("failed to create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("failed to create test session: %v", err)
	}
	if err := th.conn.Exec(th.ctx, `
		INSERT INTO tasks (id, session_id, title, description, status)
		VALUES ('task-scn030-genuine', $1, 'Genuine breaker task', 'Genuine failures still trip the breaker', 'in_progress')
	`, sessionID); err != nil {
		t.Fatalf("failed to insert in_progress task: %v", err)
	}

	for i := 1; i <= 3; i++ {
		if _, runErr := th.RunAgentIteration(context.Background(), sessionID); runErr != nil {
			t.Fatalf("iteration %d: unexpected Go error: %v", i, runErr)
		}
	}

	count, tripped, exists := breakerRow(t, th, sessionID)
	if !exists || !tripped {
		t.Fatalf("genuine failures must trip the breaker (exists=%v tripped=%v count=%d)", exists, tripped, count)
	}
	if status := sessionStatus(t, th, sessionID); status != "paused" {
		t.Fatalf("session status = %q, want 'paused' after breaker trip", status)
	}
}

// inactiveTx is a no-op db.Tx for direct handleLLMPlanningError calls.
type inactiveTx struct{}

func (inactiveTx) Exec(context.Context, string, ...any) error              { return nil }
func (inactiveTx) Query(context.Context, string, ...any) ([]db.Row, error) { return nil, nil }
func (inactiveTx) QueryRow(context.Context, string, ...any) (db.Row, error) {
	return nil, errors.New("not used")
}
func (inactiveTx) SetSessionContext(context.Context, string) error { return nil }
func (inactiveTx) Commit() error                                   { return nil }
func (inactiveTx) Rollback() error                                 { return nil }
func (inactiveTx) IsActive() bool                                  { return false }

// TestSCN030_ParseFailuresDoNotTripBreaker_PlanningPath: on the planning path
// (handleLLMPlanningError) provider-shape parse failures must keep the session
// retrying (never 'paused', never counted toward the consecutive-errors
// breaker), while three genuine failures trip the breaker and pause the
// session. SCN-CONSENSUS-032 bounds the shape retry itself: past the
// provider-shape threshold the session goes terminal 'failed' (covered by
// scn032_shape_escalation_test.go) — never 'paused', so this test's assertions
// hold across the whole loop.
func TestSCN030_ParseFailuresDoNotTripBreaker_PlanningPath(t *testing.T) {
	th, err := newTestHarness(newMockLLM(minimalOutput()))
	if err != nil {
		t.Fatalf("failed to create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("failed to create test session: %v", err)
	}

	// Five provider-shape parse failures: never paused, breaker never counted.
	for i := 1; i <= 5; i++ {
		result, runErr := th.handleLLMPlanningError(th.ctx, inactiveTx{}, sessionID, shapeParseError("not json at all"))
		if runErr != nil {
			t.Fatalf("parse failure %d: unexpected Go error: %v", i, runErr)
		}
		if result.Status != "error" {
			t.Fatalf("parse failure %d: expected status 'error', got %q", i, result.Status)
		}
		if _, _, exists := breakerRow(t, th, sessionID); exists {
			t.Fatalf("parse failure %d: breaker row exists — counted on the planning path", i)
		}
		if status := sessionStatus(t, th, sessionID); status == "paused" {
			t.Fatalf("parse failure %d: session paused on the planning path", i)
		}
	}

	// Three genuine failures: the breaker trips and pauses the session.
	for i := 1; i <= 3; i++ {
		if _, runErr := th.handleLLMPlanningError(th.ctx, inactiveTx{}, sessionID, errors.New("provider outage")); runErr != nil {
			t.Fatalf("genuine failure %d: unexpected Go error: %v", i, runErr)
		}
	}
	count, tripped, exists := breakerRow(t, th, sessionID)
	if !exists || !tripped {
		t.Fatalf("genuine failures must trip the breaker on the planning path (exists=%v tripped=%v count=%d)", exists, tripped, count)
	}
	if status := sessionStatus(t, th, sessionID); status != "paused" {
		t.Fatalf("session status = %q, want 'paused' after planning-path breaker trip", status)
	}
}
