// SCN-CONSENSUS-035 — agent-authored audit_logs.result domain mapping.
//
// Soak scn-033-034-20261207, session 1167b81d, iteration 141: a
// memory_state_change INSERT INTO audit_logs carried result='ok' and the
// CHECK constraint (result IN ('committed','rolled_back')) terminal-failed
// the session. Fix: the SQL policy layer (prepareStatementForExecution —
// shared by commit and staged paths) maps the result literal into the
// schema domain before execution. These tests pin:
//   - the mapping transform's exact behaviour (unit),
//   - the red arm: the raw result='ok' INSERT really fails the CHECK,
//   - the full executor path (RunAgentIteration → executeInTransaction),
//   - the full planning commit path (RunInteractivePlanning → ActionCommit).

package harness

import (
	"strings"
	"testing"
)

// scn035SoakInsert reproduces the live failing statement shape (result='ok').
func scn035SoakInsert(sessionID string) string {
	return `INSERT INTO audit_logs (session_id, iteration, monologue, sql_executed, result) VALUES ('` +
		sessionID + `', 141, 'Soak turn 2: staged ops succeeded, staging health marker and committing briefly.', 'SELECT 1', 'ok')`
}

const scn035AgentMonologue = "Soak turn 2: staged ops succeeded, staging health marker and committing briefly."

// ============================================================================
// Unit: mapAuditLogResultDomain
// ============================================================================

func TestSCN035_MapAuditResultDomain(t *testing.T) {
	cases := []struct {
		name        string
		in          string
		want        string
		wantChanged bool
	}{
		{
			name:        "soak live shape: result='ok' mapped to committed",
			in:          scn035SoakInsert("sess-1"),
			want:        `INSERT INTO audit_logs (session_id, iteration, monologue, sql_executed, result) VALUES ('sess-1', 141, 'Soak turn 2: staged ops succeeded, staging health marker and committing briefly.', 'SELECT 1', 'committed')`,
			wantChanged: true,
		},
		{
			name:        "canonical committed untouched",
			in:          `INSERT INTO audit_logs (result) VALUES ('committed')`,
			want:        `INSERT INTO audit_logs (result) VALUES ('committed')`,
			wantChanged: false,
		},
		{
			name:        "canonical rolled_back untouched",
			in:          `INSERT INTO audit_logs (result) VALUES ('rolled_back')`,
			want:        `INSERT INTO audit_logs (result) VALUES ('rolled_back')`,
			wantChanged: false,
		},
		{
			name:        "success synonym 'success' mapped",
			in:          `INSERT INTO audit_logs (monologue, result) VALUES ('done', 'SUCCESS')`,
			want:        `INSERT INTO audit_logs (monologue, result) VALUES ('done', 'committed')`,
			wantChanged: true,
		},
		{
			name:        "failure synonym 'failed' mapped to rolled_back",
			in:          `INSERT INTO audit_logs (result, monologue) VALUES ('failed', 'it broke')`,
			want:        `INSERT INTO audit_logs (result, monologue) VALUES ('rolled_back', 'it broke')`,
			wantChanged: true,
		},
		{
			name:        "unrecognised value conservatively mapped to rolled_back",
			in:          `INSERT INTO audit_logs (result) VALUES ('bananas')`,
			want:        `INSERT INTO audit_logs (result) VALUES ('rolled_back')`,
			wantChanged: true,
		},
		{
			name:        "schema-qualified table mapped",
			in:          `insert into main.audit_logs (result) values ('ok')`,
			want:        `insert into main.audit_logs (result) values ('committed')`,
			wantChanged: true,
		},
		{
			name:        "literal with doubled-quote escape parses; unrecognised content maps conservatively",
			in:          `INSERT INTO audit_logs (result) VALUES ('it''s ok')`,
			want:        `INSERT INTO audit_logs (result) VALUES ('rolled_back')`,
			wantChanged: true,
		},
		{
			name:        "non-audit insert untouched",
			in:          `INSERT INTO memory_events (session_id) VALUES ('ok')`,
			want:        `INSERT INTO memory_events (session_id) VALUES ('ok')`,
			wantChanged: false,
		},
		{
			name:        "audit insert without result column untouched",
			in:          `INSERT INTO audit_logs (monologue) VALUES ('ok')`,
			want:        `INSERT INTO audit_logs (monologue) VALUES ('ok')`,
			wantChanged: false,
		},
		{
			name:        "non-literal result value left for the database",
			in:          `INSERT INTO audit_logs (result) VALUES ($1)`,
			want:        `INSERT INTO audit_logs (result) VALUES ($1)`,
			wantChanged: false,
		},
		{
			name:        "non-insert statement untouched",
			in:          `UPDATE audit_logs SET result = 'ok' WHERE id = 1`,
			want:        `UPDATE audit_logs SET result = 'ok' WHERE id = 1`,
			wantChanged: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := mapAuditLogResultDomain(tc.in)
			if got != tc.want {
				t.Errorf("mapAuditLogResultDomain()\n in  = %q\n got = %q\nwant = %q", tc.in, got, tc.want)
			}
			if changed != tc.wantChanged {
				t.Errorf("mapAuditLogResultDomain() changed = %v, want %v", changed, tc.wantChanged)
			}
		})
	}
}

