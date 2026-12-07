// Package harness: interactive multi-turn planning (SPEC-020).
//
// The agent works through multiple turns, staging SQL, executing batches,
// reviewing results, requesting tools, and finally committing or rolling
// back. The staging buffer is persisted to the database so that crash
// recovery works reliably.
//
// Key SPEC-020 contract changes from earlier implementation:
//   - One write-intent transaction per turn: opened lazily on the turn's
//     first write (SQLite: BEGIN IMMEDIATE) and committed at the turn
//     boundary, so the SQLite write lock is never held across an LLM call
//     (INT-CI-017). Staged rows stay durable between turns and are promoted
//     by status (committed / rolled_back / failed) at the terminal action.
//   - Staging buffer persisted to staging_buffer table (not in-memory)
//   - respond action: reply to user without committing
//   - Command type system: sql, file_write, file_edit, file_delete, memory_write, tool_call_ref
//   - Transaction timeout: 60s (not 10min)
//   - Crash recovery via orphan staging cleanup
//
// axiom:trace work_item=spec-020-hardening-01 spec=specs/020-multi-turn-planning.md plan=phase-1~6 impl=internal/harness/planning.go
package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/wojons/consensus/internal/db"
	"github.com/wojons/consensus/internal/session"
	"github.com/wojons/consensus/internal/tools"
)

// ============================================================================
// Command Types (SPEC-020 §4 — canonical staging_buffer.cmd_type)
// ============================================================================

// CmdType distinguishes the type of staged command for dispatch and execution.
type CmdType string

const (
	CmdSQL         CmdType = "sql"
	CmdFileWrite   CmdType = "file_write"
	CmdFileEdit    CmdType = "file_edit"
	CmdFileDelete  CmdType = "file_delete"
	CmdMemoryWrite CmdType = "memory_write"
	CmdToolCallRef CmdType = "tool_call_ref"
)

// ============================================================================
// Buffer Status (SPEC-020 §4)
// ============================================================================

// BufferStatus tracks the lifecycle of a staging buffer entry.
type BufferStatus string

const (
	BufferStaged     BufferStatus = "staged"
	BufferExecuted   BufferStatus = "executed"
	BufferCommitted  BufferStatus = "committed"
	BufferRolledBack BufferStatus = "rolled_back"
	BufferFailed     BufferStatus = "failed"
)

// ============================================================================
// Staging Types
// ============================================================================

// StagingEntry represents a single command in the staging buffer.
// Populated from the staging_buffer database table.
type StagingEntry struct {
	ID          int64            `json:"id"`
	SessionID   string           `json:"session_id"`
	Turn        int              `json:"turn"`
	Seq         int              `json:"seq"`
	CmdType     CmdType          `json:"cmd_type"`
	Payload     []byte           `json:"payload"`
	Description string           `json:"description"`
	Executed    bool             `json:"executed"`
	Result      *json.RawMessage `json:"result,omitempty"`
	Status      BufferStatus     `json:"status"`
	CreatedAt   time.Time        `json:"created_at"`
}

// StagingBuffer represents the complete state of the agent's staging area.
type StagingBuffer struct {
	Entries  []*StagingEntry `json:"entries"`
	Turn     int             `json:"turn"`
	IsActive bool            `json:"is_active"`
}

// ============================================================================
// Planning Actions (SPEC-020 §3)
// ============================================================================

// PlanAction describes the agent's action for the current turn.
type PlanAction string

const (
	ActionStageExec PlanAction = "stage_and_execute"
	ActionStageOnly PlanAction = "stage_only"
	ActionToolCall  PlanAction = "tool_call"
	ActionCommit    PlanAction = "commit"
	ActionRollback  PlanAction = "rollback"
	ActionRespond   PlanAction = "respond"
	ActionNoOp      PlanAction = "no_op"
)

// TurnPlan represents the agent's selected action and payload for one turn.
type TurnPlan struct {
	Action             PlanAction    `json:"action"`
	StagedCommands     []StagedCmd   `json:"staged_commands,omitempty"`
	ToolRequests       []ToolRequest `json:"tool_requests,omitempty"`
	MemoryStateChanges []string      `json:"memory_state_changes,omitempty"`
	MessageToUser      string        `json:"message_to_user,omitempty"`
	Monologue          string        `json:"internal_monologue"`
	EndIteration       bool          `json:"end_iteration,omitempty"`
}

// StagedCmd describes a command the agent wants to stage.
type StagedCmd struct {
	CmdType     CmdType `json:"type"`
	Payload     string  `json:"payload"`
	Description string  `json:"description"`
}

// ============================================================================
// Planning Configuration (SPEC-020 §11)
// ============================================================================

// PlanningConfig controls the interactive planning loop.
type PlanningConfig struct {
	MaxTurns          int           `json:"max_turns"`          // max turns before auto-commit (default: 10)
	Timeout           time.Duration `json:"timeout"`            // max time for entire planning session (default: 60s)
	MaxRollbacks      int           `json:"max_rollbacks"`      // max rollbacks before forcing failure (default: 3)
	MaxStagedCommands int           `json:"max_staged_cmds"`    // max commands in staging buffer per iteration (default: 50)
	AutoCommitOnMax   bool          `json:"auto_commit_on_max"` // auto-commit when max turns hit with staged work
}

// DefaultPlanningConfig returns spec-aligned defaults.
func DefaultPlanningConfig() *PlanningConfig {
	return &PlanningConfig{
		MaxTurns:          10,
		Timeout:           180 * time.Second, // Local LLMs (LM Studio, Ollama) need more time than cloud APIs
		MaxRollbacks:      3,
		MaxStagedCommands: 50,   // SPEC-020 §11
		AutoCommitOnMax:   true, // SPEC-020 §11
	}
}

// planningConfig returns the configuration a production dispatch hands to
// RunInteractivePlanning: the spec defaults with the operator's planning
// deadline applied (harness.planning_timeout_seconds → h.PlanningTimeout,
// CONFIG-INERT-1). A zero/negative field keeps the default, so the shipped
// behavior (180s) is unchanged for every caller that never sets it.
func (h *Harness) planningConfig() *PlanningConfig {
	cfg := DefaultPlanningConfig()
	if h.PlanningTimeout > 0 {
		cfg.Timeout = h.PlanningTimeout
	}
	return cfg
}

// ============================================================================
// RunInteractivePlanning — the main entry point (SPEC-020 §5)
// ============================================================================

