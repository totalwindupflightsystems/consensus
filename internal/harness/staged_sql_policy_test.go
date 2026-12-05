// REVIEW-CONSENSUS-20261205-01: staged-SQL tier-policy bypass regression tests.
//
// The staged execution path (executeStagedEntry, CmdSQL) previously ran
// agent-staged SQL raw inside a SAVEPOINT with NO Sanitize, NO tier-policy
// enforcement, NO table whitelist, and NO secret injection — while the
// commit path (executeStatement) enforced all of them. These tests prove:
//
//  1. A staged statement the tier policy forbids at the session's trust
//     level is REJECTED on the staged path with the same "tier %s policy: …"
//     error the commit path produces (parity).
//  2. A permitted write (whitelisted table at an allowed trust level, or
//     DDL at Tier 3) still executes on the staged path.
//  3. A policy rejection never touches the transaction — it stays usable
//     and later permitted statements succeed.
package harness

import (
	"strings"
	"testing"

	"github.com/wojons/consensus/internal/db"
)

// beginStagedPolicyTx starts a test transaction with session context set.
func beginStagedPolicyTx(t *testing.T, th *testHarness, sessionID string) db.Tx {
	t.Helper()
	tx, err := th.conn.BeginTx(th.ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	_ = tx.SetSessionContext(th.ctx, sessionID)
	return tx
}

// stagedSQLEntry builds a CmdSQL staging entry for the given payload.
func stagedSQLEntry(sessionID, sql string) *StagingEntry {
	return &StagingEntry{
		SessionID:   sessionID,
		Turn:        1,
		Seq:         1,
		CmdType:     CmdSQL,
		Payload:     []byte(sql),
		Description: "REVIEW-CONSENSUS-20261205-01 regression",
		Status:      BufferStaged,
	}
}

// TestStagedSQL_TierPolicyParity_LowTrustDDL proves a low-trust (Tier 1)
// session cannot execute DDL on EITHER the staged path or the commit path,
// and both reject with the same "tier TIER_1 policy:" error shape.
func TestStagedSQL_TierPolicyParity_LowTrustDDL(t *testing.T) {
	th, err := newTestHarness(newMockLLM(minimalOutput()))
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("create test session: %v", err)
	}
	tx := beginStagedPolicyTx(t, th, sessionID)
	defer func() {
		if tx.IsActive() {
			_ = tx.Rollback()
		}
	}()

	stmt := "CREATE TABLE pwned (id INTEGER)"

	// Staged path: must be rejected by policy, not executed.
	_, stagedErr := th.executeStagedEntry(th.ctx, tx, stagedSQLEntry(sessionID, stmt), 1, "low")
	if stagedErr == nil {
		t.Fatal("staged path executed low-trust DDL — tier policy bypass still present")
	}
	if !strings.Contains(stagedErr.Error(), "tier TIER_1 policy:") {
		t.Errorf("staged error = %q, want it to contain %q", stagedErr.Error(), "tier TIER_1 policy:")
	}

	// Commit path: identical statement, identical trust level — must reject too.
	commitErr := th.executeStatement(th.ctx, tx, stmt, sessionID, "low")
	if commitErr == nil {
		t.Fatal("commit path executed low-trust DDL — unexpected")
	}
	if !strings.Contains(commitErr.Error(), "tier TIER_1 policy:") {
		t.Errorf("commit error = %q, want it to contain %q", commitErr.Error(), "tier TIER_1 policy:")
	}

	// Policy rejection happens before the SAVEPOINT — the tx never saw the
	// statement, so the table must not exist and the tx must stay usable.
	rows, qErr := tx.Query(th.ctx, "SELECT name FROM sqlite_master WHERE type='table' AND name='pwned'")
	if qErr != nil {
		t.Fatalf("query sqlite_master: %v", qErr)
	}
	if len(rows) != 0 {
		t.Error("low-trust DDL created table 'pwned' despite policy rejection")
	}
	if !tx.IsActive() {
		t.Error("transaction not active after policy rejection")
	}
}