// Premise (red arm): the raw result='ok' INSERT really violates the CHECK —
// if it ever executes cleanly, this regression no longer pins the defect.
func TestSCN035_Premise_ResultOKFailsRawExec(t *testing.T) {
	th, err := newTestHarness(newMockLLM(minimalOutput()))
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("create test session: %v", err)
	}

	tx, err := th.conn.BeginTx(th.ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	rawErr := tx.Exec(th.ctx, scn035SoakInsert(sessionID))
	if rawErr == nil {
		t.Fatal("premise failed: result='ok' INSERT executed cleanly — " +
			"it no longer reproduces the CHECK constraint defect")
	}
	t.Logf("premise holds: raw exec failed with %v", rawErr)
}

// The binding regression: an agent-authored memory_state_change carrying
// result='ok' must commit through the executor transaction path with NO
// 'CHECK constraint failed' error, and the stored audit row must carry the
// mapped canonical value 'committed'.
func TestSCN035_ResultOKMemoryStateChangeCommitsViaExecutorPath(t *testing.T) {
	output := &AgentOutput{
		InternalMonologue:  "Recording the soak turn outcome.",
		MemoryStateChanges: []string{"PLACEHOLDER"},
		SystemActions:      []string{},
	}
	th, err := newTestHarness(newMockLLM(output))
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("create test session: %v", err)
	}
	output.MemoryStateChanges = []string{scn035SoakInsert(sessionID)}

	result, err := th.RunAgentIteration(th.ctx, sessionID)
	if err != nil {
		t.Fatalf("RunAgentIteration returned Go error: %v", err)
	}
	if result.Status != "success" {
		t.Fatalf("result.Status = %q, want success (error injected: %v)", result.Status, result.ErrorInjected)
	}
	if strings.Contains(result.ErrorInjected, "CHECK constraint failed") {
		t.Fatalf("CHECK constraint failure surfaced: %s", result.ErrorInjected)
	}

	rows, err := th.conn.Query(th.ctx,
		`SELECT result FROM audit_logs WHERE session_id = $1 AND monologue = $2`,
		sessionID, scn035AgentMonologue)
	if err != nil {
		t.Fatalf("read audit row: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("agent-authored audit row not found after commit")
	}
	if got := toString(rows[0]["result"]); got != "committed" {
		t.Errorf("stored audit result = %q, want 'committed' (mapped from 'ok')", got)
	}
}

// Same statement through the planning commit path
// (RunInteractivePlanning → ActionCommit → applyMemoryStateChanges).
func TestSCN035_ResultOKMemoryStateChangeCommitsViaPlanningPath(t *testing.T) {
	output := &AgentOutput{
		InternalMonologue:  "Staging the health marker.",
		MemoryStateChanges: []string{"PLACEHOLDER"},
		SystemActions:      []string{"commit"},
	}
	th, err := newTestHarness(newMockLLM(output))
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("create test session: %v", err)
	}
	output.MemoryStateChanges = []string{scn035SoakInsert(sessionID)}

	if err := th.conn.Exec(th.ctx, `UPDATE sessions SET status = 'thinking' WHERE id = $1`, sessionID); err != nil {
		t.Fatalf("set thinking: %v", err)
	}

	cfg := DefaultPlanningConfig()
	cfg.MaxTurns = 2
	cfg.AutoCommitOnMax = true

	result, err := th.RunInteractivePlanning(th.ctx, sessionID, cfg)
	if err != nil {
		t.Fatalf("RunInteractivePlanning returned Go error: %v", err)
	}
	if result == nil || result.Status != "success" {
		status := "<nil>"
		if result != nil {
			status = result.Status
		}
		t.Fatalf("result status = %q, want success", status)
	}

	// The commit settled the session idle and the audit row landed canonical.
	rows, err := th.conn.Query(th.ctx,
		`SELECT result FROM audit_logs WHERE session_id = $1 AND monologue = $2`,
		sessionID, scn035AgentMonologue)
	if err != nil {
		t.Fatalf("read audit row: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("agent-authored audit row not found after planning commit")
	}
	if got := toString(rows[0]["result"]); got != "committed" {
		t.Errorf("stored audit result = %q, want 'committed' (mapped from 'ok')", got)
	}

	statusRows, err := th.conn.Query(th.ctx, `SELECT status FROM sessions WHERE id = $1`, sessionID)
	if err != nil || len(statusRows) == 0 {
		t.Fatalf("read session status: %v", err)
	}
	if status := toString(statusRows[0]["status"]); status != "idle" {
		t.Errorf("session status = %q, want idle (commit did not settle cleanly)", status)
	}
}