// RunInteractivePlanning executes the multi-turn planning loop within a single
// long-running database transaction.
//
// The loop runs until:
//   - commit: agent finalizes all staged work, transaction commits
//   - rollback + end_iteration: agent gives up, iteration ends
//   - respond: agent replies to user without committing
//   - max turns: auto-commit (if work done) or error (if idle)
//   - timeout: transaction rolled back, session marked failed
//   - max rollbacks: session terminated
func (h *Harness) RunInteractivePlanning(ctx context.Context, sessionID string, config *PlanningConfig) (*IterationResult, error) {
	if config == nil {
		config = DefaultPlanningConfig()
	}

	slog.Info("planning: starting interactive session",
		"session_id", sessionID,
		"max_turns", config.MaxTurns,
		"timeout", config.Timeout,
	)

	// Apply timeout
	ctx, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()

	// Debug-level logging to trace atomic claim
	slog.Debug("planning: attempting atomic claim", "session_id", sessionID)

	// Atomic claim: transition from thinking→planning.
	// This runs BEFORE opening the planning transaction so the claim uses
	// an unpinned pool connection. On SQLite in-memory (tests), each pool
	// connection has its own private database — running the claim inside
	// the transaction would use a separate connection and fail with
	// "no such table: sessions".
	// The WHERE status='thinking' clause prevents duplicate goroutines
	// from processing the same session on concurrent heartbeat ticks.
	// INT-CI-017 residual (S9 soak attempt6): the bare UPDATE was the one
	// planning-loop write with no busy retry — under write contention every
	// hit logged "planning: atomic claim failed ... database is locked"
	// before requeueing. A busy claim changed nothing (the exec never
	// applied), so re-running the same guarded UPDATE is safe; the
	// post-claim SELECT below still arbitrates lost races.
	if err := h.claimSessionWithRetry(ctx, sessionID); err != nil {
		slog.Error("planning: atomic claim failed", "session_id", sessionID, "error", err)
		return nil, fmt.Errorf("planning: claim session: %w", err)
	}

	// Verify we actually claimed it — another goroutine may have won the race.
	rows, err := h.db.Query(ctx, `SELECT status FROM sessions WHERE id = $1`, sessionID)
	actualStatus := "unknown"
	if err == nil && len(rows) > 0 {
		actualStatus = toString(rows[0]["status"])
	}
	slog.Debug("planning: claim result", "session_id", sessionID, "status", actualStatus, "query_err", err)
	if actualStatus != "planning" {
		slog.Info("planning: session already claimed by another worker, bailing out",
			"session_id", sessionID, "actual_status", actualStatus)
		return nil, nil // another goroutine got there first
	}

	// The run opens its write transaction lazily, on its first write, as a
	// write-intent transaction (SQLite: BEGIN IMMEDIATE). DF-CONSENSUS-074:
	// opening it up-front as a deferred transaction made the first write an
	// upgrade of a snapshot taken before the LLM call — any committed write
	// in that window (the API's per-request rate-limit accounting, a
	// mid-turn message) made that upgrade fail with SQLITE_BUSY_SNAPSHOT
	// (517), which busy_timeout cannot repair. Reads before the first write
	// ride the pool; see planningTx.
	//
	// INT-CI-017: the transaction is committed at every turn boundary (the
	// CommitBurst at the bottom of the loop) and reopens lazily on the next
	// write, so BEGIN IMMEDIATE is held only for each turn's short
	// post-response write burst — never across an h.LLMClient.Call. Before
	// this, one session pinned SQLite's single write lock from turn 1's
	// markUserMessagesRead until the terminal action, and every other
	// session's atomic claim / respond persistence failed with
	// "database is locked (5)" once busy_timeout expired.
	//
	// The transaction stays detached from the caller's short-lived context
	// (database/sql rolls a Tx back when its begin context fires, and the
	// planning deadline spans long LLM calls): planningTx opens with
	// context.Background() and each statement keeps its own context.
	tx := newPlanningTx(h.db)
	if err := tx.SetSessionContext(ctx, sessionID); err != nil {
		return nil, fmt.Errorf("planning: set session context: %w", err)
	}
	// Close the planning writer before flushing usage on every return path.
	// A deferred flush registered separately after rollback runs first in Go
	// and can deadlock against the very transaction it is waiting to close.
	pendingUsage := []capturedLLMUsage{}
	defer func() {
		if tx.IsActive() {
			_ = tx.Rollback()
		}
		h.flushPendingUsage(ctx, sessionID, pendingUsage)
	}()

	// Track state
	rollbackCount := 0
	turnsWithWork := 0
	memoryStateChanges := make([]string, 0)
	lastMonologue := "" // BUG-014: kept for the max-turns auto-commit reply

	// Read initial context
	ic, err := h.ReadActiveContext(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("planning: initial context: %w", err)
	}

	// DF-CONSENSUS-083: sessions.planning_max_turns is the PER-PLANNING-RUN
	// turn budget, not a lifetime counter. Copy the caller's config first so
	// the override below never mutates the caller's struct (tests reuse
	// config structs across runs). The session row governs a run ONLY when
	// the caller left the spec default in place — production dispatch passes
	// h.planningConfig() (the default), so the session knob is what
	// production runs honor; a caller that explicitly customized MaxTurns
	// (executor tests cap runs at 1-2 turns) keeps its bound. `turn` restarts
	// at 1 on every new user message, so ordinary multi-turn chat never
	// accumulates against the budget, while a single run is hard capped at
	// planning_max_turns provider calls (the max-turns path below). The old
	// lifetime comparison — `sessions.iteration >= planning_max_turns` in
	// checkToolHandoffBudget — refused every tool hand-off after ~10 ordinary
	// messages and had no operator remedy. sessions.iteration keeps advancing
	// for billing and progress reporting; it no longer gates tool hand-offs.
	runCfg := *config
	config = &runCfg
	if ic.MaxIterations > 0 && ic.MaxIterations != config.MaxTurns &&
		config.MaxTurns == DefaultPlanningConfig().MaxTurns {
		slog.Info("planning: applying the session's turn budget to this planning run",
			"session_id", sessionID, "planning_max_turns", ic.MaxIterations)
		config.MaxTurns = ic.MaxIterations
	}

	// DF-CONSENSUS-070 / SCN-CONSENSUS-010: a turn that follows a tool
	// hand-off must SEE both the call it made and what the tool returned.
	// DF-070 injected only the output blob, which the model read as context
	// but not as an action it had already taken — so it re-issued the call and
	// the session looped until the scenario runner timed out (16 identical
	// bash requests, iteration stuck at 1). The continuation now carries the
	// assistant turn (the tool call, verbatim in the protocol the model emits)
	// followed by the tool result: a real transcript, not a results blob.
	// Read once, before the loop starts writing through the iteration
	// transaction (this read rides a pool connection and must not contend with
	// the tx's write lock).
	toolExchanges := h.formatToolExchangesForTurn(ctx, sessionID)

	// DF-CONSENSUS-6-R2: replay the session's prior conversational turns (the
	// exchanges already settled in earlier iterations) the same way — read
	// once, on the pool connection, before the loop claims the write lock.
	// The pending user turns are excluded: buildPlanningMessages delivers them
	// as the current question.
	priorTurns := h.formatConversationHistoryForTurn(ctx, sessionID, pendingUserMessageIDs(ic))

	// Main planning loop
	for turn := 1; turn <= config.MaxTurns; turn++ {
		// Check timeout
		select {
		case <-ctx.Done():
			return h.handlePlanningTimeout(ctx, tx, sessionID, turn, ctx.Err())
		default:
		}

		// Load staging buffer through the open transaction so this turn can see
		// staged commands and failures written by prior turns before commit.
		buffer, err := h.loadStagingBufferWith(ctx, tx, sessionID)
		if err != nil {
			return h.handlePlanningError(ctx, tx, sessionID, err)
		}
		buffer.Turn = turn

		// Format turn context and call LLM
		turnContext := h.formatTurnContextV2(ic, buffer, turn, config, memoryStateChanges)
		messages := h.buildPlanningMessages(ic, buffer, turn, config, turnContext, priorTurns, toolExchanges)

		output, err := h.LLMClient.Call(ctx, messages)
		if err != nil {
			slog.Error("planning: LLM call failed", "turn", turn, "error", err)
			return h.handleLLMPlanningError(ctx, tx, sessionID, err)
		}

		usage, usageErr := h.captureLLMUsage(ctx, sessionID, ic.Iteration, output)
		if usageErr != nil {
			return h.handlePlanningError(ctx, tx, sessionID, fmt.Errorf("capture LLM usage: %w", usageErr))
		}
		// Held for the durable flush below; never written through tx — the
		// iteration's terminal path (commit OR rollback) must not decide
		// whether paid usage reaches the ledger (DF-CONSENSUS-27).
		pendingUsage = append(pendingUsage, usage)

		// Parse into TurnPlan
		plan := h.outputToTurnPlanV2(output.Output)

		// Check the configured budget after each LLM call. Usage persistence
		// happens in its own committed transaction at iteration end (the
		// pendingUsage flush), not through the best-effort tracker.
		if h.BillingTracker != nil {
			exceeded, bErr := h.BillingTracker.BudgetCheck(ctx, sessionID, ic.BudgetLimitCents)
			if bErr != nil {
				slog.Error("planning: budget check failed", "session_id", sessionID, "error", bErr)
			}
			if exceeded {
				slog.Warn("planning: budget exceeded", "session_id", sessionID)
				// The consumption stamps are still uncommitted. Discard them
				// before the pool writes the pause, leaving the question pending.
				if err := tx.Rollback(); err != nil {
					return nil, fmt.Errorf("planning: rollback before budget pause: %w", err)
				}
				if err := h.db.Exec(ctx,
					`UPDATE sessions SET status = 'paused', heartbeat_at = CURRENT_TIMESTAMP WHERE id = $1`,
					sessionID); err != nil {
					slog.Error("planning: failed to pause session for budget", "session_id", sessionID, "error", err)
				}
				return nil, nil
			}
		}

		// Check the pool-backed budget before taking the SQLite writer; otherwise
		// competing writers can exhaust the pool while this writer waits to read.
		// A successful first response consumes only messages this run observed.
		if turn == 1 {
			var consumeErr error
			tx, consumeErr = h.markUserMessagesReadWithRetry(ctx, tx, sessionID, ic.Iteration, ic.PendingUserMessages)
			if consumeErr != nil {
				return h.handlePlanningError(ctx, tx, sessionID, fmt.Errorf("consume user messages: %w", consumeErr))
			}
		}

		// Save monologue as audit entry
		_ = h.WriteAuditLog(ctx, &AuditEntry{
			SessionID:   sessionID,
			Monologue:   plan.Monologue,
			SQLExecuted: nil,
			Result:      "planning_turn",
		})

		// Dispatch based on action
		switch plan.Action {
		case ActionStageExec, ActionStageOnly:
			if len(plan.StagedCommands) == 0 {
				slog.Warn("planning: no commands staged", "turn", turn)
				continue
			}

			// Enforce buffer limit (HARDEN-PLAN-BUF)
			currentCount := len(buffer.Entries)
			if currentCount+len(plan.StagedCommands) > config.MaxStagedCommands {
				slog.Error("planning: buffer limit hit", "current", currentCount, "adding", len(plan.StagedCommands), "max", config.MaxStagedCommands)
				return h.handlePlanningError(ctx, tx, sessionID,
					fmt.Errorf("staging buffer limit exceeded (%d)", config.MaxStagedCommands))
			}

			// Insert into staging_buffer table
			exec := plan.Action == ActionStageExec
			for i, cmd := range plan.StagedCommands {
				entry := &StagingEntry{
					SessionID:   sessionID,
					Turn:        turn,
					Seq:         i + 1,
					CmdType:     cmd.CmdType,
					Payload:     []byte(cmd.Payload),
					Description: cmd.Description,
					Status:      BufferStaged,
				}

				if err := h.insertStagingEntry(ctx, tx, sessionID, entry, config); err != nil {
					return h.handlePlanningError(ctx, tx, sessionID, fmt.Errorf("insert staging entry: %w", err))
				}

				if exec {
					// Execute within the open transaction
					result, execErr := h.executeStagedEntry(ctx, tx, entry, ic.Iteration, ic.TrustLevel)
					if execErr != nil {
						// Don't fail the whole session — persist the failure so the agent can recover next turn.
						failureResult, _ := json.Marshal(map[string]string{
							"status": string(BufferFailed),
							"error":  execErr.Error(),
						})
						failureRaw := json.RawMessage(failureResult)
						_ = h.updateStagingStatus(ctx, tx, entry.ID, BufferFailed, &failureRaw)
						slog.Warn("planning: staged command failed", "turn", turn, "cmd_type", cmd.CmdType, "error", execErr)

						// If the error breaks the transaction, rollback and fail
						if !tx.IsActive() {
							return h.handlePlanningError(ctx, tx, sessionID, execErr)
						}
					} else {
						_ = h.updateStagingResult(ctx, tx, entry.ID, result)
					}
				}
			}

			turnsWithWork++
			slog.Info("planning: commands staged", "turn", turn, "count", len(plan.StagedCommands), "executed", exec)

		case ActionToolCall:
			// APPROV-GATE-001 §4.3: before dispatching a tool call, check
			// whether any requested tool requires HITL approval. A
			// requires_approval tool on this path previously bypassed the
			// gate entirely (findings.md §4.3: no approval_requests row, no
			// paused session) — here it creates the approval request and
			// suspends the session in 'paused' instead of 'tool_exec',
			// mirroring the legacy path's handleApprovalGated semantics.
			gated, gErr := h.planHasGatedTools(ctx, sessionID, plan)
			if gErr != nil {
				return h.handlePlanningError(ctx, tx, sessionID, gErr)
			}
			if gated {
				// Close the planning tx BEFORE creating approvals: the tx
				// holds the SQLite WAL write lock from turn 1
				// (markUserMessagesRead), and CreateToolApprovalRequest
				// writes through the pool — creating inside the open tx
				// would deadlock on SQLITE_BUSY. Same suspension convention
				// as handleToolCallDuringPlanning below (the iteration tx
				// rolls back; consumed user messages stay pending, which is
				// correct for a pause — the operator sees them again after
				// the approval resolves).
				result, err := h.handleApprovalGatedSuspension(ctx, tx, sessionID, plan, turn)
				if err != nil {
					return h.handlePlanningError(ctx, tx, sessionID, err)
				}
				return result, nil
			}
			slog.Info("planning: tool call requested", "turn", turn, "tools", len(plan.ToolRequests))
			// Suspend FIRST, then persist the hand-off rows on a fresh
			// connection. The tool_call_ref entries are the payload the
			// external tool executor reads after suspension — writing them
			// inside the planning tx destroyed them with its rollback
			// (handleToolCallDuringPlanning), leaving suspended sessions
			// with an empty hand-off (H3 E2E, 2026-09-12).
			result, err := h.handleToolCallDuringPlanning(ctx, tx, sessionID, plan, turn, ic.Iteration, ic.MaxIterations)
			if err != nil {
				return nil, err
			}
			for i, tr := range plan.ToolRequests {
				payload, _ := json.Marshal(tr)
				entry := &StagingEntry{
					SessionID:   sessionID,
					Turn:        turn,
					Seq:         i + 1,
					CmdType:     CmdToolCallRef,
					Payload:     payload,
					Description: fmt.Sprintf("tool_call: %s", tr.ToolName),
					Status:      BufferExecuted,
				}
				if insErr := h.insertStagingEntryDurable(ctx, sessionID, entry); insErr != nil {
					slog.Error("planning: failed to persist tool_call_ref", "session_id", sessionID, "error", insErr)
				}
			}
			return result, nil

		case ActionCommit:
			// Apply memory_state_changes before commit (HARDEN-PLAN-MEM)
			if len(plan.MemoryStateChanges) > 0 {
				memoryStateChanges = append(memoryStateChanges, plan.MemoryStateChanges...)
			}
			if err := h.applyMemoryStateChanges(ctx, tx, sessionID, ic.TrustLevel, memoryStateChanges); err != nil {
				return h.handlePlanningError(ctx, tx, sessionID, fmt.Errorf("commit: memory state changes: %w", err))
			}

			return h.handleCommitV2(ctx, tx, sessionID, turn, ic.Iteration, memoryStateChanges, plan.MessageToUser)

		case ActionRollback:
			rollbackCount++
			if rollbackCount > config.MaxRollbacks {
				slog.Error("planning: max rollbacks exceeded", "count", rollbackCount, "max", config.MaxRollbacks)
				return h.handleMaxRollbacksV2(ctx, tx, sessionID, turn)
			}
			// Rollback and reset in-memory state. Rows staged by earlier turns
			// are already durable (the INT-CI-017 turn-boundary commit), so
			// discarding them is a status transition on committed rows rather
			// than a transaction rollback; the buffer the next turn loads then
			// matches what a physical rollback used to show (empty).
			slog.Info("planning: rolling back", "turn", turn, "rollback_count", rollbackCount)

			if plan.EndIteration {
				return h.handleRollbackAndEnd(ctx, tx, sessionID, turn, plan.MessageToUser)
			}

			// Re-open a fresh transaction for retry. The lazy transaction
			// re-opens on its next write (again as a write-intent BEGIN on
			// SQLite), so it can never rejoin the rolled-back snapshot.
			_ = tx.Rollback()
			tx.reopen()
			_ = tx.SetSessionContext(ctx, sessionID)
			memoryStateChanges = nil // clear pending changes
			if discardErr := h.db.Exec(ctx, `
				UPDATE staging_buffer SET status = 'rolled_back'
				WHERE session_id = $1 AND status IN ('staged', 'executed')
			`, sessionID); discardErr != nil {
				slog.Error("planning: failed to mark rolled-back staging rows",
					"session_id", sessionID, "error", discardErr)
			}

		case ActionRespond:
			slog.Info("planning: responding to user", "turn", turn)
			return h.handleRespond(ctx, tx, sessionID, ic.Iteration, plan)

		case ActionNoOp:
			slog.Info("planning: no-op turn", "turn", turn)
		}

		// INT-CI-017: commit the turn's durable prefix at the turn boundary,
		// BEFORE the next LLM call. Terminal actions (commit / respond /
		// rollback+end / tool hand-off) returned above, so this only runs for
		// turns that continue the loop — exactly the window in which the write
		// lock used to be pinned across h.LLMClient.Call latency.
		if err := tx.CommitBurst(); err != nil {
			return h.handlePlanningError(ctx, tx, sessionID, err)
		}

		// Refresh context for next turn
		ic, _ = h.ReadActiveContext(ctx, sessionID)
		lastMonologue = plan.Monologue
	}

	// Max turns reached
	if turnsWithWork > 0 && config.AutoCommitOnMax {
		slog.Info("planning: max turns reached, auto-committing", "turns_with_work", turnsWithWork)
		if err := h.applyMemoryStateChanges(ctx, tx, sessionID, ic.TrustLevel, memoryStateChanges); err != nil {
			return h.handlePlanningError(ctx, tx, sessionID, err)
		}
		// BUG-014: persist a reply so synchronous waiters can return. A
		// turn with a non-empty message_to_user is still promoted to
		// respond (DF-CONSENSUS-072) and returned before the loop
		// exhausted — this branch only handles turns whose message_to_user
		// was empty, and it used to settle the iteration with NO response
		// event, leaving a synchronous waiter no answer to pick up. The
		// last monologue (fallback: deterministic summary) rides the
		// existing handleCommitV2 reply-persistence path.
		reply := strings.TrimSpace(lastMonologue)
		if reply == "" {
			reply = "max turns reached; committed staged changes"
		}
		return h.handleCommitV2(ctx, tx, sessionID, config.MaxTurns, ic.Iteration, memoryStateChanges, reply)
	}

	slog.Warn("planning: max turns reached with no productive work")

	// Deferred cleanup: ensure session always ends up idle regardless of which path
	// is taken below. Without this, if handleCommitV2 fails (e.g., transaction state
	// is compromised), the session stays stuck in its current status forever.
	defer func() {
		if err := h.db.Exec(ctx,
			`UPDATE sessions SET status = 'idle', heartbeat_at = CURRENT_TIMESTAMP WHERE id = $1 AND status NOT IN ('idle','failed','paused')`,
			sessionID); err != nil {
			slog.Error("planning: failed to update session status to idle after max turns",
				"session_id", sessionID, "error", err)
		}
	}()

	// Apply any memory_state_changes and commit (even if no staged commands —
	// the agent might have intended to commit pure memory changes)
	var finalMsg string
	if len(memoryStateChanges) > 0 {
		if err := h.applyMemoryStateChanges(ctx, tx, sessionID, ic.TrustLevel, memoryStateChanges); err != nil {
			return h.handlePlanningError(ctx, tx, sessionID, err)
		}
		result, err := h.handleCommitV2(ctx, tx, sessionID, config.MaxTurns, ic.Iteration, memoryStateChanges, "")
		if err != nil {
			return result, err
		}
		finalMsg = result.ErrorInjected
	} else {
		_ = tx.Rollback()
		// BUG FIX: tx is rolled back, so we must update session status outside the transaction.
		// Without this, the session remains stuck in "planning" forever.
		if err := h.db.Exec(ctx, `UPDATE sessions SET status = 'idle', heartbeat_at = CURRENT_TIMESTAMP WHERE id = $1`, sessionID); err != nil {
			slog.Error("planning: failed to update session status to idle after no productive work", "session_id", sessionID, "error", err)
		}
	}

	return &IterationResult{
		Status:        "warning",
		ErrorInjected: fmt.Sprintf("max turns (%d) reached: %s", config.MaxTurns, finalMsg),
		NextStatus:    string(session.StatusIdle),
	}, nil
}