// TestStagedSQL_TierPolicyParity_HighTrustNonWhitelistedWrite proves a
// high-trust (Tier 3) session is blocked from writing a non-whitelisted
// table on BOTH paths with the same "tier TIER_3 policy:" error.
func TestStagedSQL_TierPolicyParity_HighTrustNonWhitelistedWrite(t *testing.T) {
	th, err := newTestHarness(newMockLLM(minimalOutput()))
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("create test session: %v", err)
	}
	tx := beginStagedPolicyTx(t, th, sessionID)
	defer func() {
		if tx.IsActive() {
			_ = tx.Rollback()
		}
	}()

	stmt := "INSERT INTO system_credentials (id) VALUES (1)"

	_, stagedErr := th.executeStagedEntry(th.ctx, tx, stagedSQLEntry(sessionID, stmt), 1, "high")
	if stagedErr == nil {
		t.Fatal("staged path wrote to non-whitelisted table — tier policy bypass still present")
	}
	if !strings.Contains(stagedErr.Error(), "tier TIER_3 policy:") ||
		!strings.Contains(stagedErr.Error(), "unauthorized table") {
		t.Errorf("staged error = %q, want tier TIER_3 policy / unauthorized table", stagedErr.Error())
	}

	commitErr := th.executeStatement(th.ctx, tx, stmt, sessionID, "high")
	if commitErr == nil {
		t.Fatal("commit path wrote to non-whitelisted table — unexpected")
	}
	if !strings.Contains(commitErr.Error(), "tier TIER_3 policy:") ||
		!strings.Contains(commitErr.Error(), "unauthorized table") {
		t.Errorf("commit error = %q, want tier TIER_3 policy / unauthorized table", commitErr.Error())
	}
}

// TestStagedSQL_TierPolicyParity_MediumTrustRawWrite proves a medium-trust
// (Tier 2) session's non-parameterized write is rejected identically on the
// staged and commit paths.
func TestStagedSQL_TierPolicyParity_MediumTrustRawWrite(t *testing.T) {
	th, err := newTestHarness(newMockLLM(minimalOutput()))
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("create test session: %v", err)
	}
	tx := beginStagedPolicyTx(t, th, sessionID)
	defer func() {
		if tx.IsActive() {
			_ = tx.Rollback()
		}
	}()

	// Tier 2 requires $N placeholders; inline values are rejected.
	stmt := "INSERT INTO memory_events (type, content, session_id, iteration_created) VALUES ('text_block', 'raw', '" + sessionID + "', 1)"

	_, stagedErr := th.executeStagedEntry(th.ctx, tx, stagedSQLEntry(sessionID, stmt), 1, "medium")
	if stagedErr == nil {
		t.Fatal("staged path executed non-parameterized Tier 2 write — bypass still present")
	}
	if !strings.Contains(stagedErr.Error(), "tier TIER_2 policy:") {
		t.Errorf("staged error = %q, want it to contain %q", stagedErr.Error(), "tier TIER_2 policy:")
	}

	commitErr := th.executeStatement(th.ctx, tx, stmt, sessionID, "medium")
	if commitErr == nil {
		t.Fatal("commit path executed non-parameterized Tier 2 write — unexpected")
	}
	if !strings.Contains(commitErr.Error(), "tier TIER_2 policy:") {
		t.Errorf("commit error = %q, want it to contain %q", commitErr.Error(), "tier TIER_2 policy:")
	}
}

// TestStagedSQL_PermittedWriteExecutes proves a whitelisted write at an
// allowed trust level still executes on the staged path, inside the
// transaction, after passing the shared policy pipeline.
func TestStagedSQL_PermittedWriteExecutes(t *testing.T) {
	th, err := newTestHarness(newMockLLM(minimalOutput()))
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("create test session: %v", err)
	}
	tx := beginStagedPolicyTx(t, th, sessionID)
	defer func() {
		if tx.IsActive() {
			_ = tx.Rollback()
		}
	}()

	stmt := "INSERT INTO memory_events (type, content, session_id, iteration_created) VALUES ('text_block', 'permitted staged write', '" + sessionID + "', 1)"
	result, execErr := th.executeStagedEntry(th.ctx, tx, stagedSQLEntry(sessionID, stmt), 1, "high")
	if execErr != nil {
		t.Fatalf("staged path rejected a permitted whitelisted write: %v", execErr)
	}
	if result == nil || !strings.Contains(string(*result), `"ok"`) {
		t.Errorf("staged result = %v, want status ok", result)
	}

	// The write is visible inside the transaction.
	rows, qErr := tx.Query(th.ctx, "SELECT count(*) AS cnt FROM memory_events WHERE session_id = $1 AND content = 'permitted staged write'", sessionID)
	if qErr != nil {
		t.Fatalf("query memory_events: %v", qErr)
	}
	if len(rows) != 1 || toInt(rows[0]["cnt"]) != 1 {
		t.Errorf("permitted staged write not visible in tx: rows=%v", rows)
	}
	if !tx.IsActive() {
		t.Error("transaction not active after permitted staged write")
	}
}

