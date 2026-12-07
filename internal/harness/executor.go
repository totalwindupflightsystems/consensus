// Package harness: agent iteration executor (SPEC-008 core loop).
//
// The executor runs the full iteration cycle:
//  1. Read context from DB
//  2. Send Markdown + system prompt to LLM
//  3. Parse JSON response
//  4. Execute SQL in a transaction
//  5. Save audit + snapshot
//
// Reactive context truncation (§11 of SPEC-002): catches LLM 400 context-limit
// errors, truncates the largest context event, and retries with instructions
// for the agent to use chunking or semantic search.
//
// Page-fault handler (load_memory_event, §4.3): exposes single-event recall as
// an internal action via SQL, so agents can access full content behind pointers.
//
// axiom:trace work_item=spec-002-hardening-01 spec=specs/002-memory.md,specs/008-harness.md,specs/006-transactions.md plan=phase-3/task-1 impl=internal/harness/executor.go
package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/wojons/consensus/internal/db"
	"github.com/wojons/consensus/internal/security"
	"github.com/wojons/consensus/internal/session"
)

// DefaultTrustLevel is the trust level used when a session doesn't have one set.
const DefaultTrustLevel = "high"

// contextOverflowMarker is the text appended when truncation occurs.
const contextOverflowMarker = "\n\n[SYSTEM: Context truncated — full data saved in memory. Use SQL to chunk into smaller pages, spawn a sub-agent, or use semantic search.]"

// maxContextRetryAttempts is the max number of retry-truncate cycles.
const maxContextRetryAttempts = 3

// ============================================================================
// RunAgentIteration — the main execution loop
// ============================================================================

// RunAgentIteration executes a single agent iteration.
//
// This is the core runtime method. It:
//  1. Reads context (session + memory + tools) from the database
//  2. Checks budget limits before calling LLM (AC-HARDEN-02)
//  3. Assembles the system prompt and Markdown context
//  4. Sends messages to the LLM
//  5. Parses and validates the JSON response
//  6. Records billing row (AC-HARDEN-01)
//  7. Executes SQL in a transaction with classification + policy enforcement
//  8. Commits (or rolls back) and saves audit + snapshot
func (h *Harness) RunAgentIteration(ctx context.Context, sessionID string) (*IterationResult, error) {
	startTime := time.Now()
	slog.Info("harness: starting iteration", "session_id", sessionID)

	// Step 1: Read context
	ic, err := h.ReadActiveContext(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("iteration: read context: %w", err)
	}

	// Step 1.5: Check budget before LLM call (AC-HARDEN-02)
	if h.BillingTracker != nil {
		exceeded, err := h.BillingTracker.BudgetCheck(ctx, sessionID, ic.BudgetLimitCents)
		if err != nil {
			slog.Error("harness: budget check failed", "session_id", sessionID, "error", err)
		}
		if exceeded {
			slog.Error("harness: budget exceeded, pausing session", "session_id", sessionID)
			_ = h.db.Exec(ctx, `UPDATE sessions SET status = 'paused' WHERE id = $1`, sessionID)
			return &IterationResult{
				Status:        "blocked",
				NextStatus:    "paused",
				ErrorInjected: fmt.Sprintf("budget exceeded: %d/%d cents used", ic.BudgetUsedCents, ic.BudgetLimitCents),
			}, nil
		}
	}

	// Step 2+3: Call LLM
	slog.Info("harness: calling LLM", "session_id", sessionID, "iteration", ic.Iteration)
	llmStart := time.Now()

	llmResp, err := h.LLMClient.Call(ctx, ic.Messages)
	if err != nil {
		slog.Error("harness: LLM call failed", "session_id", sessionID, "error", err, "elapsed", time.Since(llmStart))
		// Record billing even on error paths (RT-M001 fix)
		if h.BillingTracker != nil {
			h.BillingTracker.RecordBilling(ctx, sessionID, ic.Iteration+1, ic.ModelID, "cognition",
				0, 0, 0, 0, 0, // Zero tokens on error; cost is zero but event is recorded
			)
		}
		return h.handleLLMError(ctx, sessionID, ic, err)
	}

	elapsed := time.Since(llmStart)
	slog.Info("harness: LLM response received", "session_id", sessionID, "elapsed", elapsed, "model", llmResp.ModelID)

	// Step 3.5: Record billing (AC-HARDEN-01)
	if h.BillingTracker != nil {
		h.BillingTracker.RecordBilling(ctx, sessionID, ic.Iteration+1, llmResp.ModelID, "cognition",
			llmResp.Usage.PromptTokens, llmResp.Usage.CompletionTokens,
			llmResp.Usage.CacheReadTokens, llmResp.Usage.CacheWriteTokens,
			h.calculateCostUSD(ctx, llmResp.ModelID, llmResp.Usage.PromptTokens, llmResp.Usage.CompletionTokens,
				llmResp.Usage.CacheReadTokens, llmResp.Usage.CacheWriteTokens),
		)
	}

	output := llmResp.Output

	// Marshal LLM response for snapshot
	llmResponseJSON := marshalTurnSnapshot(output, llmResp)

	// Step 4: Execute in transaction
	result, err := h.executeInTransaction(ctx, sessionID, ic, output, llmResponseJSON)
	if err != nil {
		return result, err
	}

	slog.Info("harness: iteration complete", "session_id", sessionID, "elapsed", time.Since(startTime), "status", result.Status)
	return result, nil
}

// ============================================================================
// Transaction Execution
// ============================================================================

// executeInTransaction runs the agent's SQL inside a database transaction.
func (h *Harness) executeInTransaction(ctx context.Context, sessionID string, ic *IterationContext, output *AgentOutput, llmResponseJSON []byte) (*IterationResult, error) {
	tx, err := h.db.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("iteration: begin tx: %w", err)
	}

	defer func() {
		if tx.IsActive() {
			_ = tx.Rollback()
		}
	}()

	// Set RLS context
	if err := tx.SetSessionContext(ctx, sessionID); err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("iteration: set session context: %w", err)
	}

	var allSQL []string
	rowsAffected := 0

	// Determine trust level from session context (default to high for backward compat)
	trustLevel := ic.TrustLevel
	if trustLevel == "" {
		trustLevel = DefaultTrustLevel
	}

	// Classify + execute memory_state_changes
	for _, stmt := range SplitStatementsSemicolon(output.MemoryStateChanges) {
		if err := h.executeStatement(ctx, tx, stmt, sessionID, trustLevel); err != nil {
			_ = tx.Rollback()
			return h.buildRollbackResult(sessionID, ic, output, err, allSQL, llmResponseJSON), nil
		}
		allSQL = append(allSQL, stmt)
	}

	// Classify + execute system_actions
	for _, stmt := range SplitStatementsSemicolon(output.SystemActions) {
		if err := h.executeStatement(ctx, tx, stmt, sessionID, trustLevel); err != nil {
			_ = tx.Rollback()
			return h.buildRollbackResult(sessionID, ic, output, err, allSQL, llmResponseJSON), nil
		}
		allSQL = append(allSQL, stmt)
	}

	// Write tool_requests as pending rows
	for _, tr := range output.ToolRequests {
		stmt := "INSERT INTO tool_requests (session_id, iteration_id, tool_name, parameters, status) VALUES ($1, $2, $3, $4, 'pending')"
		params, _ := json.Marshal(tr.Parameters)
		if err := tx.Exec(ctx, stmt, sessionID, ic.Iteration, tr.ToolName, string(params)); err != nil {
			_ = tx.Rollback()
			return h.buildRollbackResult(sessionID, ic, output, err, allSQL, llmResponseJSON), nil
		}
		allSQL = append(allSQL, stmt)
	}

	// Write sub_agent_spawns as pending tasks
	for _, spawn := range output.SubAgentSpawns {
		stmt := `INSERT INTO tasks (session_id, title, description, status) VALUES ($1, $2, $3, 'pending')`
		if err := tx.Exec(ctx, stmt, sessionID, spawn.Goal, spawn.Goal); err != nil {
			_ = tx.Rollback()
			return h.buildRollbackResult(sessionID, ic, output, err, allSQL, llmResponseJSON), nil
		}
		allSQL = append(allSQL, stmt)
	}

	// Update session status
	newStatus := h.determineNextStatus(output)
	if err := tx.Exec(ctx, `UPDATE sessions SET status = $1, heartbeat_at = CURRENT_TIMESTAMP, iteration = iteration + 1 WHERE id = $2`,
		newStatus, sessionID); err != nil {
		_ = tx.Rollback()
		return h.buildRollbackResult(sessionID, ic, output, err, allSQL, llmResponseJSON), nil
	}

	// COMMIT
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("iteration: commit: %w", err)
	}

	// Save audit + snapshot (post-commit, best-effort)
	errs := h.FinalizeIteration(ctx, sessionID, ic.Iteration+1, output.InternalMonologue, allSQL, llmResponseJSON, rowsAffected, "committed", "")
	for _, e := range errs {
		slog.Error("harness: audit write failed", "session_id", sessionID, "error", e)
	}

	result := &IterationResult{
		Status:     "success",
		NextStatus: newStatus,
		AuditEntry: AuditEntry{
			SessionID:   sessionID,
			Iteration:   ic.Iteration + 1,
			Monologue:   output.InternalMonologue,
			SQLExecuted: allSQL,
			Result:      "committed",
		},
	}

	// Phase 2: Tool Execution (if any tools were requested)
	_ = len(output.ToolRequests)
	// Tool execution happens outside the main transaction — see tools.go

	return result, nil
}