// ============================================================================
// Staging Buffer Persistence (HARDEN-PLAN-02)
// ============================================================================

func (h *Harness) insertStagingEntry(ctx context.Context, tx db.Tx, sessionID string, entry *StagingEntry, config *PlanningConfig) error {
	payloadJSON, err := json.Marshal(string(entry.Payload))
	if err != nil {
		payloadJSON, _ = json.Marshal(entry.Payload)
	}

	row, err := tx.QueryRow(ctx, `
		INSERT INTO staging_buffer
			(session_id, iteration, turn, seq, cmd_type, payload, description, status, created_at)
		VALUES ($1, 0, $2, $3, $4, $5, $6, $7, CURRENT_TIMESTAMP)
		RETURNING id
	`, sessionID, entry.Turn, entry.Seq, string(entry.CmdType),
		string(payloadJSON), entry.Description, string(entry.Status))
	if err != nil {
		return err
	}
	entry.ID = toInt64(row["id"])
	return nil
}

// insertStagingEntryDurable persists a staging entry outside the planning
// transaction, on a fresh connection. Used for tool_call_ref hand-off rows
// that must SURVIVE the planning-tx rollback when the loop suspends to
// tool_exec — the external executor reads them after suspension.
func (h *Harness) insertStagingEntryDurable(ctx context.Context, sessionID string, entry *StagingEntry) error {
	payloadJSON, err := json.Marshal(string(entry.Payload))
	if err != nil {
		payloadJSON, _ = json.Marshal(entry.Payload)
	}
	return h.db.Exec(ctx, `
		INSERT INTO staging_buffer
			(session_id, iteration, turn, seq, cmd_type, payload, description, status, created_at)
		VALUES ($1, 0, $2, $3, $4, $5, $6, $7, CURRENT_TIMESTAMP)
	`, sessionID, entry.Turn, entry.Seq, string(entry.CmdType),
		string(payloadJSON), entry.Description, string(entry.Status))
}

func (h *Harness) updateStagingStatus(ctx context.Context, tx db.Tx, entryID int64, status BufferStatus, result *json.RawMessage) error {
	var resultJSON any
	if result != nil {
		resultJSON = string(*result)
	}
	return tx.Exec(ctx, `
		UPDATE staging_buffer SET status = $1, executed = $2, executed_at = CURRENT_TIMESTAMP, result = $4
		WHERE id = $3
	`, string(status), status == BufferExecuted, entryID, resultJSON)
}

func (h *Harness) updateStagingResult(ctx context.Context, tx db.Tx, entryID int64, result *json.RawMessage) error {
	return tx.Exec(ctx, `
		UPDATE staging_buffer SET status = 'executed', result = $1, executed = true, executed_at = CURRENT_TIMESTAMP
		WHERE id = $2
	`, string(*result), entryID)
}

func (h *Harness) executeStagedEntry(ctx context.Context, tx db.Tx, entry *StagingEntry, iteration int64, trustLevel string) (*json.RawMessage, error) {
	switch entry.CmdType {
	case CmdSQL:
		sqlStr := string(entry.Payload)
		if sqlStr == "" {
			return nil, fmt.Errorf("empty SQL payload")
		}
		// REVIEW-CONSENSUS-20261205-01: staged SQL must pass the SAME policy
		// pipeline as the commit path (executeStatement →
		// prepareStatementForExecution) BEFORE it touches the database. The
		// staged path previously ran agent SQL raw inside a SAVEPOINT with no
		// Sanitize, no tier-policy enforcement, no table whitelist, and no
		// secret injection — a low-trust session could stage DDL or writes to
		// non-whitelisted tables that the commit path would reject.
		//
		// Policy rejections happen BEFORE the SAVEPOINT is created, so a
		// rejected statement never touches the transaction at all — strictly
		// stronger than savepoint isolation, and the tx stays usable.
		prepared, _, err := h.prepareStatementForExecution(sqlStr, entry.SessionID, trustLevel)
		if err != nil {
			return nil, err
		}
		if prepared == "" {
			// Statement sanitized to a no-op; mirror the commit path.
			result, _ := json.Marshal(map[string]string{"status": "ok"})
			return (*json.RawMessage)(&result), nil
		}
		// Isolate the statement in a SAVEPOINT so a SQL error can't poison
		// the surrounding transaction. Backend isolation boundary: on SQLite
		// (modernc driver) a failed statement can mark the tx done (e.g.
		// "no such column"), after which the NEXT turn's insert dies with
		// "transaction has already been committed or rolled back" — killing
		// the whole planning session; on Postgres any error inside a tx
		// poisons it until ROLLBACK. The SAVEPOINT confines the failure on
		// both backends, which share this code path.
		if err := tx.Exec(ctx, "SAVEPOINT staged_exec"); err != nil {
			return nil, fmt.Errorf("sql: savepoint: %w", err)
		}
		if err := tx.Exec(ctx, prepared); err != nil {
			// Roll back only this statement's effects; the tx stays usable.
			_ = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT staged_exec")
			_ = tx.Exec(ctx, "RELEASE SAVEPOINT staged_exec")
			return nil, fmt.Errorf("sql: %w", err)
		}
		if err := tx.Exec(ctx, "RELEASE SAVEPOINT staged_exec"); err != nil {
			return nil, fmt.Errorf("sql: release savepoint: %w", err)
		}
		result, _ := json.Marshal(map[string]string{"status": "ok"})
		return (*json.RawMessage)(&result), nil

	case CmdFileWrite, CmdFileEdit, CmdFileDelete:
		// File operations go through tool_registry
		result, _ := json.Marshal(map[string]string{"status": "staged", "note": "file operations executed via tool_registry"})
		return (*json.RawMessage)(&result), nil

	case CmdMemoryWrite:
		// Memory writes deferred to commit time
		result, _ := json.Marshal(map[string]string{"status": "will_apply_at_commit"})
		return (*json.RawMessage)(&result), nil

	case CmdToolCallRef:
		// Tool calls are executed outside the transaction
		result, _ := json.Marshal(map[string]string{"status": "executing"})
		return (*json.RawMessage)(&result), nil

	default:
		return nil, fmt.Errorf("unknown command type: %s", entry.CmdType)
	}
}

type stagingBufferQuerier interface {
	Query(ctx context.Context, query string, args ...any) ([]db.Row, error)
}

// loadStagingBuffer reads committed staging entries for callers outside the
// planning transaction.
func (h *Harness) loadStagingBuffer(ctx context.Context, sessionID string) (*StagingBuffer, error) {
	return h.loadStagingBufferWith(ctx, h.db, sessionID)
}

// loadStagingBufferWith reads through the supplied database or transaction.
func (h *Harness) loadStagingBufferWith(ctx context.Context, queryer stagingBufferQuerier, sessionID string) (*StagingBuffer, error) {
	rows, err := queryer.Query(ctx, `
		SELECT id, session_id, turn, seq, cmd_type, payload, description, executed, result, status, created_at
		FROM staging_buffer
		WHERE session_id = $1 AND status IN ('staged', 'executed', 'failed')
		ORDER BY turn, seq
	`, sessionID)
	if err != nil {
		if isTableNotFound(err) {
			return &StagingBuffer{IsActive: true}, nil
		}
		return nil, fmt.Errorf("load staging: %w", err)
	}

	buffer := &StagingBuffer{IsActive: true}
	for _, r := range rows {
		entry := &StagingEntry{
			ID:          toInt64(r["id"]),
			SessionID:   toString(r["session_id"]),
			Turn:        toIntHelper(r["turn"]),
			Seq:         toIntHelper(r["seq"]),
			CmdType:     CmdType(toString(r["cmd_type"])),
			Description: toString(r["description"]),
			Status:      BufferStatus(toString(r["status"])),
		}
		if raw, ok := r["payload"]; ok {
			if b, ok := raw.([]byte); ok {
				entry.Payload = b
			} else {
				entry.Payload, _ = json.Marshal(raw)
			}
		}
		if exec, ok := r["executed"]; ok {
			entry.Executed = toBoolHelper(exec)
		}
		if raw, ok := r["result"]; ok && raw != nil {
			result, _ := json.Marshal(raw)
			entry.Result = (*json.RawMessage)(&result)
		}
		buffer.Entries = append(buffer.Entries, entry)
	}
	return buffer, nil
}

// applyMemoryStateChanges executes memory_state_changes within the transaction before commit.
func (h *Harness) applyMemoryStateChanges(ctx context.Context, tx db.Tx, sessionID string, trustLevel string, changes []string) error {
	if len(changes) == 0 {
		return nil
	}
	for _, stmt := range changes {
		if err := h.executeStatement(ctx, tx, stmt, sessionID, trustLevel); err != nil {
			return fmt.Errorf("memory_state_change %q: %w", stmt, err)
		}
	}
	return nil
}

// ============================================================================
// Action Handlers (with tx parameter)
// ============================================================================