// TestStagedSQL_DynamicTablePolicyConsistency proves the dynamic-table
// story is governed by ONE consistent policy on both paths: at Tier 3 the
// DDL that creates an agent table is allowed (staged and commit), while a
// later write to that agent-created table is authorized or rejected
// IDENTICALLY on both paths — both build their whitelist through
// security.NewTableWhitelist, so whatever the tier policy authorizes at
// commit time passes on the staged path too.
func TestStagedSQL_DynamicTablePolicyConsistency(t *testing.T) {
	th, err := newTestHarness(newMockLLM(minimalOutput()))
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("create test session: %v", err)
	}
	tx := beginStagedPolicyTx(t, th, sessionID)
	defer func() {
		if tx.IsActive() {
			_ = tx.Rollback()
		}
	}()

	// Tier 3 allows DDL: the agent may create its dynamic table on the
	// staged path (the SAVEPOINT isolates it; the tx stays usable).
	createStmt := "CREATE TABLE agent_scratch (id INTEGER)"
	if _, execErr := th.executeStagedEntry(th.ctx, tx, stagedSQLEntry(sessionID, createStmt), 1, "high"); execErr != nil {
		t.Fatalf("staged path rejected Tier 3 DDL (CREATE TABLE): %v", execErr)
	}
	rows, qErr := tx.Query(th.ctx, "SELECT name FROM sqlite_master WHERE type='table' AND name='agent_scratch'")
	if qErr != nil {
		t.Fatalf("query sqlite_master: %v", qErr)
	}
	if len(rows) != 1 {
		t.Fatal("staged CREATE TABLE did not create agent_scratch inside the tx")
	}

	// A write to the agent-created table: the whitelist (built fresh by both
	// paths via NewTableWhitelist) does not auto-register dynamic tables, so
	// BOTH paths must give the SAME verdict for the SAME statement.
	insertStmt := "INSERT INTO agent_scratch (id) VALUES (1)"
	_, stagedErr := th.executeStagedEntry(th.ctx, tx, stagedSQLEntry(sessionID, insertStmt), 1, "high")
	commitErr := th.executeStatement(th.ctx, tx, insertStmt, sessionID, "high")
	if (stagedErr == nil) != (commitErr == nil) {
		t.Fatalf("policy drift: staged err=%v, commit err=%v — dynamic-table verdicts must match", stagedErr, commitErr)
	}
	if stagedErr != nil && stagedErr.Error() != commitErr.Error() {
		t.Errorf("policy drift in error text: staged=%q commit=%q", stagedErr.Error(), commitErr.Error())
	}
	if !tx.IsActive() {
		t.Error("transaction not active after dynamic-table policy checks")
	}
}

// TestStagedSQL_PolicyRejectionLeavesTxUsable proves that after a staged
// statement is rejected by policy, the transaction remains fully usable: a
// subsequent permitted staged statement executes and commits.
func TestStagedSQL_PolicyRejectionLeavesTxUsable(t *testing.T) {
	th, err := newTestHarness(newMockLLM(minimalOutput()))
	if err != nil {
		t.Fatalf("create test harness: %v", err)
	}
	defer th.close()

	sessionID, err := th.createTestSession()
	if err != nil {
		t.Fatalf("create test session: %v", err)
	}
	tx := beginStagedPolicyTx(t, th, sessionID)
	defer func() {
		if tx.IsActive() {
			_ = tx.Rollback()
		}
	}()

	// Rejected: low-trust DDL.
	if _, execErr := th.executeStagedEntry(th.ctx, tx, stagedSQLEntry(sessionID, "DROP TABLE memory_events"), 1, "low"); execErr == nil {
		t.Fatal("staged path executed low-trust DROP TABLE — bypass still present")
	}
	if !tx.IsActive() {
		t.Fatal("transaction died after policy rejection")
	}

	// Permitted: high-trust whitelisted write in the SAME transaction.
	okStmt := "INSERT INTO memory_events (type, content, session_id, iteration_created) VALUES ('text_block', 'post-rejection write', '" + sessionID + "', 1)"
	if _, execErr := th.executeStagedEntry(th.ctx, tx, stagedSQLEntry(sessionID, okStmt), 1, "high"); execErr != nil {
		t.Fatalf("permitted staged write after rejection failed: %v", execErr)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit after rejection+permitted write: %v", err)
	}

	// Visible after commit on the main connection.
	rows, qErr := th.conn.Query(th.ctx, "SELECT count(*) AS cnt FROM memory_events WHERE session_id = $1 AND content = 'post-rejection write'", sessionID)
	if qErr != nil {
		t.Fatalf("query memory_events: %v", qErr)
	}
	if len(rows) != 1 || toInt(rows[0]["cnt"]) != 1 {
		t.Errorf("post-rejection write not committed: rows=%v", rows)
	}
}