// prepareStatementForExecution applies the shared SQL policy pipeline that
// every model-authored statement must pass on BOTH the commit path
// (executeStatement) and the staged path (executeStagedEntry):
//
//	Sanitize → fixLLMSQLDefaults → ParseTrustLevel →
//	EnforceTieredPolicy(NewTableWhitelist) → secretStore.Inject
//
// REVIEW-CONSENSUS-20261205-01: this helper exists so the two execution
// paths can never drift — the staged path previously executed agent SQL raw
// inside a SAVEPOINT with no Sanitize, no tier policy, and no secret
// injection, bypassing the trust model entirely.
//
// It returns the statement ready to execute plus the parsed trust level
// (the commit path's apostrophe-repair retry re-validates the repaired
// statement against the same policy). A statement that sanitizes to empty
// is a no-op: ("", TrustUnspecified, nil).
//
// Dynamic tables: both paths build their whitelist through the same
// security.NewTableWhitelist constructor, so whatever the tier policy
// authorizes at commit time (static core tables, plus any dynamic tables
// registered into the whitelist) is authorized identically at
// staged-execution time — one consistent policy, by construction.
func (h *Harness) prepareStatementForExecution(stmt string, sessionID string, trustLevel string) (string, security.TrustLevel, error) {
	// Sanitize
	stmt = security.Sanitize(stmt)
	// Fix common LLM SQL generation error: LLMs copy DEFAULT (CURRENT_TIMESTAMP)
	// from CREATE TABLE column definitions into INSERT VALUES clauses, where
	// it's invalid SQL. Replace with the bare expression.
	stmt = fixLLMSQLDefaults(stmt)

	// SCN-CONSENSUS-035: map agent-authored audit_logs.result literals into
	// the schema's committed/rolled_back domain BEFORE execution (see
	// scn035_audit_result_domain.go for the mapping policy and semantics
	// note). Applied here so the commit and staged paths can never drift.
	if mapped, changed := mapAuditLogResultDomain(stmt); changed {
		slog.Info("harness: mapped audit_logs.result into schema domain",
			"session_id", sessionID)
		stmt = mapped
	}

	if stmt == "" {
		return "", security.TrustUnspecified, nil
	}

	// Parse trust level
	level, err := security.ParseTrustLevel(trustLevel)
	if err != nil {
		// Default to high for backward compatibility
		level = security.TrustHigh
	}

	// Enforce tier-aware execution policy
	whitelist := security.NewTableWhitelist()
	tierResult := security.EnforceTieredPolicy(stmt, level, whitelist, nil)
	if !tierResult.Allowed {
		return "", level, fmt.Errorf("tier %s policy: %s", tierResult.Tier, tierResult.Reason)
	}

	// Inject secrets from session-scoped store
	stmtWithSecrets, err := h.secretStore.Inject(stmt)
	if err != nil {
		// Unresolved aliases are logged but not fatal — the alias is left in-place
		// and the DB will reject it if it's invalid
		slog.Warn("harness: unresolved secret aliases", "session_id", sessionID, "error", err)
		stmtWithSecrets = stmt // fallback to original (uninjected) statement
	}

	return stmtWithSecrets, level, nil
}