func (h *Harness) handleCommitV2(ctx context.Context, tx db.Tx, sessionID string, turn int, iteration int64, memoryStateChanges []string, replyToUser string) (*IterationResult, error) {
	slog.Info("planning: committing", "turn", turn)

	// DF-CONSENSUS-084: a turn that finalizes the iteration AND answers the
	// user used to drop message_to_user here — handleRespond was the only
	// writer of the durable text_block, so a continuation turn ending with
	// {"system_actions":["commit"],"message_to_user":"..."} was billed by the
	// deferred usage flush, consumed its input messages, and left NO reply:
	// no memory_events text_block, sessions.last_message stayed null. The
	// reply persists inside the same transaction as the commit, so an
	// iteration can never settle with a paid answer missing.
	if strings.TrimSpace(replyToUser) != "" {
		if err := tx.Exec(ctx, `
			INSERT INTO memory_events (type, content, session_id, iteration_created, created_at)
			VALUES ('text_block', $1, $2, $3, CURRENT_TIMESTAMP)
		`, replyToUser, sessionID, iteration); err != nil {
			return nil, fmt.Errorf("commit: persist assistant reply: %w", err)
		}
	}

	// Mark all staging entries as committed
	if err := tx.Exec(ctx, `
		UPDATE staging_buffer SET status = 'committed'
		WHERE session_id = $1 AND status IN ('staged', 'executed')
	`, sessionID); err != nil {
		return nil, fmt.Errorf("commit: update staging: %w", err)
	}

	// Update session to idle
	if err := tx.Exec(ctx, `
		UPDATE sessions SET status = 'idle', heartbeat_at = CURRENT_TIMESTAMP, iteration = iteration + 1
		WHERE id = $1
	`, sessionID); err != nil {
		return nil, fmt.Errorf("commit: update session: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	// Successful planning run — a clean LLM round-trip breaks any
	// consecutive-error streak (DOGFOOD-003) and any provider-shape parse
	// streak (SCN-CONSENSUS-032).
	h.resetConsecutiveErrors(ctx, sessionID)
	h.resetProviderShapeParse(ctx, sessionID)

	return &IterationResult{
		Status:     "success",
		NextStatus: string(session.StatusIdle),
	}, nil
}

func (h *Harness) handleRespond(ctx context.Context, tx *planningTx, sessionID string, iteration int64, plan TurnPlan) (*IterationResult, error) {
	message := strings.TrimSpace(plan.MessageToUser)
	if message == "" {
		return h.handlePlanningError(ctx, tx, sessionID, fmt.Errorf("respond action requires message_to_user"))
	}

	// INT-CI-017 residual: after the final LLM call this persist lazily
	// reopens the planning transaction (BEGIN IMMEDIATE) — the first writer
	// to grab SQLite's write lock after the turn-boundary CommitBurst. Under
	// concurrent sibling write bursts that BEGIN can wait out busy_timeout
	// and fail with "database is locked (5)"; the S9 soak (attempt5) showed
	// the error propagating and HARD-FAILING the session directly from here
	// ("respond: persist assistant message: planning: begin tx: ..."). The
	// failure is retryable writer contention, not a genuine rollback case,
	// so the persist routes through the same bounded busy-retry seam as the
	// turn-boundary writes. On a genuine failure (non-busy, or budget
	// exhausted) the error propagates to handlePlanningError, which rolls
	// back — rollback semantics unchanged.
	var persistErr error
	tx, persistErr = retryOnSQLiteBusy(ctx, tx, sessionID, func(currentTx *planningTx) error {
		return currentTx.Exec(ctx, `
			INSERT INTO memory_events (type, content, session_id, iteration_created, created_at)
			VALUES ('text_block', $1, $2, $3, CURRENT_TIMESTAMP)
		`, message, sessionID, iteration)
	})
	if persistErr != nil {
		return h.handlePlanningError(ctx, tx, sessionID, fmt.Errorf("respond: persist assistant message: %w", persistErr))
	}
	if err := tx.Exec(ctx, `
		UPDATE sessions
		SET status = 'idle', heartbeat_at = CURRENT_TIMESTAMP, iteration = iteration + 1
		WHERE id = $1
	`, sessionID); err != nil {
		return h.handlePlanningError(ctx, tx, sessionID, fmt.Errorf("respond: update session: %w", err))
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("respond: commit: %w", err)
	}

	h.resetConsecutiveErrors(ctx, sessionID)
	h.resetProviderShapeParse(ctx, sessionID)
	return &IterationResult{
		Status:     "success",
		NextStatus: string(session.StatusIdle),
		AuditEntry: AuditEntry{
			SessionID: sessionID,
			Monologue: plan.Monologue,
			Result:    "responded",
		},
	}, nil
}

// conversationHistoryInPromptLimit bounds how many prior conversational turns
// (user messages + assistant replies) one planning prompt replays: the most
// recent ones carry the context the current question builds on.
const conversationHistoryInPromptLimit = 60

// conversationHistoryContentLimit bounds one prior turn inside the prompt
// (memory_events rows are unbounded in size — too much for one message).
const conversationHistoryContentLimit = 4000

// pendingUserMessageIDs collects the ledger ids of the user turns the current
// iteration delivers as its question, so the history replay does not repeat
// them (buildPlanningMessages appends the pending turns separately).
func pendingUserMessageIDs(ic *IterationContext) map[int64]bool {
	ids := make(map[int64]bool, len(ic.PendingUserMessages))
	for _, pending := range ic.PendingUserMessages {
		ids[pending.ID] = true
	}
	return ids
}

// formatConversationHistoryForTurn renders the session's prior conversational
// turns — user_message rows the current iteration is not delivering, and the
// text_block replies that answered them — as ordered transcript messages.
//
// DF-CONSENSUS-6-R2: a second user turn entered a fresh planning run whose
// prompt held only the new question. The earlier user_message was consumed at
// its own iteration (display_modes 'hidden') and excluded from every later
// context read, so the recorded turn-2 provider request lacked the turn-1 text
// entirely — the chat was stateless and the model could not answer "what did I
// just say?". Same replay discipline as SCN-CONSENSUS-010's tool exchanges
// (formatToolExchangesForTurn): read once before the loop on a pool
// connection (the iteration transaction holds the SQLite WAL write lock from
// turn 1), render oldest-first, fail soft — an unreadable ledger degrades to
// the pre-existing prompt instead of failing the turn.
func (h *Harness) formatConversationHistoryForTurn(ctx context.Context, sessionID string, excludeIDs map[int64]bool) []Message {
	if h.db == nil {
		return nil
	}

	rows, err := h.db.Query(ctx, `
		SELECT me.id, me.type, COALESCE(me.content, '') AS content
		FROM memory_events me
		WHERE me.session_id = $1
		  AND me.type IN ('user_message', 'text_block')
		ORDER BY me.id DESC
		LIMIT $2
	`, sessionID, conversationHistoryInPromptLimit)
	if err != nil {
		slog.Warn("planning: conversation history unavailable for turn context",
			"session_id", sessionID, "error", err)
		return nil
	}

	// Query is newest-first so LIMIT keeps the most recent turns; render
	// oldest-first so the model reads the conversation in order.
	messages := make([]Message, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		if excludeIDs[toInt64(row["id"])] {
			continue // the pending question is appended separately
		}
		content := toString(row["content"])
		if content == "" {
			continue
		}
		if runes := []rune(content); len(runes) > conversationHistoryContentLimit {
			content = string(runes[:conversationHistoryContentLimit]) + "…(truncated)"
		}
		role := "user"
		if toString(row["type"]) == "text_block" {
			role = "assistant"
		}
		messages = append(messages, Message{Role: role, Content: content})
	}
	return messages
}

func (h *Harness) buildPlanningMessages(ic *IterationContext, buffer *StagingBuffer, turn int, config *PlanningConfig, turnContext string, history []Message, toolExchanges []Message) []Message {
	messages := []Message{
		{Role: "system", Content: h.formatPlanningSystemPromptV2(ic, buffer, turn, config)},
		{Role: "user", Content: turnContext},
	}
	// DF-CONSENSUS-6-R2: replay the prior conversational turns (earlier user
	// messages and the assistant replies that answered them) BEFORE the current
	// question, so a follow-up turn reads as a transcript of the conversation
	// instead of a fresh question with no history.
	messages = append(messages, history...)
	// The pending turns are the question for this iteration, not one-shot
	// delivery metadata. Include them on every LLM call until iteration rollover.
	for _, pending := range ic.PendingUserMessages {
		messages = append(messages, Message{Role: "user", Content: pending.Content})
	}
	// SCN-CONSENSUS-010: replay the tool exchange (assistant tool call, then
	// the tool's result) AFTER the user turn that asked for it, so a
	// continuation turn reads as a transcript of what already happened
	// instead of a fresh question plus a detached results blob.
	messages = append(messages, toolExchanges...)
	return messages
}

const (
	// sqliteBusyMaxRetries / sqliteBusyBackoffBase bound the shared
	// retry-with-backoff seam for the planning loop's contended SQLite
	// writes (atomic claim, user-message consumption, INT-CI-017 respond
	// persist).
	//
	// Each retry attempt's statement waits out the FULL busy_timeout (5s)
	// before failing with SQLITE_BUSY, so the seam's contention protection
	// is roughly (sqliteBusyMaxRetries+1) × busy_timeout. The S9 soak
	// attempt6 (5 sessions, 3600s) showed waiter starvation windows of
	// 15-25s: SQLite's busy queue gives a waiter no FIFO guarantee, and
	// with five sessions continuously churning requeue→claim→respond
	// writes a BEGIN that loses each grant can starve through several
	// full busy_timeout budgets. The previous budget (3 retries ≈ 20s of
	// protection) was exhausted twice, surfacing
	// "respond: persist assistant message: planning: begin tx: ... database
	// is locked (5)" and hard-failing sessions 1+3. 6 retries ≈ 35s of
	// protection covers the observed windows with headroom while staying
	// bounded well under the 180s planning-run timeout. This is production
	// write-path retry budget, NOT a busy_timeout change.
	sqliteBusyMaxRetries  = 6
	sqliteBusyBackoffBase = 10 * time.Millisecond
)

type sqliteCodeError interface {
	Code() int
}

// isSQLiteBusyError recognizes both SQLITE_BUSY (5) and extended busy codes
// such as SQLITE_BUSY_SNAPSHOT (517). Extended SQLite codes keep the primary
// result code in their low byte.
func isSQLiteBusyError(err error) bool {
	var codeErr sqliteCodeError
	return errors.As(err, &codeErr) && codeErr.Code()&0xff == 5
}

// claimSessionWithRetry is the atomic claim's bounded busy-retry seam
// (INT-CI-017 residual): the claim runs as a pool write before the planning
// transaction exists, so planningTx-based recovery cannot cover it. The
// guarded UPDATE is re-run up to sqliteBusyMaxRetries times on busy-class
// errors (SQLITE_BUSY / SQLITE_BUSY_SNAPSHOT); a busy attempt never applied,
// so each retry is a clean re-attempt and the requeue/lost-race semantics
// are unchanged. Non-busy errors and budget exhaustion return the last
// error to the caller, which logs "planning: atomic claim failed" and
// requeues as before.
func (h *Harness) claimSessionWithRetry(ctx context.Context, sessionID string) error {
	for attempt := 0; ; attempt++ {
		err := h.db.Exec(ctx,
			`UPDATE sessions SET status = 'planning', heartbeat_at = CURRENT_TIMESTAMP WHERE id = $1 AND status = 'thinking'`,
			sessionID)
		if err == nil {
			return nil
		}
		if !isSQLiteBusyError(err) || attempt >= sqliteBusyMaxRetries {
			return err
		}
		delay := sqliteBusyBackoffBase << attempt
		slog.Debug("planning: retrying atomic claim after sqlite busy",
			"session_id", sessionID, "attempt", attempt+1, "backoff", delay, "error", err)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// markUserMessagesReadWithRetry is defense in depth for the write-intent
// transaction (DF-CONSENSUS-074). The planning transaction now opens as a
// write transaction at its first write (db.WriteTxBeginner → BEGIN IMMEDIATE),
// so it can no longer lose a read→write upgrade to a concurrent writer
// (SQLITE_BUSY_SNAPSHOT, 517) — that was the every-turn WARN this helper used
// to mask. What can still happen is plain writer-vs-writer contention
// (SQLITE_BUSY, 5): another short-lived writer owns the write lock and
// busy_timeout expired, or the BEGIN itself could not acquire the lock. That
// state is retryable, so the bounded retry stays — now at DEBUG, because it is
// no longer part of the normal path. The returned transaction is always the
// one the caller must continue with or pass to its failure handler.
func (h *Harness) markUserMessagesReadWithRetry(ctx context.Context, tx *planningTx, sessionID string, iteration int64, messages []PendingUserMessage) (*planningTx, error) {
	return retryOnSQLiteBusy(ctx, tx, sessionID, func(currentTx *planningTx) error {
		return h.markUserMessagesRead(ctx, currentTx, sessionID, iteration, messages)
	})
}

// retryOnSQLiteBusy is the shared bounded retry seam for the planning loop's
// contended SQLite writes. The op is re-run up to sqliteBusyMaxRetries times
// when it fails with a busy-class error (SQLITE_BUSY / SQLITE_BUSY_SNAPSHOT);
// any other error, or exhaustion of the budget, returns the last error to the
// caller for its normal failure path (rollback semantics preserved).
//
// Because the planning transaction opens as BEGIN IMMEDIATE
// (db.WriteTxBeginner), writer-vs-writer contention can only surface at the
// lazy open — once BEGIN IMMEDIATE holds the write lock, the transaction's
// own writes cannot lose the lock to a sibling. A failed open leaves the
// transaction nil, so reopen() before the next attempt is the complete
// recovery: no uncommitted turn state can be discarded by the retry. (A busy
// inside an already-open write-intent transaction is not a reachable state
// for these write seams; if it ever were, the op must be idempotent.)
func retryOnSQLiteBusy(ctx context.Context, tx *planningTx, sessionID string, op func(currentTx *planningTx) error) (*planningTx, error) {
	currentTx := tx
	for attempt := 0; ; attempt++ {
		err := op(currentTx)
		if err == nil {
			return currentTx, nil
		}
		if !isSQLiteBusyError(err) || attempt >= sqliteBusyMaxRetries {
			return currentTx, err
		}

		// A write that could not be applied leaves the transaction's state
		// unusable: discard it and let the next write open a fresh one.
		currentTx.reopen()
		delay := sqliteBusyBackoffBase << attempt
		slog.Debug("planning: retrying write after sqlite busy",
			"session_id", sessionID, "attempt", attempt+1, "backoff", delay, "error", err)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return currentTx, ctx.Err()
		case <-timer.C:
		}
		if contextErr := currentTx.SetSessionContext(ctx, sessionID); contextErr != nil {
			return currentTx, fmt.Errorf("restore session context after sqlite busy: %w", contextErr)
		}
	}
}

func (h *Harness) markUserMessagesRead(ctx context.Context, tx db.Tx, sessionID string, iteration int64, messages []PendingUserMessage) error {
	for _, message := range messages {
		if err := tx.Exec(ctx, `
			INSERT INTO display_modes (memory_id, mode, set_at, set_by_iteration, session_id)
			VALUES ($1, 'hidden', CURRENT_TIMESTAMP, $2, $3)
			ON CONFLICT (memory_id) DO UPDATE SET
				mode = 'hidden', set_at = CURRENT_TIMESTAMP, set_by_iteration = $2
		`, message.ID, iteration, sessionID); err != nil {
			return err
		}
	}
	return nil
}

// capturedLLMUsage is one LLM call's usage snapshot, held until the
// iteration's transaction resolves. DF-CONSENSUS-27.
type capturedLLMUsage struct {
	iteration        int64
	modelID          string
	promptTokens     int64
	completionTokens int64
	cacheReadTokens  int64
	cacheWriteTokens int64
}

// captureLLMUsage validates a response and snapshots its usage for the
// durable flush at iteration end. It performs NO database writes — usage
// must survive every terminal path, including the ones that roll the
// iteration transaction back (DF-CONSENSUS-27).
func (h *Harness) captureLLMUsage(ctx context.Context, sessionID string, iteration int64, response *LLMResponse) (capturedLLMUsage, error) {
	if response == nil {
		return capturedLLMUsage{}, fmt.Errorf("nil LLM response")
	}
	modelID := response.ModelID
	if modelID == "" {
		modelID = "unknown"
	}
	return capturedLLMUsage{
		iteration:        iteration,
		modelID:          modelID,
		promptTokens:     max(response.Usage.PromptTokens, 0),
		completionTokens: max(response.Usage.CompletionTokens, 0),
		cacheReadTokens:  max(response.Usage.CacheReadTokens, 0),
		cacheWriteTokens: max(response.Usage.CacheWriteTokens, 0),
	}, nil
}

// flushPendingUsage writes captured LLM usage to the sessions token totals
// and agent_billing in ONE committed pool transaction, independent of the
// iteration transaction. Registered as a deferred call so it runs after the
// iteration tx is closed on every terminal path — a rollback can no longer
// erase paid usage (DF-CONSENSUS-27). It uses a fresh background context
// because it may run after the planning timeout expired the caller's
// context; the write itself is fast and bounded by its own timeout.
func (h *Harness) flushPendingUsage(ctx context.Context, sessionID string, pending []capturedLLMUsage) {
	if len(pending) == 0 {
		return
	}
	var promptTotal, completionTotal int64
	for _, usage := range pending {
		promptTotal += usage.promptTokens
		completionTotal += usage.completionTokens
	}

	flushCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	flush := func() error {
		// INT-CI-017: compute all costs BEFORE opening the transaction.
		// calculateCostUSD reads model pricing through the pool, and doing
		// that read INSIDE the tx made the flush hold a dedicated pool
		// connection — upgraded to the SQLite write lock by the UPDATE
		// below — while needing another pool connection for the pricing
		// read. With MaxOpenConns=4 and concurrent sessions flushing
		// together, two flushes plus a claim starved the pool: flush A held
		// the write lock waiting for a connection, flush B held a
		// connection waiting for the write lock, and the atomic claim died
		// at busy_timeout with "database is locked (5)". Pre-computing the
		// costs keeps this tx pure-writes, so it holds the connection and
		// the lock only for microseconds.
		costs := make([]float64, len(pending))
		for i, usage := range pending {
			costs[i] = h.calculateCostUSD(flushCtx, usage.modelID, usage.promptTokens, usage.completionTokens, usage.cacheReadTokens, usage.cacheWriteTokens)
		}

		tx, err := h.db.BeginTx(flushCtx)
		if err != nil {
			return fmt.Errorf("begin usage tx: %w", err)
		}
		defer func() {
			if tx.IsActive() {
				_ = tx.Rollback()
			}
		}()
		if err := tx.SetSessionContext(flushCtx, sessionID); err != nil {
			return fmt.Errorf("usage flush: set session context: %w", err)
		}
		if err := tx.Exec(flushCtx, `
			UPDATE sessions
			SET tokens_used_in = COALESCE(tokens_used_in, 0) + $1,
			    tokens_used_out = COALESCE(tokens_used_out, 0) + $2
			WHERE id = $3
		`, promptTotal, completionTotal, sessionID); err != nil {
			return err
		}
		for i, usage := range pending {
			if err := tx.Exec(flushCtx, `
				INSERT INTO agent_billing
					(session_id, iteration, model_id, category, prompt_tokens, completion_tokens,
					 cache_read_tokens, cache_write_tokens, cost_usd)
				VALUES ($1, $2, $3, 'cognition', $4, $5, $6, $7, $8)
			`, sessionID, usage.iteration, usage.modelID, usage.promptTokens, usage.completionTokens, usage.cacheReadTokens, usage.cacheWriteTokens, costs[i]); err != nil {
				return err
			}
		}
		return tx.Commit()
	}

	if err := flush(); err != nil {
		// One retry: the most likely transient failure is SQLITE_BUSY while
		// a sibling connection finalizes its own write. Silently losing
		// usage is the defect this flush exists to prevent — log loudly if
		// it still fails.
		slog.Warn("planning: usage flush failed, retrying once", "session_id", sessionID, "error", err)
		if retryErr := flush(); retryErr != nil {
			slog.Error("planning: usage flush failed twice — LLM usage NOT recorded",
				"session_id", sessionID, "calls", len(pending),
				"prompt_tokens", promptTotal, "completion_tokens", completionTotal, "error", retryErr)
		}
	}
}

func (h *Harness) handleRollbackAndEnd(ctx context.Context, tx db.Tx, sessionID string, turn int, messageToUser string) (*IterationResult, error) {
	// Mark staging entries as rolled_back
	_ = tx.Exec(ctx, `
		UPDATE staging_buffer SET status = 'rolled_back'
		WHERE session_id = $1 AND status IN ('staged', 'executed')
	`, sessionID)

	_ = tx.Rollback()

	// DF-CONSENSUS-084: the same drop as the commit path — messageToUser was
	// accepted as a parameter and never written, so a billed turn that gave
	// up with a goodbye left no durable reply. The iteration transaction is
	// gone (rolled back above), so the reply persists through the pool, keyed
	// to the session's current iteration. Best-effort, like every other
	// post-rollback write.
	if strings.TrimSpace(messageToUser) != "" {
		iteration := int64(0)
		if row, qErr := h.db.QueryRow(ctx, `SELECT iteration FROM sessions WHERE id = $1`, sessionID); qErr == nil && row != nil {
			iteration = toInt64(row["iteration"])
		}
		if insErr := h.db.Exec(ctx, `
			INSERT INTO memory_events (type, content, session_id, iteration_created, created_at)
			VALUES ('text_block', $1, $2, $3, CURRENT_TIMESTAMP)
		`, messageToUser, sessionID, iteration); insErr != nil {
			slog.Error("planning: failed to persist rollback+end reply", "session_id", sessionID, "error", insErr)
		}
	}

	return &IterationResult{
		Status:     "success",
		NextStatus: string(session.StatusIdle),
	}, nil
}

func (h *Harness) handleMaxRollbacksV2(ctx context.Context, tx db.Tx, sessionID string, turn int) (*IterationResult, error) {
	// Mark buffer as failed
	_ = tx.Exec(ctx, `
		UPDATE staging_buffer SET status = 'failed'
		WHERE session_id = $1 AND status IN ('staged', 'executed')
	`, sessionID)

	if err := tx.Exec(ctx, `UPDATE sessions SET status = 'failed' WHERE id = $1`, sessionID); err != nil {
		return nil, err
	}

	return &IterationResult{
		Status:        "error",
		ErrorInjected: "max rollbacks exceeded — session terminated",
		NextStatus:    string(session.StatusFailed),
	}, nil
}

func (h *Harness) handlePlanningTimeout(ctx context.Context, tx db.Tx, sessionID string, turn int, err error) (*IterationResult, error) {
	slog.Error("planning: timeout", "session_id", sessionID, "turn", turn)

	// INT-CI-017: prior turns' staged rows are durable (committed at the
	// turn boundary), so mark them failed through the pool — an in-tx
	// update would be discarded by the rollback below. The caller's
	// context is expired (that IS the timeout), so these final writes use
	// a detached, bounded context to actually land.
	_ = tx.Rollback()

	cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if uErr := h.db.Exec(cleanupCtx, `
		UPDATE staging_buffer SET status = 'failed'
		WHERE session_id = $1 AND status IN ('staged', 'executed')
	`, sessionID); uErr != nil {
		slog.Error("planning: failed to mark staging buffer on timeout", "error", uErr)
	}

	if sErr := h.db.Exec(cleanupCtx, `UPDATE sessions SET status = 'failed' WHERE id = $1`, sessionID); sErr != nil {
		slog.Error("planning: failed to update session on timeout", "error", sErr)
	}

	return &IterationResult{
		Status:        "error",
		ErrorInjected: fmt.Sprintf("planning timeout after turn %d: %v", turn, err),
		NextStatus:    string(session.StatusFailed),
	}, nil
}

// handleLLMPlanningError handles LLM call failures inside the planning loop
// (DOGFOOD-003). Unlike handlePlanningError (deterministic/infra errors →
// session 'failed'), LLM failures route through the consecutive-errors
// circuit breaker (AC-040, AC-HARDEN-04): each failure increments the
// persisted counter in agent_circuit_breakers; when the configured
// max_consecutive_errors threshold is reached the breaker trips and the
// session is PAUSED (not failed) so an operator can fix the cause (bad API
// key, rate limit, provider outage) and resume. Below the threshold the
// session returns to 'thinking' so the next heartbeat tick retries.
//
// The previous behavior sent the session straight to 'failed' on the first
// LLM error and, by returning a nil Go error, also bypassed the breaker check
// in pollAndDispatch — agent_circuit_breakers stayed empty.
func (h *Harness) handleLLMPlanningError(ctx context.Context, tx db.Tx, sessionID string, err error) (*IterationResult, error) {
	slog.Error("planning: LLM error", "session_id", sessionID, "error", err)

	if tx.IsActive() {
		_ = tx.Rollback()
	}

	// Provider-shape parse failures (SCN-CONSENSUS-030): the provider
	// returned empty or non-JSON content. That is a shape problem with the
	// model's reply, not an infrastructure failure, so it does NOT count
	// toward the consecutive-errors breaker — otherwise soak sessions
	// permanently pause on any provider that occasionally emits prose.
	//
	// SCN-CONSENSUS-032: the bare exemption is unbounded — a provider that
	// persistently returns reasoning_content-shaped output (promoted
	// last-resort at internal/llm/openai_client.go buildResponse) fails the
	// AgentOutput parse on EVERY call, and the 'thinking' requeue below
	// re-entered turn 1 forever, never terminal (attempt6 soak: sessions
	// stuck 'planning' for the whole 3600s window). Consecutive shape
	// failures now persist a provider_shape_parse counter; past the
	// threshold the session is driven TERMINAL 'failed' with the parse
	// reason in audit_logs. Below the threshold the 'thinking' retry
	// (transient-noise tolerance) is unchanged.
	if IsProviderShapeParse(err) {
		shapeCount := h.currentBreakerCount(ctx, sessionID, BreakerProviderShape) + 1
		shapeTripped, shapeErr := h.CheckCircuitBreaker(ctx, sessionID, BreakerProviderShape, shapeCount, h.maxProviderShapeParseRetries())
		if shapeErr != nil {
			slog.Error("planning: provider-shape breaker check failed", "session_id", sessionID, "error", shapeErr)
		}
		if shapeTripped {
			slog.Error("planning: provider-shape parse failures exceeded threshold — driving session to terminal 'failed'",
				"session_id", sessionID, "count", shapeCount,
				"threshold", h.maxProviderShapeParseRetries(), "error", err)
			iteration := int64(0)
			if row, qErr := h.db.QueryRow(ctx, `SELECT iteration FROM sessions WHERE id = $1`, sessionID); qErr == nil && row != nil {
				iteration = toInt64(row["iteration"])
			}
			if auditErr := h.WriteAuditLog(ctx, &AuditEntry{
				SessionID:    sessionID,
				Iteration:    iteration,
				Result:       "rolled_back",
				ErrorMessage: fmt.Sprintf("planning: terminal after %d consecutive provider-shape parse failures: %v", shapeCount, err),
			}); auditErr != nil {
				slog.Error("planning: failed to write provider-shape escalation audit", "session_id", sessionID, "error", auditErr)
			}
			if stageErr := h.db.Exec(ctx, `
				UPDATE staging_buffer SET status = 'failed'
				WHERE session_id = $1 AND status IN ('staged', 'executed')
			`, sessionID); stageErr != nil {
				slog.Error("planning: failed to mark staging buffer after provider-shape escalation", "session_id", sessionID, "error", stageErr)
			}
			if failErr := h.db.Exec(ctx, `UPDATE sessions SET status = 'failed', heartbeat_at = CURRENT_TIMESTAMP WHERE id = $1`, sessionID); failErr != nil {
				slog.Error("planning: failed to fail session after provider-shape escalation", "session_id", sessionID, "error", failErr)
			} else {
				// DF-CONSENSUS-56: publish the harness-applied transition so
				// SSE clients observe the terminal escalation.
				h.publishStatus(sessionID, "failed", 0)
			}
			return &IterationResult{
				Status:        "error",
				Error:         err,
				ErrorInjected: fmt.Sprintf("LLM call failed: %v", err),
			}, nil
		}
		slog.Warn("planning: provider-shape AgentOutput parse failure — not counted toward the consecutive-error breaker",
			"session_id", sessionID, "error", err)
		if resetErr := h.db.Exec(ctx, `UPDATE sessions SET status = 'thinking', heartbeat_at = CURRENT_TIMESTAMP WHERE id = $1`, sessionID); resetErr != nil {
			slog.Error("planning: failed to return session to thinking after provider-shape parse failure", "session_id", sessionID, "error", resetErr)
		}
		return &IterationResult{
			Status:        "error",
			Error:         err,
			ErrorInjected: fmt.Sprintf("LLM call failed: %v", err),
		}, nil
	}

	threshold := h.maxConsecutiveErrors()
	errorCount := h.currentBreakerCount(ctx, sessionID, BreakerConsecutiveErrors) + 1

	tripped, cbErr := h.CheckCircuitBreaker(ctx, sessionID, BreakerConsecutiveErrors, errorCount, threshold)
	if cbErr != nil {
		slog.Error("planning: circuit breaker check failed", "session_id", sessionID, "error", cbErr)
	}

	if tripped {
		slog.Error("planning: consecutive-error circuit breaker tripped, pausing session",
			"session_id", sessionID, "count", errorCount, "threshold", threshold)
		if pauseErr := h.db.Exec(ctx, `UPDATE sessions SET status = 'paused', heartbeat_at = CURRENT_TIMESTAMP WHERE id = $1`, sessionID); pauseErr != nil {
			slog.Error("planning: failed to pause session after circuit breaker trip", "session_id", sessionID, "error", pauseErr)
		} else {
			// DF-CONSENSUS-56: publish the harness-applied pause so SSE
			// clients observe the transition (audit iteration 0 — no
			// audit entry lands on an LLM-error trip).
			h.publishStatus(sessionID, "paused", 0)
		}
	} else {
		// Below threshold — back to 'thinking' so the heartbeat re-claims and
		// retries; the persisted counter keeps the consecutive-failure streak.
		if resetErr := h.db.Exec(ctx, `UPDATE sessions SET status = 'thinking', heartbeat_at = CURRENT_TIMESTAMP WHERE id = $1`, sessionID); resetErr != nil {
			slog.Error("planning: failed to return session to thinking after LLM error", "session_id", sessionID, "error", resetErr)
		}
	}

	// Return a nil Go error (same convention as handlePlanningError): the
	// status transition and breaker accounting are already done here, and a
	// non-nil error would double-count the failure in pollAndDispatch.
	return &IterationResult{
		Status:        "error",
		Error:         err,
		ErrorInjected: fmt.Sprintf("LLM call failed: %v", err),
	}, nil
}

func (h *Harness) handlePlanningError(ctx context.Context, tx db.Tx, sessionID string, planningErr error) (*IterationResult, error) {
	slog.Error("planning: error", "error", planningErr)

	if tx.IsActive() {
		_ = tx.Rollback()
	}

	// The failed transaction cannot persist its own diagnostics. Record the
	// failure through the pool after rollback so GET /sessions/{id} can expose
	// audit_logs.error_message as last_error.
	iteration := int64(0)
	if row, queryErr := h.db.QueryRow(ctx, `SELECT iteration FROM sessions WHERE id = $1`, sessionID); queryErr == nil && row != nil {
		iteration = toInt64(row["iteration"])
	}
	if auditErr := h.WriteAuditLog(ctx, &AuditEntry{
		SessionID:    sessionID,
		Iteration:    iteration,
		SQLExecuted:  nil,
		Result:       "rolled_back",
		ErrorMessage: planningErr.Error(),
	}); auditErr != nil {
		slog.Error("planning: failed to write error audit", "session_id", sessionID, "error", auditErr)
	}

	// Mark staging buffer as failed and transition session to failed.
	// These writes must use the pool because tx was rolled back above.
	if err := h.db.Exec(ctx, `
		UPDATE staging_buffer SET status = 'failed'
		WHERE session_id = $1 AND status IN ('staged', 'executed')
	`, sessionID); err != nil {
		slog.Error("planning: failed to mark staging buffer after error", "session_id", sessionID, "error", err)
	}

	if err := h.db.Exec(ctx, `UPDATE sessions SET status = 'failed', heartbeat_at = CURRENT_TIMESTAMP WHERE id = $1`, sessionID); err != nil {
		slog.Error("planning: failed to update session status to failed after error", "session_id", sessionID, "error", err)
	}

	return &IterationResult{
		Status:        "error",
		Error:         planningErr,
		ErrorInjected: planningErr.Error(),
	}, nil
}

func (h *Harness) handleToolCallDuringPlanning(ctx context.Context, tx db.Tx, sessionID string, plan TurnPlan, turn int, iteration int64, maxIterations int) (*IterationResult, error) {
	// SCN-CONSENSUS-010, narrowed by DF-CONSENSUS-083: bound the loop BEFORE
	// anything is handed off. Two escapes once let this session re-issue one
	// bash call 16x:
	//   - the hand-off did not advance sessions.iteration, so the session had
	//     no way to reach the declared iteration budget (`max_turns`);
	//   - nothing noticed that the SAME call was being handed off again and
	//     again, so each continuation executed it as new work.
	// The hand-off still advances sessions.iteration (billing/progress
	// accounting), but the LIFETIME budget comparison is gone
	// (DF-CONSENSUS-083: it refused every hand-off after ~10 ordinary
	// multi-turn messages, with no remedy); the single-run cap is the
	// planning loop itself, capped at the session's planning_max_turns
	// (`maxIterations` — enforced by RunInteractivePlanning, and surfaced in
	// the hand-off log below). What remains here is the identical-repeat
	// guard, refused visibly: the turn fails with a named error and an
	// audit_logs row (handlePlanningError), never a silent 'completed'.
	if err := h.checkToolHandoffBudget(ctx, tx, sessionID, plan); err != nil {
		return h.handlePlanningError(ctx, tx, sessionID, err)
	}

	// DF-CONSENSUS-65: the executor can only claim committed tool_requests.
	// Close the planning transaction first because it holds the SQLite write
	// lock, then persist every request and the tool_exec status in one atomic
	// handoff. A partial failure leaves neither a status without work nor a
	// partial batch for the executor to consume.
	_ = tx.Rollback()

	handoffTx, err := h.db.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tool handoff transaction: %w", err)
	}
	defer func() { _ = handoffTx.Rollback() }()
	if err := handoffTx.SetSessionContext(ctx, sessionID); err != nil {
		return nil, fmt.Errorf("set tool handoff session context: %w", err)
	}
	// INT-CI-017: this run's user-message consumption stamps are durable
	// (committed at the turn boundary), and the hand-off below advances
	// sessions.iteration — which would hide the stamped messages from the
	// continuation run's context read. Delete this iteration's 'hidden'
	// stamps inside the same handoff transaction so the continuation
	// re-delivers the question, restoring the state the planning-tx
	// rollback used to leave behind (SCN-CONSENSUS-010). On a turn-1
	// hand-off the stamps are still inside the rolled-back tx and this
	// delete is a no-op; on a later-turn hand-off it is the parity restore.
	if err := handoffTx.Exec(ctx, `
		DELETE FROM display_modes
		WHERE session_id = $1 AND mode = 'hidden' AND set_by_iteration = $2
	`, sessionID, iteration); err != nil {
		return nil, fmt.Errorf("restore consumed user messages: %w", err)
	}
	for _, toolReq := range plan.ToolRequests {
		paramsJSON, err := json.Marshal(toolReq.Parameters)
		if err != nil {
			return nil, fmt.Errorf("marshal tool request %s parameters: %w", toolReq.ToolName, err)
		}
		// iteration_id is the SESSION iteration that issued the request
		// (docs/API.md §ToolRequest, and what the legacy enqueue path writes),
		// not the planning-loop turn number: the turn restarts at 1 on every
		// continuation and would make the two indistinguishable in reporting.
		if err := handoffTx.Exec(ctx, `
			INSERT INTO tool_requests (session_id, iteration_id, tool_name, parameters, status, created_at)
			VALUES ($1, $2, $3, $4, 'pending', CURRENT_TIMESTAMP)
		`, sessionID, iteration, toolReq.ToolName, string(paramsJSON)); err != nil {
			return nil, fmt.Errorf("persist tool request %s: %w", toolReq.ToolName, err)
		}
	}
	// SCN-CONSENSUS-010: a tool hand-off IS a completed planning iteration —
	// the model reasoned, acted and is now waiting on the world. Advancing the
	// session iteration here is what makes the continuation turn report
	// Iteration: N+1 (instead of forever N), lets /api/v1/sessions/{id} show
	// real progress, and makes the declared iteration budget reachable at all:
	// before this, iteration stayed 1 while the session re-planned without
	// limit, so `max_turns` could never trip and each continuation restarted
	// its own turn counter at 1.
	if err := handoffTx.Exec(ctx, `
		UPDATE sessions SET status = 'tool_exec', heartbeat_at = CURRENT_TIMESTAMP,
		       iteration = iteration + 1
		WHERE id = $1`, sessionID); err != nil {
		return nil, fmt.Errorf("update session status to tool_exec: %w", err)
	}
	if err := handoffTx.Commit(); err != nil {
		return nil, fmt.Errorf("commit tool handoff: %w", err)
	}
	slog.Info("planning: tool requests handed off",
		"session_id", sessionID, "turn", turn, "iteration", iteration+1,
		"planning_max_turns", maxIterations, "tools", len(plan.ToolRequests))

	return &IterationResult{
		Status:     "success",
		NextStatus: string(session.StatusToolExec),
		AuditEntry: AuditEntry{
			SessionID: sessionID,
			Monologue: plan.Monologue,
			Result:    "tool_exec_requested",
		},
	}, nil
}

// ============================================================================
// SCN-CONSENSUS-010 — tool hand-off bounds
// ============================================================================

// maxIdenticalToolHandoffs bounds how many times the SAME sequence of tool
// calls (same tool names, same canonical parameters, same order) may be handed
// to the executor back-to-back in one session.
//
// This is the loop bound, not a general retry policy: the first hand-off and
// ONE identical repeat execute (a retry after a tool error, or a re-check after
// the model learned nothing new); a THIRD identical hand-off is refused with a
// visible failure. The structural fix is what should stop re-issuing in the
// first place — the continuation turn now replays the assistant tool call and
// its result (formatToolExchangesForTurn) and the session iteration advances
// per hand-off — but a model that ignores both must not be able to execute the
// same call forever: the live defect ran 16 identical bash calls in ~60s and
// would have kept going until the scenario timeout.
const maxIdenticalToolHandoffs = 2

// toolCallSignature identifies one requested tool call: the name the model
// asked for plus its parameters in canonical JSON (json.Marshal sorts map keys,
// and the hand-off stores exactly that encoding, so equal parameters always
// produce equal strings).
type toolCallSignature struct {
	ToolName   string
	Parameters string
}

// toolCallSignatures returns the ordered signatures of a plan's tool calls.
func toolCallSignatures(plan TurnPlan) []toolCallSignature {
	sigs := make([]toolCallSignature, 0, len(plan.ToolRequests))
	for _, tr := range plan.ToolRequests {
		params, err := json.Marshal(tr.Parameters)
		if err != nil {
			// An unmarshalable parameter map cannot be compared for identity;
			// a unique marker keeps it from ever matching a stored row.
			params = []byte(fmt.Sprintf("%q", fmt.Sprintf("%v", tr.Parameters)))
		}
		sigs = append(sigs, toolCallSignature{ToolName: tr.ToolName, Parameters: string(params)})
	}
	return sigs
}

// checkToolHandoffBudget refuses a hand-off that repeats an identical tool
// call past maxIdenticalToolHandoffs.
//
// DF-CONSENSUS-083: the LIFETIME iteration-budget check that lived here
// (`sessions.iteration >= planning_max_turns`) is gone. sessions.iteration is
// bumped by EVERY provider call across ALL turns of a session, so after ~10
// ordinary multi-turn messages every later tool hand-off was refused with
// "session iteration budget exhausted (10/10)" and the session failed, with
// no remedy. The single-run cap now lives in the planning loop itself:
// RunInteractivePlanning stops after the session's planning_max_turns turns
// (see the budget wiring there) and `turn` restarts at 1 on every new user
// message, so multi-turn chat never accumulates against the budget.
// sessions.iteration keeps advancing for billing and progress reporting —
// it just no longer gates tool hand-offs.
//
// Reads through the caller's transaction: the planning tx holds SQLite's write
// lock, so a pool-level read here would race it (the hand-off can only be
// decided from inside the turn that produced the plan). A failed history read
// fails closed — a session whose repetition history is unreadable must not be
// allowed to execute unbounded work on the strength of that gap.
func (h *Harness) checkToolHandoffBudget(ctx context.Context, tx db.Tx, sessionID string, plan TurnPlan) error {
	if len(plan.ToolRequests) == 0 {
		return nil
	}

	// Identical repeat guard. Read the most recent hand-offs newest-first
	// (only as many rows as a repeat of this whole plan could occupy).
	wanted := len(plan.ToolRequests) * maxIdenticalToolHandoffs
	rows, err := tx.Query(ctx, `
		SELECT tool_name, COALESCE(parameters, '{}') AS parameters
		FROM tool_requests
		WHERE session_id = $1
		ORDER BY id DESC
		LIMIT $2
	`, sessionID, wanted)
	if err != nil {
		slog.Error("planning: tool repeat guard could not read hand-off history",
			"session_id", sessionID, "error", err)
		return fmt.Errorf("planning: tool repeat guard unavailable: %w", err)
	}

	prior := make([]toolCallSignature, 0, len(rows))
	for _, row := range rows {
		prior = append(prior, toolCallSignature{
			ToolName:   toString(row["tool_name"]),
			Parameters: toString(row["parameters"]),
		})
	}

	if cycles := countIdenticalHandoffCycles(toolCallSignatures(plan), prior); cycles >= maxIdenticalToolHandoffs {
		slog.Error("planning: tool hand-off refused — identical call repeated",
			"session_id", sessionID,
			"tool", plan.ToolRequests[0].ToolName, "identical_handoffs", cycles,
			"limit", maxIdenticalToolHandoffs)
		return fmt.Errorf(
			"planning: tool hand-off refused: the identical call %s (same parameters) was already handed off %d times back-to-back (limit %d) — it has run; answer the user or take a different step",
			plan.ToolRequests[0].ToolName, cycles, maxIdenticalToolHandoffs)
	}

	return nil
}

// countIdenticalHandoffCycles counts how many complete, identical replays of
// `calls` immediately precede this hand-off. `prior` is newest-first, exactly
// as read from tool_requests (ORDER BY id DESC).
//
// A batch hand-off stores one row per call in plan order, so "the previous
// hand-off" is the rows for the whole plan in reverse. A partial match ends the
// count: only a fully-repeated plan is a loop.
func countIdenticalHandoffCycles(calls, prior []toolCallSignature) int {
	if len(calls) == 0 {
		return 0
	}
	cycles := 0
	pos := len(calls) - 1 // expect the plan's LAST call first when reading newest-first
	for i := 0; i < len(prior); i++ {
		if prior[i] != calls[pos] {
			return cycles
		}
		if pos == 0 {
			cycles++
			pos = len(calls) - 1
			continue
		}
		pos--
	}
	return cycles
}

// ============================================================================
// APPROV-GATE-001 §4.3 — planning-path approval gate
// ============================================================================

// createPlanningApprovalRequests atomically persists the approval, parked tool
// request and paused session so a reviewer cannot observe a partial handoff.
func (h *Harness) createPlanningApprovalRequests(ctx context.Context, sessionID string, plan TurnPlan) error {
	tx, err := h.db.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("planning: begin approval handoff: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, tr := range plan.ToolRequests {
		requires, err := tools.ToolRequiresApproval(ctx, h.db, tr.ToolName)
		if err != nil {
			return fmt.Errorf("planning: approval gate check %q: %w", tr.ToolName, err)
		}
		if !requires {
			continue
		}

		approvalID, err := tools.CreateToolApprovalRequest(ctx, tx, sessionID, tr.ToolName, tr.Parameters)
		if err != nil {
			return fmt.Errorf("planning: approval gate create %q: %w", tr.ToolName, err)
		}
		params, err := json.Marshal(tr.Parameters)
		if err != nil {
			return fmt.Errorf("planning: marshal gated tool %q: %w", tr.ToolName, err)
		}
		if err := tx.Exec(ctx, `
			INSERT INTO tool_requests (session_id, iteration_id, tool_name, parameters, status, approval_request_id, created_at)
			SELECT id, iteration, $1, $2, 'awaiting_approval', $3, CURRENT_TIMESTAMP FROM sessions WHERE id = $4
		`, tr.ToolName, string(params), approvalID, sessionID); err != nil {
			return fmt.Errorf("planning: persist gated tool %q: %w", tr.ToolName, err)
		}
		slog.Info("planning: approval gate created",
			"session_id", sessionID, "tool", tr.ToolName, "approval_id", approvalID,
		)
	}

	return tx.Commit()
}

// handleApprovalGatedSuspension rolls back the planning transaction before
// atomically persisting the approvals and parked tool requests. Approval
// requeues the exact request; it does not depend on the model reissuing it.
func (h *Harness) handleApprovalGatedSuspension(ctx context.Context, tx db.Tx, sessionID string, plan TurnPlan, turn int) (*IterationResult, error) {
	_ = tx.Rollback()

	if err := h.createPlanningApprovalRequests(ctx, sessionID, plan); err != nil {
		// Approval creation failed: place the session in a recoverable
		// state ('failed' via handlePlanningError's pool write) rather
		// than leaving it claimed-but-dead in 'planning'.
		return nil, err
	}

	slog.Info("planning: approval gate suspended session",
		"session_id", sessionID, "turn", turn, "tools", len(plan.ToolRequests))

	return &IterationResult{
		Status:     "success",
		NextStatus: string(session.StatusPaused),
		AuditEntry: AuditEntry{
			SessionID: sessionID,
			Monologue: plan.Monologue,
			Result:    "rolled_back", // audit_logs requires committed|rolled_back
		},
	}, nil
}

// planHasGatedTools reports whether any requested tool requires approval.
// Used to pick the suspension status: gated → 'paused' (operator decides
// first), ungated → 'tool_exec' (executor picks it up).
func (h *Harness) planHasGatedTools(ctx context.Context, sessionID string, plan TurnPlan) (bool, error) {
	for _, tr := range plan.ToolRequests {
		requires, err := tools.ToolRequiresApproval(ctx, h.db, tr.ToolName)
		if err != nil {
			// Mirror gatePlanningToolCalls: unresolvable → fail closed.
			return false, fmt.Errorf("planning: approval gate check %q: %w", tr.ToolName, err)
		}
		if requires {
			return true, nil
		}
	}
	return false, nil
}

// ============================================================================
// Context Formatting (SPEC-020 §6)
// ============================================================================

// ============================================================================
// Tool Result Context (DF-CONSENSUS-070)
// ============================================================================

// toolResultsInTurnContextLimit bounds how many completed tool results one
// planning turn folds into its prompt: a session can run many tool batches, and
// the most recent ones are the ones the continuation turn is answering.
const toolResultsInTurnContextLimit = 10

// toolResultOutputInPromptLimit bounds one tool output inside the turn context
// (tool_results stores up to 10000 bytes per row — too much for a prompt).
const toolResultOutputInPromptLimit = 2000

// toolResultReminder closes every replayed tool exchange. The transcript
// already shows the call ran; this sentence removes the last excuse for
// re-issuing it (SCN-CONSENSUS-010: the failing session re-issued the
// identical bash call 16x because nothing told it the call was spent).
const toolResultReminder = "This tool call has already executed in this session — the output above is its " +
	"result, and the harness will not treat a repeat of the identical call as new work. " +
	"Use the result to answer the user or take the next step."

// formatToolExchangesForTurn renders the session's most recent completed tool
// calls as planning messages: one assistant turn carrying the tool call the
// model asked for, followed by the tool result that answers it.
//
// DF-CONSENSUS-070 established that the continuation turn must see the tool
// output (it re-enters planning from tool_executor's hand-back). SCN-CONSENSUS-010
// established that seeing the OUTPUT is not enough: the model needs the
// assistant CALL in the transcript too, otherwise each continuation looks like
// a fresh question it has never acted on and it re-issues the same call. So this
// renders the exchange pair — the assistant turn verbatim in the JSON protocol
// the model emits (`{"action":"tool_call","tool_requests":[...]}`), then the
// result as the next user turn.
//
// Errors are replayed too: a failed tool is context the model has to reason
// about. Fail-soft by design: an unreadable tool_results table degrades to the
// pre-existing prompt (no replay) instead of failing the turn.
func (h *Harness) formatToolExchangesForTurn(ctx context.Context, sessionID string) []Message {
	if h.db == nil {
		return nil
	}

	rows, err := h.db.Query(ctx, `
		SELECT tr.tool_name, COALESCE(tr.parameters, '{}') AS parameters,
		       COALESCE(r.output, '') AS output,
		       COALESCE(r.is_error, 0) AS is_error,
		       COALESCE(r.error_code, '') AS error_code
		FROM tool_results r
		JOIN tool_requests tr ON tr.id = r.request_id
		WHERE r.session_id = $1
		ORDER BY r.id DESC
		LIMIT $2
	`, sessionID, toolResultsInTurnContextLimit)
	if err != nil {
		slog.Warn("planning: tool results unavailable for turn context",
			"session_id", sessionID, "error", err)
		return nil
	}
	if len(rows) == 0 {
		return nil
	}

	// Query is newest-first so LIMIT keeps the most relevant batch; render
	// oldest-first so the model reads the trajectory in order.
	messages := make([]Message, 0, len(rows)*2)
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		toolName := toString(row["tool_name"])
		status := "ok"
		if toInt(row["is_error"]) != 0 {
			status = "error"
			if code := toString(row["error_code"]); code != "" {
				status = "error " + code
			}
		}
		output := toString(row["output"])
		if runes := []rune(output); len(runes) > toolResultOutputInPromptLimit {
			output = string(runes[:toolResultOutputInPromptLimit]) + "…(truncated)"
		}

		messages = append(messages,
			Message{Role: "assistant", Content: renderToolCallEcho(toolName, toString(row["parameters"]))},
			Message{Role: "user", Content: fmt.Sprintf(
				"Tool result — %s (%s):\n```\n%s\n```\n\n%s", toolName, status, output, toolResultReminder)},
		)
	}
	return messages
}

// renderToolCallEcho rebuilds the assistant turn that requested one tool call,
// in the same JSON protocol the planning prompt asks the model to emit. The
// stored parameters are already canonical JSON (json.Marshal of the request
// map), so echoing them back is a faithful replay of the call.
func renderToolCallEcho(toolName, parameters string) string {
	params := json.RawMessage(parameters)
	if len(params) == 0 || !json.Valid(params) {
		params = json.RawMessage(`{}`)
	}
	echo := struct {
		Action       string            `json:"action"`
		ToolRequests []json.RawMessage `json:"tool_requests"`
	}{
		Action: "tool_call",
		ToolRequests: []json.RawMessage{
			json.RawMessage(fmt.Sprintf(`{"tool_name":%q,"parameters":%s}`, toolName, string(params))),
		},
	}
	encoded, err := json.Marshal(echo)
	if err != nil {
		// Invalid parameters were already replaced above; this is unreachable
		// but a malformed echo must never take the turn down.
		return fmt.Sprintf(`{"action":"tool_call","tool_requests":[{"tool_name":%q,"parameters":{}}]}`, toolName)
	}
	return string(encoded)
}

func (h *Harness) formatTurnContextV2(ic *IterationContext, buffer *StagingBuffer, turn int, config *PlanningConfig, memoryStateChanges []string) string {
	var memSection string
	if len(memoryStateChanges) > 0 {
		memSection = fmt.Sprintf("\n### Pending Memory Changes (applied at commit)\n%s\n", formatSQLList(memoryStateChanges))
	}

	return fmt.Sprintf(
		`# Transaction Window — Turn %d / %d

**Session:** %s
**Goal:** %s
**Status:** %s | Iteration: %d

## Transaction Contents
%s
%s

## Available Actions
- **stage_and_execute**: Stage commands and execute them. You'll see results next turn.
- **stage_only**: Stage commands without executing (queue for later).
- **tool_call**: Run an external tool. Results appear next turn.
- **commit**: Commit the transaction. All staged commands become permanent.
- **rollback**: Roll back everything. You can retry or give up.
- **respond**: Reply to the user without committing.

What do you want to do?`,
		turn, config.MaxTurns,
		ic.SessionID,
		ic.Goal, ic.Status, ic.Iteration,
		h.formatBufferStateV2(buffer),
		memSection,
	)
}

func (h *Harness) formatBufferStateV2(buffer *StagingBuffer) string {
	if len(buffer.Entries) == 0 {
		return "(empty — no staged commands yet)\n"
	}

	var result string
	for _, e := range buffer.Entries {
		icon := "…"
		switch e.Status {
		case BufferExecuted:
			icon = "✓"
		case BufferFailed:
			icon = "✗"
		case BufferRolledBack:
			icon = "↩"
		}
		result += fmt.Sprintf("%s [Turn %d] %s: %s", icon, e.Turn, e.CmdType, e.Description)
		if e.Result != nil && len(*e.Result) > 0 {
			result += fmt.Sprintf("\n    Result: %s", truncateJSON(*e.Result, 200))
		}
		result += "\n"
	}
	return result
}

// ============================================================================
// Planning System Prompt v2
// ============================================================================

func (h *Harness) formatPlanningSystemPromptV2(ic *IterationContext, buffer *StagingBuffer, turn int, config *PlanningConfig) string {
	// Build schema section — LLM needs column info to generate valid SQL
	// (e.g., memory_events.type, not memory_events.event_type).
	var schemaBuf strings.Builder
	schemaBuf.WriteString("## Database Schema\n\n")
	schemaBuf.WriteString("You can read from and (where allowed) write to the following tables:\n\n")
	schemaBuf.WriteString("| Table | Columns | Writable |\n")
	schemaBuf.WriteString("|---|---|---|\n")
	coreWritable := map[string]string{
		"memory_events":      "INSERT only (append-only)",
		"display_modes":      "Full CRUD",
		"iteration_commits":  "INSERT only",
		"memory_pages":       "Full CRUD (scoped)",
		"tasks":              "Full CRUD (scoped)",
		"tool_requests":      "INSERT only",
		"tool_results":       "INSERT only",
		"agent_billing":      "INSERT only",
		"staging_buffer":     "Full CRUD (scoped)",
		"audit_logs":         "INSERT only",
		"agent_messages":     "INSERT only",
		"compression_queue":  "INSERT only",
		"custom_agent_tools": "INSERT only",
	}
	for _, name := range coreTableNames {
		writable := coreWritable[name]
		if writable == "" {
			writable = "Read only"
		}
		cols := coreTableColumns[name]
		if cols == "" {
			cols = "(unknown)"
		}
		fmt.Fprintf(&schemaBuf, "| `%s` | %s | %s |\n", name, cols, writable)
	}
	schemaBuf.WriteString("\n")
	schemaBuf.WriteString("**Key:** `memory_events.type` (NOT event_type) — valid values: 'header', 'text_block', 'tool_call', 'tool_result', 'thinking', 'system', 'inherited_pointer', 'user_message'. `memory_events.content` (NOT payload). Use ONLY the columns shown above.\n")
	schemaBuf.WriteString("**SQLite:** No gen_random_uuid(). No SERIAL/BIGSERIAL — use INTEGER PRIMARY KEY AUTOINCREMENT. No ::type casts. No JSONB operators.\n")
	schemaSection := schemaBuf.String()

	return fmt.Sprintf(`You are a Consensus agent in interactive multi-turn planning mode (SPEC-020).

Goal: %s
Session: %s
Turn: %d / %d

%s

You have an open database transaction. You can stage commands, execute them,
see results, and decide what to do next — just like an engineer in an interactive
psql session.

**Rules:**
- Write SQL to memory_state_changes: your persistent ledger of everything you do.
- Use system_actions for session-level operations: ["commit"], ["rollback"], ["respond"], or ["respond", "end"].
- Request external tools via tool_requests (transaction suspended while tools run).
- All SQL is executed atomically. On failure, everything rolls back.
- memory_events is append-only — you can INSERT but not UPDATE or DELETE.
- Only access tables scoped to your session_id.
- For schema changes (CREATE TABLE, ALTER TABLE), put the SQL directly in memory_state_changes.
|- **IMPORTANT SQL constraint:** In INSERT VALUES clauses, do NOT use DEFAULT (CURRENT_TIMESTAMP). Use CURRENT_TIMESTAMP directly instead. The DEFAULT(...) syntax is only valid in CREATE TABLE column definitions, not in INSERT VALUES.
  The harness executes DDL immediately (before the transaction) and retries within the transaction.
- If there's a SQL error, the harness injects the error into the next context for recovery.
- **SQLite notes:** No gen_random_uuid() — the harness rewrites it. No ::type casts. No JSONB operators.
  Use INTEGER PRIMARY KEY AUTOINCREMENT for auto-incrementing IDs (not SERIAL/BIGSERIAL).
  DEFAULT (CURRENT_TIMESTAMP) for timestamps — parentheses required. CHECK constraints for validation.
  **Use CREATE TABLE IF NOT EXISTS** — SQLite auto-commits DDL, so repeated CREATE TABLE fails.
  **Use INSERT OR IGNORE** for idempotent inserts when you're unsure if rows already exist.

**Output format (valid JSON only):**
{
  "internal_monologue": "your reasoning — what you plan to do and why",
  "memory_state_changes": [
    "SQL statement 1",
    "SQL statement 2"
  ],
  "system_actions": [],
  "message_to_user": "assistant response for the user, or empty string",
  "tool_requests": [],
  "sub_agent_spawns": []
}

**memory_state_changes:** Each entry is a full SQL statement (CREATE TABLE, INSERT, SELECT, etc.).
Put DDL (CREATE TABLE, ALTER TABLE) before DML (INSERT, UPDATE) in separate entries.
**IMPORTANT:** memory_state_changes IS where SQL code goes — not text descriptions, not prose.
Each entry is raw executable SQL. Example of creating a table (session_id is in the turn context):
  "memory_state_changes": [
    "CREATE TABLE IF NOT EXISTS my_table (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, created_at TEXT DEFAULT (CURRENT_TIMESTAMP))",
    "INSERT INTO memory_events (type, content, session_id, iteration_created) VALUES ('text_block', 'Created my_table', '<your session id>', 0)"
  ]
**system_actions:** ["commit"] to finalize and end the session. ["rollback"] to undo.
["respond"] to reply without committing. ["respond", "end"] to reply and end the session.
Empty array [] means continue planning.
**message_to_user:** Required and non-empty when system_actions includes "respond"; otherwise use "".
**tool_requests:** [{"tool_name": "name", "parameters": {...}}] — external tool calls.
**sub_agent_spawns:** [{"agent_name": "...", "goal": "...", "model": "..."}] — fork a sub-agent.`, ic.Goal, ic.SessionID, turn, config.MaxTurns, schemaSection)
}

// ============================================================================
// Output Parsing
// ============================================================================

func (h *Harness) outputToTurnPlanV2(output *AgentOutput) TurnPlan {
	plan := TurnPlan{
		Action:        ActionNoOp,
		MessageToUser: output.MessageToUser,
		Monologue:     output.InternalMonologue,
	}

	// Check for tool requests first (they take priority)
	if len(output.ToolRequests) > 0 {
		plan.Action = ActionToolCall
		plan.ToolRequests = output.ToolRequests
		plan.MemoryStateChanges = output.MemoryStateChanges
		return plan
	}

	// Check system_actions for commit/rollback/respond intent
	for _, sa := range output.SystemActions {
		switch {
		case containsWord(sa, "commit"):
			plan.Action = ActionCommit
			plan.MemoryStateChanges = output.MemoryStateChanges
			return plan
		case containsWord(sa, "rollback"):
			plan.Action = ActionRollback
			plan.EndIteration = containsWord(sa, "end") || containsWord(sa, "give_up")
			return plan
		case containsWord(sa, "respond"):
			plan.Action = ActionRespond
			return plan
		}
	}

	// Memory state changes → stage_and_execute
	if len(output.MemoryStateChanges) > 0 && plan.Action == ActionNoOp {
		plan.Action = ActionStageExec
		for _, msc := range output.MemoryStateChanges {
			plan.StagedCommands = append(plan.StagedCommands, StagedCmd{
				CmdType:     CmdSQL,
				Payload:     msc,
				Description: "memory_state_change",
			})
		}
		plan.MemoryStateChanges = nil // we converted them to staged commands
	}

	// DF-CONSENSUS-072: a turn whose only output is a user-facing message IS a
	// reply. Before this, a model that answered the question but omitted the
	// `respond` action (or any action at all) had its message_to_user silently
	// discarded: the loop ran to max turns, the session settled 'idle', and the
	// polled last_message was null — "a plain chat turn never yields an
	// assistant reply". The alternative fallback (persisting the private
	// internal_monologue as the assistant message) is what leaked planner
	// reasoning into last_message; that fallback is gone, so the reply the model
	// actually addressed to the user is the only text allowed to reach it.
	//
	// Narrow by construction: only a turn that asks for nothing else — no tool
	// requests, no system action, no SQL to stage — is promoted, so commit /
	// rollback / tool_call / stage semantics are untouched.
	if plan.Action == ActionNoOp && strings.TrimSpace(plan.MessageToUser) != "" {
		plan.Action = ActionRespond
	}

	return plan
}

// ============================================================================
// Crash Recovery — Orphan Staging Cleanup (HARDEN-PLAN-07)
// ============================================================================

// CleanupOrphanedStaging marks staging entries as failed for sessions that
// are no longer in planning/executing/tool_exec status (or that have been
// soft-deleted — DF-CONSENSUS-28).
// This should run as a goroutine on a periodic timer.
func (h *Harness) CleanupOrphanedStaging(ctx context.Context) error {
	return h.db.Exec(ctx, `
		UPDATE staging_buffer
		SET status = 'failed'
		WHERE status IN ('staged', 'executed')
		  AND session_id IN (
		    SELECT id FROM sessions WHERE status IN ('failed', 'completed')
		                                       OR deleted_at IS NOT NULL
		  )
	`)
}

// ============================================================================
// Helpers
// ============================================================================

func containsWord(s, word string) bool {
	lower := toLower(s)
	w := toLower(word)
	return len(lower) >= len(w) && indexOf(lower, w) >= 0
}

func toLower(s string) string {
	b := make([]byte, len(s))
	for i := range s {
		if s[i] >= 'A' && s[i] <= 'Z' {
			b[i] = s[i] + 32
		} else {
			b[i] = s[i]
		}
	}
	return string(b)
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

func formatSQLList(sqls []string) string {
	var out string
	for i, s := range sqls {
		out += fmt.Sprintf("- [%d] %s\n", i+1, truncateSQL(s, 120))
	}
	return out
}

func truncateSQL(sql string, maxLen int) string {
	if len(sql) <= maxLen {
		return sql
	}
	return sql[:maxLen-3] + "..."
}

func truncateJSON(raw json.RawMessage, maxLen int) string {
	s := string(raw)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func isTableNotFound(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return containsWord(msg, "does not exist") || containsWord(msg, "no such table")
}

// toIntHelper converts any to int (avoids redeclaring toInt from context.go).
func toIntHelper(v interface{}) int {
	switch val := v.(type) {
	case int:
		return val
	case int64:
		return int(val)
	case float64:
		return int(val)
	}
	return 0
}

// toBoolHelper converts any to bool.
func toBoolHelper(v interface{}) bool {
	switch val := v.(type) {
	case bool:
		return val
	case int64:
		return val != 0
	case string:
		return val == "true" || val == "1"
	}
	return false
}