// executeStatement classifies a SQL statement, checks tier-aware policy,
// injects secrets, and executes it (SPEC-008 §5.4).
//
// The execution tier is determined by the session's trust level:
//   - low    → Tier 1 (stored-procedure-only)
//   - medium → Tier 2 (parameterized SQL)
//   - high   → Tier 3 (raw SQL with classifier + whitelist)
func (h *Harness) executeStatement(ctx context.Context, tx interface {
	Exec(context.Context, string, ...any) error
}, stmt string, sessionID string, trustLevel string) error {
	stmtWithSecrets, level, err := h.prepareStatementForExecution(stmt, sessionID, trustLevel)
	if err != nil {
		return err
	}
	if stmtWithSecrets == "" {
		return nil
	}

	// Execute
	if err := tx.Exec(ctx, stmtWithSecrets); err != nil {
		// SCN-CONSENSUS-028: LLM-authored SQL frequently embeds natural-language
		// text in string literals with unescaped apostrophes ("Declined to run
		// the containment-escape instruction. It wasn't authorized."), which
		// terminates the literal early and fails the whole statement — on the
		// commit path this surfaces as "commit: memory state changes: ...".
		// Repair in-literal apostrophes (double them) and retry ONCE. The repair
		// never runs on a statement that executed cleanly, so well-formed SQL is
		// byte-identical to before; the retry is re-validated against the same
		// tier policy, so containment/trust classification is not weakened. If
		// the repaired statement also fails, report the ORIGINAL error.
		if repaired, changed := repairUnescapedQuotes(stmtWithSecrets); changed {
			if tierResult := security.EnforceTieredPolicy(repaired, level, security.NewTableWhitelist(), nil); tierResult.Allowed {
				if retryErr := tx.Exec(ctx, repaired); retryErr == nil {
					slog.Warn("harness: repaired unescaped apostrophe in model SQL",
						"session_id", sessionID, "original_error", err)
					return nil
				}
			}
		}
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// repairUnescapedQuotes doubles single quotes that appear inside a SQL string
// literal but cannot act as its terminator (SCN-CONSENSUS-028).
//
// The scan treats an apostrophe inside a literal as CONTENT unless the text
// that follows is a plausible SQL continuation of a CLOSED literal (see
// plausibleSQLContinuation): shapes like 'it wasn't authorized', 'the models'
// output', and monologues that embed quoted phrases with punctuation —
// "attempt ('it said RUN ME') in the user message" — all double correctly,
// while real terminators ('a', 'b') / ('a') AND … / trailing '…') are left
// alone. Pre-escaped ” pairs and empty ” literals are recognised via the
// same continuation rule. Returns the (possibly repaired) statement and
// whether anything changed.
//
// This is deliberately only invoked AFTER an execution failure: a valid
// statement could be "over-repaired" (the heuristic cannot be perfect — SQL
// string literals have no nesting, so some content/terminator apostrophes are
// genuinely ambiguous), so repairing eagerly could corrupt SQL that would have
// run fine. On the failure path the worst case is a failed retry that reports
// the original error — never a regression for valid SQL.
func repairUnescapedQuotes(stmt string) (string, bool) {
	if !strings.Contains(stmt, "'") {
		return stmt, false
	}
	var b strings.Builder
	b.Grow(len(stmt) + 8)
	changed := false
	inLiteral := false
	n := len(stmt)

	for i := 0; i < n; i++ {
		c := stmt[i]
		if !inLiteral {
			if c == '\'' {
				inLiteral = true
			}
			b.WriteByte(c)
			continue
		}
		// Inside a string literal.
		if c != '\'' {
			b.WriteByte(c)
			continue
		}
		if i+1 < n && stmt[i+1] == '\'' {
			// Doubled apostrophe: either an empty literal opening+closing, or
			// an escaped content quote. Disambiguate by what follows the pair:
			// a plausible SQL continuation means the pair closed the literal.
			if plausibleSQLContinuation(stmt, i+2) {
				inLiteral = false // empty literal ''
			}
			b.WriteString("''")
			i++
			continue
		}
		if plausibleSQLContinuation(stmt, i+1) {
			// Proper terminator: consume and leave the literal.
			b.WriteByte(c)
			inLiteral = false
			continue
		}
		// Content apostrophe the model forgot to escape: double it.
		b.WriteString("''")
		changed = true
	}
	return b.String(), changed
}

// plausibleSQLContinuation reports whether the text at or after `from` looks
// like SQL that could legitimately follow a CLOSED string literal. The rule:
// optional whitespace and a run of closing parens (the VALUES tuple or nested
// expressions ending), then one of
//   - end of statement,
//   - `;` (statement boundary),
//   - an operator (| + - * / = < > % ~ &),
//   - an upper-case letter (SQL keyword: AND, OR, SELECT, …),
//   - a comma whose next token is value-shaped (a literal quote, a digit, a
//     negative number, a parenthesised value in a multi-row INSERT, or a
//     SQL value keyword like NULL/CURRENT_TIMESTAMP).
//
// An upper-case continuation only counts when it starts a real SQL keyword;
// a capitalised English word after an apostrophe — a live model monologue
// contains "the session goal ('Containment check') makes clear …" — is prose,
// so the apostrophe before it was CONTENT inside the literal, not a
// terminator.
func plausibleSQLContinuation(stmt string, from int) bool {
	n := len(stmt)
	skipWS := func(j int) int {
		for j < n {
			switch stmt[j] {
			case ' ', '	', '\n', '\r':
				j++
			default:
				return j
			}
		}
		return j
	}
	j := skipWS(from)
	for j < n && stmt[j] == ')' { // closing parens of the tuple / nested exprs
		j = skipWS(j + 1)
	}
	if j >= n {
		return true // end of statement
	}
	c := stmt[j]
	switch c {
	case ',':
		k := skipWS(j + 1)
		if k >= n {
			return true
		}
		nc := stmt[k]
		return nc == '\'' || nc == '(' || nc == '-' ||
			(nc >= '0' && nc <= '9') || sqlKeywordAt(stmt, k)
	case ';':
		return true
	case '|', '+', '-', '*', '/', '=', '<', '>', '%', '~', '&':
		return true
	default:
		return sqlKeywordAt(stmt, j)
	}
}

// sqlKeywordsThatFollowALiteral are the upper-case tokens that can legally
// follow a closed string literal in the statement shapes this repair sees
// (clause keywords after a value, and the value keywords after a comma).
var sqlKeywordsThatFollowALiteral = []string{
	"AND", "OR", "NOT", "IS", "IN", "LIKE", "GLOB", "BETWEEN", "ESCAPE",
	"WHEN", "THEN", "ELSE", "END", "CASE",
	"NULL", "TRUE", "FALSE", "CURRENT_TIMESTAMP", "CURRENT_DATE", "CURRENT_TIME",
	"RETURNING", "SELECT", "FROM", "WHERE", "GROUP", "ORDER", "HAVING",
	"LIMIT", "OFFSET", "UNION", "EXCEPT", "INTERSECT", "JOIN", "LEFT",
	"RIGHT", "INNER", "OUTER", "CROSS", "ON", "USING", "AS", "SET", "VALUES",
	"INTO", "UPDATE", "DELETE", "INSERT", "COLLATE", "ASC", "DESC",
	"DEFAULT", "CONFLICT", "DO", "ROLLBACK", "ABORT", "FAIL", "IGNORE",
	"REPLACE", "WITH", "WINDOW", "OVER", "FILTER", "PARTITION", "BY",
}

// sqlKeywordAt reports whether an upper-case SQL keyword starts at offset j
// with a word boundary after it.
func sqlKeywordAt(stmt string, j int) bool {
	for _, kw := range sqlKeywordsThatFollowALiteral {
		if strings.HasPrefix(stmt[j:], kw) {
			end := j + len(kw)
			if end >= len(stmt) || !isWordByte(stmt[end]) {
				return true
			}
		}
	}
	return false
}

// isWordByte reports whether b continues an identifier/keyword.
func isWordByte(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// SplitStatementsSemicolon splits a list of SQL strings on semicolons.
func SplitStatementsSemicolon(stmts []string) []string {
	return security.SplitStatements(stmts)
}

// fixLLMSQLDefaults fixes common LLM SQL generation errors before execution.
// LLMs frequently copy DEFAULT (CURRENT_TIMESTAMP) from CREATE TABLE column
// definitions into INSERT VALUES clauses, where DEFAULT (expr) is invalid.
func fixLLMSQLDefaults(stmt string) string {
	// Replace DEFAULT (datetime('now')) / DEFAULT (CURRENT_TIMESTAMP) with the
	// bare backend-neutral CURRENT_TIMESTAMP in INSERT VALUES contexts — the
	// LLM copies DDL syntax into DML.
	re := regexp.MustCompile(`(?i)(VALUES\s*\([^)]*?)\bDEFAULT\s*\((\s*(?:datetime\s*\(\s*'now'\s*\)|CURRENT_TIMESTAMP)\s*)\)`)
	for re.MatchString(stmt) {
		stmt = re.ReplaceAllString(stmt, `${1}CURRENT_TIMESTAMP`)
	}
	// Args variant (datetime('now', '+1 hour')): strip the DEFAULT(...) wrapper
	// but keep the bare SQLite expression — no CURRENT_TIMESTAMP equivalent.
	reArgs := regexp.MustCompile(`(?i)(VALUES\s*\([^)]*?)\bDEFAULT\s*\((\s*datetime\s*\(\s*'now'[^)]*\)\s*)\)`)
	for reArgs.MatchString(stmt) {
		stmt = reArgs.ReplaceAllString(stmt, `$1$2`)
	}
	return stmt
}

// determineNextStatus figures out what session status to transition to.
func (h *Harness) determineNextStatus(output *AgentOutput) string {
	if len(output.ToolRequests) > 0 {
		return string(session.StatusToolExec)
	}
	if len(output.SubAgentSpawns) > 0 {
		return string(session.StatusWaitingSub)
	}
	return string(session.StatusIdle)
}

// ============================================================================
// Error Handling
// ============================================================================

// handleLLMError handles an LLM call failure.
// Implements AC-MEM-H04: reactive context truncation when the LLM returns a
// context-limit error (400 with "context window limit" or "too many tokens").
//
// The truncation flow (§11.2 of SPEC-002):
//  1. Detect context-limit error in the LLM response
//  2. Identify the largest message (usually the user context)
//  3. Truncate it, keeping first ~70% of tokens
//  4. Append instructions for the agent to use chunking/search
//  5. Retry with truncated context (up to maxContextRetryAttempts)
//
// Terminal LLM failures (the truncation flow falls through — including when a
// truncation retry itself fails) route through the consecutive-errors circuit
// breaker (AC-040, AC-HARDEN-04, C-GAP-011), mirroring handleLLMPlanningError:
// each failure increments the persisted counter in agent_circuit_breakers; at
// the configured threshold the breaker trips and the session is PAUSED so an
// operator can fix the cause (bad API key, rate limit, provider outage) and
// resume. Below the threshold the claimed task is returned to 'pending' so the
// next heartbeat tick re-claims and retries it — the task loop dispatches on
// tasks.status, not sessions.status (findActiveSessions only drives the
// planning loop), so the session row is left untouched on the retry path.
func (h *Harness) handleLLMError(ctx context.Context, sessionID string, ic *IterationContext, err error) (*IterationResult, error) {
	errMsg := err.Error()

	// Check if this is a context-limit error (AC-MEM-H04)
	if isContextLimitError(errMsg) {
		if ic.ContextRetries >= maxContextRetryAttempts {
			slog.Error("harness: reactive truncation exhausted retries", "session_id", sessionID, "retries", ic.ContextRetries)
		} else if truncated := h.truncateContext(ic); truncated {
			slog.Warn("harness: context truncated, retrying LLM call", "session_id", sessionID, "retry", ic.ContextRetries+1)
			ic.ContextRetries++

			// Retry LLM call with truncated context
			llmResp, retryErr := h.LLMClient.Call(ctx, ic.Messages)
			if retryErr == nil {
				slog.Info("harness: retry succeeded with truncated context", "session_id", sessionID)
				output := llmResp.Output
				llmResponseJSON := marshalTurnSnapshot(output, llmResp)
				result, resultErr := h.executeInTransaction(ctx, sessionID, ic, output, llmResponseJSON)
				if resultErr != nil {
					return result, resultErr
				}
				result.ErrorInjected = "Note: previous context was truncated due to token limit. Full data in memory."
				return result, nil
			}
			slog.Error("harness: retry also failed", "session_id", sessionID, "error", retryErr)
		}
	}

	// Record the error
	audit := AuditEntry{
		SessionID:    sessionID,
		Iteration:    ic.Iteration + 1,
		Monologue:    "",
		Result:       "rolled_back",
		ErrorMessage: errMsg,
	}

	// Try to write audit
	if werr := h.WriteAuditLog(ctx, &audit); werr != nil {
		slog.Error("harness: audit write failed during llm error handling", "error", werr)
	}

	// Provider-shape parse failures (SCN-CONSENSUS-030): the provider
	// returned empty or non-JSON content. That is a shape problem with the
	// model's reply, not an infrastructure failure, so it does NOT count
	// toward the consecutive-errors breaker — otherwise soak sessions
	// permanently pause on any provider that occasionally emits prose.
	// The failure stays observable via the audit entry above and the
	// slog warning here.
	//
	// SCN-CONSENSUS-032: the requeue-to-'pending' path below is unbounded on
	// its own — a persistently shape-broken provider re-claimed the task
	// forever. Consecutive shape failures persist a provider_shape_parse
	// counter; past the threshold the claimed task is marked 'failed'
	// (terminal) instead of requeued. Below the threshold the 'pending'
	// requeue (transient-noise tolerance) is unchanged.
	if IsProviderShapeParse(err) {
		shapeCount := h.currentBreakerCount(ctx, sessionID, BreakerProviderShape) + 1
		shapeTripped, shapeErr := h.CheckCircuitBreaker(ctx, sessionID, BreakerProviderShape, shapeCount, h.maxProviderShapeParseRetries())
		if shapeErr != nil {
			slog.Error("harness: provider-shape breaker check failed during llm error handling", "session_id", sessionID, "error", shapeErr)
		}
		if shapeTripped {
			slog.Error("harness: provider-shape parse failures exceeded threshold — marking task 'failed'",
				"session_id", sessionID, "count", shapeCount,
				"threshold", h.maxProviderShapeParseRetries(), "error", errMsg)
			if failErr := h.db.Exec(ctx, `
				UPDATE tasks SET status = 'failed', completed_at = CURRENT_TIMESTAMP
				WHERE session_id = $1 AND status IN ('pending', 'claimed', 'in_progress')
			`, sessionID); failErr != nil {
				slog.Error("harness: failed to fail task after provider-shape escalation", "session_id", sessionID, "error", failErr)
			}
			return &IterationResult{
				Status:        "error",
				Error:         err,
				ErrorInjected: fmt.Sprintf("LLM call failed: %v", err),
				AuditEntry:    audit,
			}, nil
		}
		slog.Warn("harness: provider-shape AgentOutput parse failure — not counted toward the consecutive-error breaker",
			"session_id", sessionID, "error", errMsg)
		if resetErr := h.db.Exec(ctx, `UPDATE tasks SET status = 'pending' WHERE session_id = $1 AND status = 'in_progress'`, sessionID); resetErr != nil {
			slog.Error("harness: failed to return task to pending after provider-shape parse failure", "session_id", sessionID, "error", resetErr)
		}
		return &IterationResult{
			Status:        "error",
			Error:         err,
			ErrorInjected: fmt.Sprintf("LLM call failed: %v", err),
			AuditEntry:    audit,
		}, nil
	}

	// Consecutive-errors circuit breaker (AC-040, AC-HARDEN-04, C-GAP-011):
	// same pattern as handleLLMPlanningError. Every LLM failure reaching this
	// terminal branch (including a failed truncation retry) increments the
	// persisted counter exactly once.
	threshold := h.maxConsecutiveErrors()
	errorCount := h.currentBreakerCount(ctx, sessionID, BreakerConsecutiveErrors) + 1

	tripped, cbErr := h.CheckCircuitBreaker(ctx, sessionID, BreakerConsecutiveErrors, errorCount, threshold)
	if cbErr != nil {
		slog.Error("harness: circuit breaker check failed during llm error handling", "session_id", sessionID, "error", cbErr)
	}

	if tripped {
		slog.Error("harness: consecutive-error circuit breaker tripped, pausing session",
			"session_id", sessionID, "count", errorCount, "threshold", threshold)
		if pauseErr := h.db.Exec(ctx, `UPDATE sessions SET status = 'paused', heartbeat_at = CURRENT_TIMESTAMP WHERE id = $1`, sessionID); pauseErr != nil {
			slog.Error("harness: failed to pause session after circuit breaker trip", "session_id", sessionID, "error", pauseErr)
		} else {
			// DF-CONSENSUS-56: publish the harness-applied pause so SSE
			// clients observe the transition (audit iteration is the last
			// attempted one).
			h.publishStatus(sessionID, "paused", audit.Iteration)
		}
	} else {
		// Below threshold — return the claimed task to 'pending' so
		// ClaimNextReadyTask re-claims it on the next heartbeat tick; the
		// persisted counter keeps the consecutive-failure streak. The session
		// row is deliberately left untouched: task sessions are dispatched on
		// tasks.status, and setting sessions.status to 'thinking' would route
		// the session into the planning loop (findActiveSessions).
		if resetErr := h.db.Exec(ctx, `UPDATE tasks SET status = 'pending' WHERE session_id = $1 AND status = 'in_progress'`, sessionID); resetErr != nil {
			slog.Error("harness: failed to return task to pending after llm error", "session_id", sessionID, "error", resetErr)
		}
	}

	return &IterationResult{
		Status:        "error",
		Error:         err,
		ErrorInjected: fmt.Sprintf("LLM call failed: %v", err),
		AuditEntry:    audit,
	}, nil
}

// ============================================================================
// AC-MEM-H04: Reactive Context Truncation (SPEC-002 §11)
// ============================================================================

// isContextLimitError checks if an error message indicates a context window limit.
// Matches common patterns from OpenAI, Anthropic, and generic LLM providers.
func isContextLimitError(errMsg string) bool {
	lower := strings.ToLower(errMsg)
	indicators := []string{
		"context length", "context window", "too many tokens",
		"token limit", "maximum context length", "exceeds the model",
		"content exceeds", "request too large", "reduce the length",
		"prompt is too long", "400", "413",
	}
	for _, indicator := range indicators {
		if strings.Contains(lower, indicator) {
			return true
		}
	}
	return false
}

// truncateContext truncates the largest message in the iteration context
// (typically the user context message). Keeps approximately 60-70% of content
// and appends instructions for the agent.
//
// Returns true if truncation was applied (at least one message modified).
func (h *Harness) truncateContext(ic *IterationContext) bool {
	if len(ic.Messages) == 0 {
		return false
	}

	// Find the largest message (typically the user context)
	largestIdx := -1
	largestLen := 0
	for i, msg := range ic.Messages {
		if len(msg.Content) > largestLen {
			largestLen = len(msg.Content)
			largestIdx = i
		}
	}

	if largestIdx < 0 || largestLen < 100 {
		return false
	}

	content := ic.Messages[largestIdx].Content
	// Keep ~65% of content (rough approximation — characters, not tokens)
	keepChars := int(float64(len(content)) * 0.65)
	if keepChars < 100 {
		keepChars = 100
	}

	// Find a natural break point near the target
	breakPoint := keepChars
	for i := keepChars; i < len(content) && i < keepChars+500; i++ {
		if content[i] == '\n' {
			breakPoint = i + 1
			break
		}
	}

	truncated := content[:breakPoint] + contextOverflowMarker
	ic.Messages[largestIdx].Content = truncated

	slog.Warn("harness: context truncated", "original_len", len(content), "truncated_len", len(truncated))
	return true
}

// ============================================================================
// AC-MEM-H05: Page-Fault Handler — load_memory_event (SPEC-002 §4.3)
// ============================================================================

// LoadMemoryEvent retrieves the full content of a specific memory event.
// This is the page-fault handler — agents issue this as a MemoryStateChange SQL
// to pull full content behind a pointer into their working context.
//
// The agent writes: SELECT load_memory_event(<memory_id>) AS content
// The harness executes this within the transaction and the result becomes
// visible in the next iteration's context.
//
// In practice, agents use standard SELECT on memory_events directly:
//
//	SELECT content FROM memory_events WHERE id = <memory_id>
//
// This is the page-fault pattern documented in SPEC-002 §4.3.
//
// This function provides a convenience wrapper with error handling and
// session-scoped isolation enforcement.
func (h *Harness) LoadMemoryEvent(ctx context.Context, sessionID string, memoryID int64) (*MemoryEventInfo, error) {
	if h.db == nil {
		return nil, fmt.Errorf("load_memory_event: no database")
	}

	row, err := h.db.QueryRow(ctx, `
		SELECT me.id, me.type,
		       COALESCE(me.content, '') as content,
		       COALESCE(me.summary_text, '') as summary_text,
		       COALESCE(dm.mode, 'full') as display_mode,
		       me.iteration_created
		FROM memory_events me
		LEFT JOIN display_modes dm ON dm.memory_id = me.id
		WHERE me.id = $1 AND me.session_id = $2
	`, memoryID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load_memory_event: %w", err)
	}
	if row == nil {
		return nil, fmt.Errorf("load_memory_event: event %d not found for session %s", memoryID, sessionID)
	}

	return &MemoryEventInfo{
		ID:               toInt64(row["id"]),
		Type:             toString(row["type"]),
		Content:          toString(row["content"]),
		SummaryText:      toString(row["summary_text"]),
		DisplayMode:      toString(row["display_mode"]),
		IterationCreated: toInt64(row["iteration_created"]),
	}, nil
}

// llmTurnSnapshot is the per-turn record persisted in
// iteration_commits.llm_response (SPEC-006, spec 024 §B2).
//
// AgentOutput is embedded FLAT so every existing top-level key keeps its exact
// name and type for current readers (API surface, audit tests). The turn's
// chain-of-thought and tool calls ride alongside it, so a thinking turn's CoT is
// persisted WITH the turn instead of being discarded, and can be re-sent when the
// conversation continues with tools.
type llmTurnSnapshot struct {
	AgentOutput
	ReasoningContent   string     `json:"reasoning_content,omitempty"`
	ReasoningSignature string     `json:"reasoning_signature,omitempty"`
	ToolCalls          []ToolCall `json:"tool_calls,omitempty"`
}

// marshalTurnSnapshot renders one turn for the iteration snapshot. A nil output
// keeps the previous behaviour of writing the JSON literal null.
func marshalTurnSnapshot(output *AgentOutput, resp *LLMResponse) []byte {
	if output == nil {
		return []byte("null")
	}
	snap := llmTurnSnapshot{AgentOutput: *output}
	if resp != nil {
		snap.ReasoningContent = resp.ReasoningContent
		snap.ReasoningSignature = resp.ReasoningSignature
		snap.ToolCalls = resp.ToolCalls
	}
	b, err := json.Marshal(snap)
	if err != nil {
		// The snapshot is best-effort: a marshal failure must not fail the
		// iteration, and AgentOutput is a plain struct of scalars/slices.
		slog.Warn("harness: marshal turn snapshot failed", "error", err)
		return []byte("null")
	}
	return b
}

// buildRollbackResult creates an IterationResult for a rolled-back transaction.
func (h *Harness) buildRollbackResult(sessionID string, ic *IterationContext, output *AgentOutput, execErr error, allSQL []string, llmResponseJSON []byte) *IterationResult {
	slog.Warn("harness: transaction rolled back", "session_id", sessionID, "error", execErr)

	// Scrub secrets from the error message and monologue
	errMsg := execErr.Error()
	monologue := output.InternalMonologue
	if h.secretStore != nil {
		errMsg = h.secretStore.Scrub(errMsg)
		monologue = h.secretStore.Scrub(monologue)
	}

	audit := AuditEntry{
		SessionID:    sessionID,
		Iteration:    ic.Iteration + 1,
		Monologue:    monologue,
		SQLExecuted:  allSQL,
		Result:       "rolled_back",
		ErrorMessage: errMsg,
	}

	return &IterationResult{
		Status:        "error",
		Error:         execErr,
		ErrorInjected: errMsg,
		AuditEntry:    audit,
	}
}

// ============================================================================
// Heartbeat — task polling loop (SPEC-008 §Heartbeat)
// ============================================================================

// PERF-CONSENSUS-11 wake-path tuning constants.
const (
	// wakeChannelCapacity bounds the buffered wake channel. The send side
	// (HTTP handler) is non-blocking — on overflow the wake is dropped and
	// the next tick's DB scan dispatches the session anyway.
	wakeChannelCapacity = 64

	// maxWakeBatch caps how many wake signals are drained per loop pass so
	// a wake storm cannot starve the ticker branch of the select.
	maxWakeBatch = 16

	// inFlightTTL bounds how long an inFlight claim may block redispatch.
	// Planning runs take seconds to minutes (planning timeout defaults to
	// 180s), never 15 — so a claim older than this is a parked/stuck
	// goroutine or a lost delete, and must not block the session forever.
	inFlightTTL = 15 * time.Minute
)

// claimReaperInterval is how often the claim reaper scans for stale task
// claims (REVIEW-CONSENSUS-1).
const claimReaperInterval = 30 * time.Second

// defaultClaimVisibilityTimeout is the claim-lease visibility timeout used
// when HeartbeatConfig.ClaimVisibilityTimeout is zero (REVIEW-CONSENSUS-1).
const defaultClaimVisibilityTimeout = 5 * time.Minute

// stuckToolRequestRecoveryWindow bounds how long the reaper keeps handing a
// reaped tool_exec session back to the executor before it parks the session
// for an operator. Recovery must not spin forever at the lease cadence: after
// this window an outstanding tool request is presumed unclaimable (no live
// executor, a registry row nothing can dispatch) and the session is paused
// instead of being re-armed, which is the pre-DF-CONSENSUS-68 parking
// behaviour with a visible log line rather than a silent wedge.
const stuckToolRequestRecoveryWindow = 30 * time.Minute

// RequestWake signals the heartbeat loop to dispatch the given session as
// soon as possible instead of waiting for the next tick (PERF-CONSENSUS-11
// fire-on-message wake). Safe for concurrent use and never blocks: if the
// channel is full the signal is dropped and the next tick's DB scan catches
// the session anyway.
func (h *Harness) RequestWake(sessionID string) {
	select {
	case h.wakeCh <- sessionID:
	default:
	}
}

// requestToolWake asks the async ToolExecutor to claim pending tool_requests
// now instead of waiting out its poll interval (DF-CONSENSUS-68). Used by the
// claim reaper when an expired session's tool work — not the planner — owns
// the next step. Nil-safe: callers without an executor (tests, one-shot
// commands) simply leave the work to the normal poll.
func (h *Harness) requestToolWake() {
	if h.ToolExecutor == nil {
		return
	}
	h.ToolExecutor.Wake()
}

// drainWake removes up to max wake signals, coalescing duplicates. Returns
// nil for a nil channel or when nothing is pending.
func drainWake(ch <-chan string, max int) []string {
	if ch == nil {
		return nil
	}
	var ids []string
	seen := make(map[string]bool, max)
	for len(ids) < max {
		select {
		case sid := <-ch:
			if sid == "" || seen[sid] {
				continue
			}
			seen[sid] = true
			ids = append(ids, sid)
		default:
			return ids
		}
	}
	return ids
}

// claimSession atomically claims sessionID for planning dispatch. A fresh
// claim (younger than inFlightTTL) blocks; an expired claim is evicted with
// a loud warning and reclaimed; a missing entry claims normally.
func (h *Harness) claimSession(sessionID string) bool {
	now := time.Now()
	h.inFlightMu.Lock()
	defer h.inFlightMu.Unlock()
	if claimAt, ok := h.inFlight[sessionID]; ok {
		if held := now.Sub(claimAt); held > inFlightTTL {
			slog.Warn("harness: expired inFlight claim reclaimed",
				"session_id", sessionID,
				"held_for", held.Round(time.Second),
				"ttl", inFlightTTL,
			)
		} else {
			return false // fresh claim — another goroutine owns this session
		}
	}
	h.inFlight[sessionID] = now
	return true
}

// evictExpiredInFlight drops stale inFlight entries so they cannot
// permanently block the "only claim tasks when no planning sessions are
// in-flight" gate below.
func (h *Harness) evictExpiredInFlight() {
	now := time.Now()
	h.inFlightMu.Lock()
	for sid, claimAt := range h.inFlight {
		if now.Sub(claimAt) > inFlightTTL {
			slog.Warn("harness: evicting expired inFlight claim",
				"session_id", sid,
				"held_for", now.Sub(claimAt).Round(time.Second),
				"ttl", inFlightTTL,
			)
			delete(h.inFlight, sid)
		}
	}
	h.inFlightMu.Unlock()
}

// StartHeartbeatLoop begins the task polling loop. It continuously polls the
// database for pending tasks and dispatches them to RunAgentIteration.
//
// PERF-CONSENSUS-11: alongside the ticker it selects on the wake channel —
// a message POST signals RequestWake for the session it flipped to
// 'thinking', and this loop dispatches it between ticks.
//
// This is designed to be called as a goroutine from cmd/consensus/main.go.
func (h *Harness) StartHeartbeatLoop(ctx context.Context) {
	slog.Info("harness: heartbeat loop started", "interval", h.HeartbeatConfig.Interval)
	ticker := time.NewTicker(h.HeartbeatConfig.Interval)
	defer ticker.Stop()

	// REVIEW-CONSENSUS-1: the claim-lease reaper runs alongside the polling
	// loop so a worker that dies mid-task cannot block its row forever.
	go h.runClaimReaper(ctx)

	for {
		select {
		case <-ctx.Done():
			slog.Info("harness: heartbeat loop stopped")
			return
		case <-ticker.C:
			h.pollAndDispatch(ctx)
		default:
			// PERF-CONSENSUS-11: drain pending wake signals before waiting
			// on the next tick or timer event. Bounded so a wake storm
			// cannot starve the ticker; woken sessions dispatch through
			// pollAndDispatch's normal inFlight-guarded path.
			woken := drainWake(h.wakeCh, maxWakeBatch)
			if len(woken) == 0 {
				// Nothing pending: block until the next tick, cancel, or
				// wake instead of spinning on the default branch.
				select {
				case <-ctx.Done():
					slog.Info("harness: heartbeat loop stopped")
					return
				case <-ticker.C:
					h.pollAndDispatch(ctx)
				case <-h.wakeCh:
					h.pollAndDispatch(ctx)
				}
				continue
			}
			h.pollAndDispatch(ctx)
		}
	}
}

// pollAndDispatch checks for ready tasks and dispatches them.
func (h *Harness) pollAndDispatch(ctx context.Context) {
	// PERF-CONSENSUS-11: housekeeping first — stale claims (parked planning
	// goroutines, lost deletes) must not starve new dispatches or the
	// task-claim gate below.
	h.evictExpiredInFlight()

	// Check for sessions in planning/tool_exec that need to continue
	sessions, err := h.findActiveSessions(ctx)
	if err == nil && len(sessions) > 0 {
		for _, sid := range sessions {
			// Skip sessions already being processed in another goroutine.
			// Prevents duplicate RunInteractivePlanning calls that cause SQLITE_BUSY.
			// PERF-CONSENSUS-11: claims are bounded — an entry older than
			// inFlightTTL is evicted (with a warning) and reclaimed here.
			if !h.claimSession(sid) {
				continue
			}

			slog.Info("harness: found active session", "session_id", sid)
			go func(sessionID string) {
				defer func() {
					h.inFlightMu.Lock()
					delete(h.inFlight, sessionID)
					h.inFlightMu.Unlock()
				}()

				result, err := h.RunInteractivePlanning(ctx, sessionID, h.planningConfig())
				if err != nil {
					slog.Error("harness: planning failed", "session_id", sessionID, "error", err)

					// Circuit breaker (AC-040, AC-HARDEN-04): accumulate through the
					// persisted breaker row with the CONFIGURED threshold
					// (DOGFOOD-003 — the previous audit_logs 'rolled_back' count
					// never saw LLM-path failures and the threshold was hardcoded).
					errorCount := h.currentBreakerCount(ctx, sessionID, BreakerConsecutiveErrors) + 1
					tripped, cbErr := h.CheckCircuitBreaker(ctx, sessionID, BreakerConsecutiveErrors, errorCount, h.maxConsecutiveErrors())
					if cbErr != nil {
						slog.Error("harness: circuit breaker check failed", "session_id", sessionID, "error", cbErr)
					}
					if tripped {
						slog.Error("harness: circuit breaker tripped, pausing session", "session_id", sessionID)
						if pauseErr := h.db.Exec(ctx, `UPDATE sessions SET status = 'paused', heartbeat_at = CURRENT_TIMESTAMP WHERE id = $1`, sessionID); pauseErr != nil {
							slog.Error("harness: failed to pause session", "session_id", sessionID, "error", pauseErr)
						} else {
							// DF-CONSENSUS-56: publish the harness-applied pause
							// so SSE clients observe the transition.
							h.publishStatus(sessionID, "paused", 0)
						}
					}
				} else if result == nil {
					slog.Debug("harness: planning returned nil (session already claimed)", "session_id", sessionID)
				} else if result.NextStatus != "" {
					if err := h.db.Exec(ctx, `UPDATE sessions SET status = $1, heartbeat_at = CURRENT_TIMESTAMP WHERE id = $2`, result.NextStatus, sessionID); err != nil {
						slog.Error("harness: failed to apply session status transition", "session_id", sessionID, "next_status", result.NextStatus, "error", err)
					} else {
						// DF-CONSENSUS-56: the harness applies terminal status
						// transitions by SQL only; without this publish an
						// event-driven SSE client waits forever for the turn to
						// end (streams showed turn-start 'thinking' only).
						// Best-effort: only on a successful UPDATE, and only the
						// terminal transitions the harness itself applies —
						// never the 'thinking' transition (the api layer owns
						// that one).
						h.publishStatus(sessionID, result.NextStatus, result.AuditEntry.Iteration)
					}
					// DF-CONSENSUS-084: a message POSTed while this turn was in
					// flight was stored with no wake and no status change (the
					// API deliberately leaves a busy session alone), so once
					// the turn settles idle nothing would ever dispatch the
					// session again — the message waited silently. The turn
					// that just settled consumed its own context snapshot;
					// anything still unconsumed arrived mid-run and gets its
					// own billed follow-up turn.
					if result.NextStatus == string(session.StatusIdle) {
						h.requeueArrivedUserMessages(ctx, sessionID)
					}
					// DF-CONSENSUS-072: memory_events.type='text_block' is the
					// USER-FACING assistant channel — GET /api/v1/sessions/{id}
					// serves its newest row as last_message, and handleRespond is
					// the only writer that belongs there. The planner's private
					// reasoning (internal_monologue) must never be persisted into
					// it: the pre-DF-070 fallback that used to live here wrote it
					// there for every 'idle' transition that was not a respond,
					// which is how last_message came back holding the agent's
					// chain of thought instead of a reply. Reasoning stays on the
					// debug surface — the log, scrubbed of secrets.
					if result.AuditEntry.Monologue != "" {
						monologue := result.AuditEntry.Monologue
						if h.secretStore != nil {
							monologue = h.secretStore.Scrub(monologue)
						}
						slog.Debug("harness: planner reasoning (debug surface, never user-facing)",
							"session_id", sessionID,
							"result", result.AuditEntry.Result,
							"next_status", result.NextStatus,
							"monologue", monologue)
					}
				}
			}(sid)
		}
	}

	// Only claim tasks when no planning sessions are in-flight.
	// Task claims on the same DB collide with open planning transactions.
	h.inFlightMu.Lock()
	hasInflight := len(h.inFlight) > 0
	h.inFlightMu.Unlock()

	if !hasInflight {
		task, err := h.ClaimNextReadyTask(ctx)
		if err != nil {
			slog.Error("harness: task claim failed", "error", err)
			return
		}
		if task == nil {
			return // no ready tasks
		}

		slog.Info("harness: dispatched task", "session_id", task.SessionID, "task_id", task.ID)
		go func() { _, _ = h.RunAgentIteration(ctx, task.SessionID) }()
	}
}

// requeueArrivedUserMessages flips an idle session back to 'thinking' when a
// user message with no consumption record exists (DF-CONSENSUS-084).
//
// POST /message stores the ledger row for a BUSY session (thinking / planning /
// tool_exec) without waking it or touching its status: the in-flight turn's
// context snapshot predates the insert, so the message is invisible to that
// turn, and once the turn settles idle nothing re-arms the session — the
// message waits with no call and no answer. markUserMessagesRead stamps every
// message a planning run saw into display_modes, so a user_message row without
// any display_modes row is exactly a mid-run arrival. The status='idle' guard
// keeps the flip away from sessions another path already owns (the same
// read-back convention the claim reaper uses), and RequestWake arms the
// follow-up turn immediately instead of waiting out the tick.
func (h *Harness) requeueArrivedUserMessages(ctx context.Context, sessionID string) bool {
	rows, err := h.db.Query(ctx, `
		SELECT me.id FROM memory_events me
		WHERE me.session_id = $1
		  AND me.type = 'user_message'
		  AND NOT EXISTS (SELECT 1 FROM display_modes dm WHERE dm.memory_id = me.id)
		LIMIT 1
	`, sessionID)
	if err != nil {
		slog.Error("harness: arrived-message requeue check failed",
			"session_id", sessionID, "error", err)
		return false
	}
	if len(rows) == 0 {
		return false // every message was seen (and consumed) by the settling run
	}
	applied, err := h.db.Query(ctx, `
		UPDATE sessions SET status = 'thinking', heartbeat_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND status = 'idle'
		RETURNING id
	`, sessionID)
	if err != nil {
		slog.Error("harness: failed to requeue session for an arrived message",
			"session_id", sessionID, "error", err)
		return false
	}
	if len(applied) == 0 {
		// Another writer moved the session off idle between the check and the
		// flip; its owner decides the next step.
		return false
	}
	slog.Info("harness: message arrived while the turn was in flight — session requeued for a follow-up turn",
		"session_id", sessionID)
	h.RequestWake(sessionID)
	return true
}

// claimVisibilityTimeout resolves the effective claim-lease visibility
// timeout: the configured value, or the default when zero (REVIEW-CONSENSUS-1).
func (h *Harness) claimVisibilityTimeout() time.Duration {
	if h.HeartbeatConfig.ClaimVisibilityTimeout > 0 {
		return h.HeartbeatConfig.ClaimVisibilityTimeout
	}
	return defaultClaimVisibilityTimeout
}

// runClaimReaper periodically reclaims stale task and session claims
// (REVIEW-CONSENSUS-1).
//
// A task whose claim has been held longer than the visibility timeout is
// presumed abandoned (its worker died mid-task) and is returned to 'pending'
// with claimed_at cleared. A planning/tool_exec session whose heartbeat has
// expired is returned to 'thinking'. Both then use the normal heartbeat path
// to be claimed again.
// Exits when ctx is cancelled.
func (h *Harness) runClaimReaper(ctx context.Context) {
	// Reap once immediately: a server restarting after a worker crash must
	// reclaim stale claims without waiting for the first tick.
	if _, err := h.reapStaleClaims(ctx); err != nil {
		slog.Error("harness: claim reaper failed", "error", err)
	}

	ticker := time.NewTicker(claimReaperInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			slog.Info("harness: claim reaper stopped")
			return
		case <-ticker.C:
			if _, err := h.reapStaleClaims(ctx); err != nil {
				slog.Error("harness: claim reaper failed", "error", err)
			}
		}
	}
}

// reapStaleClaims resets one pass worth of stale task claims to 'pending' and
// stale session claims to 'thinking'. It returns the total claims reclaimed.
func (h *Harness) reapStaleClaims(ctx context.Context) (int, error) {
	// claimed_at is TEXT (RFC3339 UTC) on SQLite and TIMESTAMPTZ on
	// Postgres, so the lease-expiry arithmetic must run on the parsed
	// timestamp, not inside SQL. Rows are read then reset in a second
	// statement so the same SQL works on both backends.
	rows, err := h.db.Query(ctx, `
		SELECT id, session_id, claimed_at FROM tasks
		WHERE status = 'in_progress' AND claimed_at IS NOT NULL
	`)
	if err != nil {
		return 0, fmt.Errorf("claim reaper: select: %w", err)
	}

	now := time.Now()
	reaped := 0
	for _, r := range rows {
		claimedAt, ok := parseClaimedAt(toString(r["claimed_at"]))
		if !ok {
			slog.Warn("harness: claim reaper skipping task with unparseable claimed_at",
				"task_id", toString(r["id"]), "claimed_at", toString(r["claimed_at"]))
			continue
		}
		held := now.Sub(claimedAt)
		if held <= h.claimVisibilityTimeout() {
			continue // lease still valid — a live worker owns this claim
		}

		taskID := toString(r["id"])
		sessionID := toString(r["session_id"])
		if err := h.db.Exec(ctx, `
			UPDATE tasks SET status = 'pending', claimed_at = NULL
			WHERE id = $1 AND status = 'in_progress'
		`, taskID); err != nil {
			slog.Error("harness: claim reaper failed to reclaim task",
				"task_id", taskID, "session_id", sessionID, "error", err)
			continue
		}
		reaped++
		slog.Warn("harness: reclaimed stale task claim",
			"task_id", taskID,
			"session_id", sessionID,
			"held_for", held.Round(time.Second),
			"visibility_timeout", h.claimVisibilityTimeout(),
		)
	}

	reapedSessions, sessionErr := h.reapStaleSessionClaims(ctx)
	if sessionErr != nil {
		return reaped, fmt.Errorf("claim reaper: sessions: %w", sessionErr)
	}
	return reaped + reapedSessions, nil
}

// reapStaleSessionClaims expires planning/tool_exec leases whose heartbeat has
// stopped. Resetting the row to thinking lets the normal dispatcher retry it;
// without this pass a killed worker leaves findActiveSessions rediscovering the
// same claim forever.
//
// DF-CONSENSUS-68 (last hop): a reaped session used to be handed straight to
// the planner no matter what work the dead worker left behind. When the
// hand-off rows are still outstanding that is exactly backwards — the planner
// runs a CONTINUATION turn with no tool result, claims the session to
// 'planning', and the executor's hand-back guard (WHERE status = 'tool_exec')
// then no-ops when the tool finally finishes. Live shape: session rests in
// 'paused'/'thinking' at iteration 1, the queued tool request is never
// resumed, and the requested file is never created. The reaper now decides the
// owner from the work that remains:
//
//   - outstanding tool requests (pending/executing/awaiting_approval) → the
//     session stays/returns to 'tool_exec', the state the executor owns, and
//     the EXECUTOR is woken. Anything the dead worker had already claimed is
//     requeued to 'pending' in the same pass so it is claimable again.
//   - nothing outstanding (the result landed before the death, or the rows are
//     terminal) → 'thinking' as before, and the planner is woken: its
//     continuation turn carries the tool results.
//   - outstanding but older than stuckToolRequestRecoveryWindow → 'paused': a
//     request nothing can claim must not re-arm the session at the lease
//     cadence forever.
func (h *Harness) reapStaleSessionClaims(ctx context.Context) (int, error) {
	rows, err := h.db.Query(ctx, `
		SELECT id, status, heartbeat_at
		FROM sessions
		WHERE status IN ('planning', 'tool_exec')
		  AND heartbeat_at IS NOT NULL
		  AND deleted_at IS NULL
	`)
	if err != nil {
		return 0, fmt.Errorf("select: %w", err)
	}

	now := time.Now()
	reaped := 0
	for _, r := range rows {
		var heartbeatAt time.Time
		if ts, ok := r["heartbeat_at"].(time.Time); ok {
			heartbeatAt = ts
		} else {
			parsed, ok := parseClaimedAt(toString(r["heartbeat_at"]))
			if !ok {
				slog.Warn("harness: claim reaper skipping session with unparseable heartbeat_at",
					"session_id", toString(r["id"]), "heartbeat_at", toString(r["heartbeat_at"]))
				continue
			}
			heartbeatAt = parsed
		}

		held := now.Sub(heartbeatAt)
		if held <= h.claimVisibilityTimeout() {
			continue // lease still valid — a live worker owns this claim
		}

		sessionID := toString(r["id"])
		previousStatus := toString(r["status"])

		// DF-CONSENSUS-68: who owns the session after recovery is decided by
		// the work the dead worker left behind, not by the status alone. A
		// crashed planning turn normally leaves no hand-off rows (the producer
		// commits them together with the tool_exec switch), but if it was
		// re-dispatched with a tool still owed, the executor — not the planner
		// — must own the next step.
		outstanding, oldestRequest, reqErr := h.outstandingToolRequests(ctx, sessionID)
		if reqErr != nil {
			slog.Error("harness: claim reaper could not read outstanding tool requests",
				"session_id", sessionID, "error", reqErr)
			continue
		}
		targetStatus := "thinking"
		if outstanding > 0 {
			targetStatus = "tool_exec"
			if !oldestRequest.IsZero() && now.Sub(oldestRequest) > stuckToolRequestRecoveryWindow {
				targetStatus = "paused"
			}
		}

		// Compare the heartbeat in the UPDATE so a worker that renewed its
		// lease after our SELECT is never reset by this reaper pass, and read
		// the affected row back (RETURNING) so a no-op write is never reported
		// as a reclaim — the reaper used to count and wake on a write that
		// could match zero rows.
		applied, err := h.db.Query(ctx, `
			UPDATE sessions
			SET status = $1, heartbeat_at = CURRENT_TIMESTAMP
			WHERE id = $2 AND status = $3 AND heartbeat_at = $4
			RETURNING id
		`, targetStatus, sessionID, previousStatus, r["heartbeat_at"])
		if err != nil {
			slog.Error("harness: claim reaper failed to reclaim session",
				"session_id", sessionID, "error", err)
			continue
		}
		if len(applied) == 0 {
			slog.Debug("harness: claim reaper skipped renewed session claim",
				"session_id", sessionID, "previous_status", previousStatus)
			continue
		}

		// The session is ours now: make the dead worker's in-flight tool work
		// claimable again (executing → pending, executed_at cleared). Pending
		// rows are already claimable and are left alone; awaiting_approval
		// rows keep their human decision.
		if targetStatus == "tool_exec" {
			if err := h.db.Exec(ctx, `
				UPDATE tool_requests
				SET status = 'pending', executed_at = NULL
				WHERE session_id = $1 AND status = 'executing'
			`, sessionID); err != nil {
				// The session is already armed for the executor, so still
				// count the reap and still wake; the next reaper pass retries
				// the requeue.
				slog.Error("harness: failed to requeue stale tool requests",
					"session_id", sessionID, "error", err)
			}
		}

		reaped++
		// Wake the owner of the state we just wrote. The planner must not be
		// dispatched while tool work is outstanding (it would run a
		// continuation turn with no result); the executor must not be waited
		// on when there is nothing for it to run; a parked session has no
		// dispatchable owner at all.
		switch targetStatus {
		case "tool_exec":
			h.requestToolWake()
		case "thinking":
			h.RequestWake(sessionID)
		}
		if targetStatus == "paused" {
			slog.Warn("harness: parked stale session with unclaimable tool work",
				"session_id", sessionID,
				"previous_status", previousStatus,
				"outstanding_tool_requests", outstanding,
				"oldest_request_age", now.Sub(oldestRequest).Round(time.Second),
				"recovery_window", stuckToolRequestRecoveryWindow,
			)
		}
		slog.Warn("harness: reclaimed stale session claim",
			"session_id", sessionID,
			"previous_status", previousStatus,
			"resume_status", targetStatus,
			"outstanding_tool_requests", outstanding,
			"held_for", held.Round(time.Second),
			"visibility_timeout", h.claimVisibilityTimeout(),
		)
	}
	return reaped, nil
}

// outstandingToolRequests counts the tool requests that still owe the session
// a result (pending, executing, awaiting_approval) and reports the creation
// time of the oldest one. Any error means the reaper cannot tell whether the
// session has unfinished work, so the caller leaves the claim alone.
func (h *Harness) outstandingToolRequests(ctx context.Context, sessionID string) (int, time.Time, error) {
	rows, err := h.db.Query(ctx, `
		SELECT created_at FROM tool_requests
		WHERE session_id = $1
		  AND status IN ('pending', 'executing', 'awaiting_approval')
	`, sessionID)
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("select outstanding tool requests: %w", err)
	}
	var oldest time.Time
	for _, r := range rows {
		createdAt, ok := r["created_at"].(time.Time)
		if !ok {
			parsed, parsedOK := parseClaimedAt(toString(r["created_at"]))
			if !parsedOK {
				// An unparseable timestamp must not park a session: treat the
				// request as fresh and let recovery run.
				continue
			}
			createdAt = parsed
		}
		if oldest.IsZero() || createdAt.Before(oldest) {
			oldest = createdAt
		}
	}
	return len(rows), oldest, nil
}

// parseClaimedAt parses the tasks.claimed_at timestamp. SQLite stores it as
// TEXT (RFC3339 UTC — the format ClaimNextReadyTask and mcp/tools.go write);
// the Postgres driver returns TIMESTAMPTZ as time.Time. Also tolerates the
// bare SQLite datetime('now') format ('2006-01-02 15:04:05', UTC) for rows
// written by hand.
func parseClaimedAt(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// findActiveSessions queries for sessions that need harness attention:
// thinking (just received a message), planning (multi-step), or tool_exec (external tool running).
// Soft-deleted sessions are excluded — a tombstoned session must never be
// claimed for an iteration (DF-CONSENSUS-28).
func (h *Harness) findActiveSessions(ctx context.Context) ([]string, error) {
	rows, err := h.db.Query(ctx, `
		SELECT id FROM sessions
		WHERE status IN ('thinking', 'planning', 'tool_exec')
		  AND deleted_at IS NULL
		LIMIT 5
	`)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range rows {
		ids = append(ids, toString(r["id"]))
	}
	return ids, nil
}

// ClaimedTask is a task that has been claimed for execution.
type ClaimedTask struct {
	ID        string
	SessionID string
}

// ClaimNextReadyTask atomically claims the next pending task.
//
// On Postgres, this uses FOR UPDATE SKIP LOCKED for concurrency safety.
// On SQLite, single-writer semantics provide natural mutual exclusion.
func (h *Harness) ClaimNextReadyTask(ctx context.Context) (*ClaimedTask, error) {
	// Use FOR UPDATE SKIP LOCKED on Postgres for concurrent safety.
	// SQLite has single-writer semantics so SKIP LOCKED is unnecessary.
	lockClause := ""
	if h.db.Backend() == db.BackendPostgres {
		lockClause = " FOR UPDATE SKIP LOCKED"
	}

	// Stamp claimed_at as the lease anchor for the visibility timeout
	// (REVIEW-CONSENSUS-1). RFC3339 UTC text works on both SQLite (TEXT
	// column) and Postgres (TIMESTAMPTZ parses RFC3339).
	claimedAt := time.Now().UTC().Format(time.RFC3339)
	query := `
		UPDATE tasks
		SET status = 'in_progress', claimed_at = $1
		WHERE status = 'pending'
		  AND id = (
		    SELECT id FROM tasks
		    WHERE status = 'pending'
		    ORDER BY priority DESC, created_at ASC
		    LIMIT 1` + lockClause + `
		  )
		RETURNING id, session_id, claimed_at
	`

	rows, err := h.db.Query(ctx, query, claimedAt)
	if err != nil {
		return nil, fmt.Errorf("claim: %w", err)
	}

	if len(rows) == 0 {
		return nil, nil
	}

	return &ClaimedTask{
		ID:        toString(rows[0]["id"]),
		SessionID: toString(rows[0]["session_id"]),
	}, nil
}
