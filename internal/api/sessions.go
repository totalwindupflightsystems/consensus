// Package api: session endpoint handlers (SPEC-015 §3.1).
//
// axiom:trace work_item=interfaces-api-cli-01 spec=specs/015-api-and-mcp.md plan=phase-2/task-2-1/step-2-1-1 impl=internal/api/sessions.go
package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/wojons/consensus/internal/db"
	"github.com/wojons/consensus/internal/memory"
)

// ============================================================================
// POST /api/v1/sessions — Create a new agent session
// ============================================================================

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	scope := GetAuthScope(r)
	if scope != "admin" {
		writeError(w, r, http.StatusForbidden, "FORBIDDEN", "only admin keys may create sessions")
		return
	}

	var req CreateSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "INVALID_REQUEST", "malformed request body: "+err.Error())
		return
	}

	// DF-CONSENSUS-50: fail fast when no LLM API key is configured. The
	// misconfiguration is already detected at startup (C-GAP-003 warning);
	// rejecting session creation here turns it into an actionable API error
	// instead of an opaque auth failure at the session's first LLM dispatch.
	// requireLLMKey is nil when unset (tests, shims) — feature off.
	//
	// DF-CONSENSUS-109: the mock provider needs no credential — it is the
	// deterministic in-process client used for keyless dogfood/test runs
	// (CONSENSUS_MOCK_LLM=1 is still enforced when the client is built) — so
	// the key gate must not reject a fresh user whose resolved config says
	// llm.provider=mock.
	if s.requireLLMKey != nil && !s.requireLLMKey() && !s.isMockProvider() {
		writeError(w, r, http.StatusBadRequest, "MISSING_LLM_CONFIG",
			"no LLM API key configured: set the DEEPSEEK_API_KEY (or CONSENSUS_API_KEY) "+
				"environment variable, or llm.api_key in consensus.yaml, then retry")
		return
	}

	result, err := s.svc.Sessions.CreateSession(r.Context(), CreateSessionInput{
		AgentName:        req.AgentName,
		Goal:             req.Goal,
		ModelID:          req.ModelID,
		ContextBudget:    req.ContextBudget,
		BudgetLimitCents: req.BudgetLimitCents,
		ProjectID:        req.ProjectID,
	})
	if err != nil {
		slog.Error("api: failed to create session", "error", err)
		writeError(w, r, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	data, _ := json.Marshal(CreateSessionResponse{
		ID:               result.SessionID,
		Status:           result.Status,
		APIKey:           result.APIKey,
		ModelID:          result.ModelID,
		ProjectID:        result.ProjectID,
		BudgetLimitCents: result.BudgetLimitCents,
		CreatedAt:        time.Now().UTC(),
	})
	_, _ = w.Write(data)
}

// ============================================================================
// GET /api/v1/sessions — List sessions with optional filters
// ============================================================================

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	scope := GetAuthScope(r)
	sessionID := GetAuthSessionID(r)
	statusFilter := r.URL.Query().Get("status")

	results, err := s.svc.Sessions.ListSessions(r.Context(), statusFilter, sessionID, scope)
	if err != nil {
		slog.Error("api: failed to list sessions", "error", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list sessions")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(results)
}

// ============================================================================
// GET /api/v1/sessions/{id} — Get session details
// ============================================================================

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request, id string) {
	scope := GetAuthScope(r)
	sessionID := GetAuthSessionID(r)

	if scope == "session" && sessionID != id {
		writeError(w, r, http.StatusForbidden, "FORBIDDEN", "session key can only access its own session")
		return
	}

	resp, err := s.svc.Sessions.GetSession(r.Context(), id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "session not found")
		return
	}

	// Populate last assistant message from memory_events.
	// DF-CONSENSUS-070: created_at is second-granular, so two blocks written in
	// the same turn tie and ORDER BY created_at alone returned an arbitrary one
	// (in practice the private monologue instead of the reply). id DESC breaks
	// the tie by insertion order — the durable reply is the newest block.
	row, lmErr := s.db.QueryRow(r.Context(),
		`SELECT content FROM memory_events
		 WHERE session_id = $1 AND type = 'text_block'
		 ORDER BY created_at DESC, id DESC LIMIT 1`, id)
	if lmErr == nil && row != nil {
		if content := toString(row["content"]); content != "" {
			resp.LastMessage = &content
		}
	}

	writeJSON(w, resp)
}

// ============================================================================
// PATCH /api/v1/sessions/{id} — Update session (pause, resume, cancel)
// ============================================================================

func (s *Server) handleUpdateSession(w http.ResponseWriter, r *http.Request, id string) {
	scope := GetAuthScope(r)
	sessionID := GetAuthSessionID(r)

	if scope == "session" && sessionID != id {
		writeError(w, r, http.StatusForbidden, "FORBIDDEN", "session key can only modify its own session")
		return
	}

	var req UpdateSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "INVALID_REQUEST", "malformed request body")
		return
	}

	// DF-CONSENSUS-083: a PATCH may act on status, on planning_max_turns, or
	// on both. planning_max_turns is the session's PER-PLANNING-RUN turn
	// budget (sessions.planning_max_turns) — the operator remedy for a
	// session whose planning runs need more turns than the creation default.
	if req.Status == nil && req.PlanningMaxTurns == nil {
		writeError(w, r, http.StatusBadRequest, "INVALID_REQUEST", "status or planning_max_turns field is required")
		return
	}
	if req.PlanningMaxTurns != nil && (*req.PlanningMaxTurns < 1 || *req.PlanningMaxTurns > 1000) {
		writeError(w, r, http.StatusBadRequest, "INVALID_REQUEST", "planning_max_turns must be between 1 and 1000")
		return
	}

	ctx := r.Context()

	// Get current status (and the current turn budget). A soft-deleted
	// (tombstoned) session is API-gone: it must not be pause/resume/candidate,
	// so 404 like a missing id (SPEC-015 §3.1).
	row, err := s.db.QueryRow(ctx, `SELECT status FROM sessions WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "session not found")
		return
	}
	currentStatus := toString(row["status"])

	// DF-CONSENSUS-083: a settings-only PATCH (planning_max_turns without a
	// status action) works on a session in ANY state — including a failed
	// one — so an operator can raise the budget and then resume.
	if req.Status == nil {
		if execErr := s.db.Exec(ctx,
			`UPDATE sessions SET planning_max_turns = $1, heartbeat_at = CURRENT_TIMESTAMP WHERE id = $2 AND deleted_at IS NULL`,
			*req.PlanningMaxTurns, id); execErr != nil {
			slog.Error("api: failed to update session planning_max_turns", "error", execErr)
			writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update session")
			return
		}
		s.events.PublishSessionUpdate(id, currentStatus, 0)
		row, rerr := s.db.QueryRow(ctx,
			`SELECT id, parent_id, agent_name, model_id, status, goal, context_budget, budget_limit_cents,
			        planning_max_turns, tokens_used_in, tokens_used_out, iteration, project_id, heartbeat_at, created_at, completed_at
			 FROM sessions WHERE id = $1`, id)
		if rerr == nil {
			writeJSON(w, rowToSessionResponse(row))
		} else {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"updated"}`))
		}
		return
	}

	newStatus := *req.Status

	// Validate status transition
	validTransitions := map[string][]string{
		"paused": {"idle", "thinking", "planning", "tool_exec", "executing", "waiting_sub"},
		"resume": {"paused", "failed"},
		"cancel": {"idle", "thinking", "planning", "tool_exec", "executing", "waiting_sub", "paused"},
		"idle":   {"thinking", "planning"},                                                  // sent by harness
		"failed": {"idle", "thinking", "planning", "tool_exec", "executing", "waiting_sub"}, // sent by harness
	}

	// Handle special transitions
	var targetStatus string
	switch newStatus {
	case "pause":
		allowed, ok := validTransitions["paused"]
		if !ok {
			writeError(w, r, http.StatusConflict, "CONFLICT", "invalid transition")
			return
		}
		found := false
		for _, a := range allowed {
			if a == currentStatus {
				found = true
				break
			}
		}
		if !found {
			writeError(w, r, http.StatusConflict, "CONFLICT",
				fmt.Sprintf("cannot pause session in status %q", currentStatus))
			return
		}
		targetStatus = "paused"

	case "resume":
		allowed := validTransitions["resume"]
		found := false
		for _, candidate := range allowed {
			if candidate == currentStatus {
				found = true
				break
			}
		}
		if !found {
			writeError(w, r, http.StatusConflict, "CONFLICT",
				fmt.Sprintf("can only resume paused or failed sessions, current status is %q", currentStatus))
			return
		}
		targetStatus = "idle"

	case "cancel":
		targetStatus = "failed"

	default:
		writeError(w, r, http.StatusBadRequest, "INVALID_REQUEST",
			fmt.Sprintf("unknown status action: %q (use pause, resume, or cancel)", newStatus))
		return
	}

	now := time.Now().UTC().Format(time.RFC3339)
	var completedAt *string
	if targetStatus == "failed" || targetStatus == "completed" {
		completedAt = &now
	}

	// DF-CONSENSUS-083: a PATCH that carries BOTH fields applies the turn
	// budget in the same UPDATE; COALESCE keeps planning_max_turns untouched
	// when the body omits it.
	var planningTurns any
	if req.PlanningMaxTurns != nil {
		planningTurns = *req.PlanningMaxTurns
	}

	var execErr error
	if completedAt != nil {
		execErr = s.db.Exec(ctx,
			`UPDATE sessions SET status = $1, heartbeat_at = $2, completed_at = $3,
			        planning_max_turns = COALESCE($4, planning_max_turns) WHERE id = $5`,
			targetStatus, now, *completedAt, planningTurns, id)
	} else {
		execErr = s.db.Exec(ctx,
			`UPDATE sessions SET status = $1, heartbeat_at = $2, completed_at = NULL,
			        planning_max_turns = COALESCE($3, planning_max_turns) WHERE id = $4`,
			targetStatus, now, planningTurns, id)
	}

	if execErr != nil {
		slog.Error("api: failed to update session", "error", execErr)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update session")
		return
	}

	// Publish event
	s.events.PublishSessionUpdate(id, targetStatus, 0)

	// Return updated session
	row, err = s.db.QueryRow(ctx,
		`SELECT id, parent_id, agent_name, model_id, status, goal, context_budget, budget_limit_cents,
		        planning_max_turns, tokens_used_in, tokens_used_out, iteration, project_id, heartbeat_at, created_at, completed_at
		 FROM sessions WHERE id = $1`, id)
	if err == nil {
		writeJSON(w, rowToSessionResponse(row))
	} else {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"updated"}`))
	}
}

// ============================================================================
// DELETE /api/v1/sessions/{id} — Soft-delete session (admin only)
// ============================================================================

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request, id string) {
	scope := GetAuthScope(r)
	if scope != "admin" {
		writeError(w, r, http.StatusForbidden, "FORBIDDEN", "only admin keys may delete sessions")
		return
	}

	ctx := r.Context()
	now := time.Now().UTC().Format(time.RFC3339)

	// Soft delete: set the deleted_at tombstone (SPEC-003 §2.1, SPEC-015 §3.1).
	// The row is never removed. The deleted_at IS NULL predicate makes this
	// idempotent — a second DELETE succeeds without changing the original
	// tombstone timestamp. A nonexistent id updates nothing and still returns
	// 200 (the route's existing semantics for missing ids).
	err := s.db.Exec(ctx,
		`UPDATE sessions SET deleted_at = $1 WHERE id = $2 AND deleted_at IS NULL`,
		now, id)
	if err != nil {
		slog.Error("api: failed to delete session", "error", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete session")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"deleted"}`))
}

// ============================================================================
// POST /api/v1/sessions/{id}/message — Send a message to an agent session
// ============================================================================

func (s *Server) handleSessionMessage(w http.ResponseWriter, r *http.Request, id string) {
	scope := GetAuthScope(r)
	sessionID := GetAuthSessionID(r)

	if scope == "session" && sessionID != id {
		writeError(w, r, http.StatusForbidden, "FORBIDDEN", "session key can only message its own session")
		return
	}

	var req SendMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "INVALID_REQUEST", "malformed request body")
		return
	}

	if req.Content == "" {
		writeError(w, r, http.StatusBadRequest, "INVALID_REQUEST", "content is required")
		return
	}

	if r.Header.Get("Idempotency-Key") != "" {
		s.handleIdempotentSessionMessage(w, r, id, req)
		return
	}

	ctx := r.Context()
	now := time.Now().UTC().Format(time.RFC3339)

	// Check current session status, get current iteration. A soft-deleted
	// (tombstoned) session must not be resolvable here: 410 GONE, and no
	// memory_events row is written (SPEC-015 §3.1). A session that never
	// existed keeps the route's 404 semantics.
	existsRow, err := s.db.QueryRow(ctx, `SELECT deleted_at FROM sessions WHERE id = $1`, id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "session not found")
		return
	}
	if existsRow["deleted_at"] != nil {
		writeError(w, r, http.StatusGone, "GONE", "session has been deleted")
		return
	}

	row, err := s.db.QueryRow(ctx, `SELECT status, iteration FROM sessions WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "session not found")
		return
	}

	currentStatus := toString(row["status"])
	currentIteration := toInt64(row["iteration"])

	// Insert message into memory_events
	// For SQLite, we need to generate sequential IDs (memory_events uses BIGSERIAL in Postgres, but in SQLite we use INTEGER PK)
	// DF-CONSENSUS-9: a send racing the heartbeat-driven auto-resume re-send
	// landed the same content twice. Drop a byte-identical re-send for the
	// same session inside the dedupe window instead of storing it. The probe
	// is advisory (TOCTOU by nature): it cannot catch two requests inserting
	// in the same instant, only the seconds-apart race observed in the field.
	// A dropped duplicate returns the same 200 shape, so a retrying client
	// cannot distinguish it from the delivered original.
	if memory.SkipDuplicateUserMessage(ctx, s.db, id, req.Content) {
		writeJSON(w, map[string]any{
			"status":  "message_received",
			"session": id,
			"queued":  map[string]bool{"thinking": true, "planning": true, "tool_exec": true, "paused": true}[currentStatus],
		})
		return
	}
	// INT-CI-017 residual (attempt7): under writer bursts this INSERT was the
	// top API-layer busy source (7 of 8 soak busy errors, e.g.
	// "api: failed to insert memory event ... database is locked (5)"). A
	// busy INSERT never applied, so the bounded busy-retry seam re-runs it
	// cleanly; a non-busy failure or exhausted budget keeps the original
	// 500 ("failed to store message") semantics.
	insertErr := retryOnSQLiteBusy(ctx, id, "insert memory event", func() error {
		return s.db.Exec(ctx,
			`INSERT INTO memory_events (type, content, session_id, iteration_created, created_at)
			 VALUES ('user_message', $1, $2, $3, $4)`,
			req.Content, id, currentIteration+1, now)
	})
	if insertErr != nil {
		slog.Error("api: failed to insert memory event", "error", insertErr)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to store message")
		return
	}

	// Idle and booting sessions wake normally. A new message also explicitly
	// recovers a failed session: clear its terminal timestamp and send it through
	// the same thinking -> planning claim as any other conversational turn.
	// DF-CONSENSUS-084: busy statuses (thinking / planning / tool_exec) queue
	// the row silently — the in-flight turn's context snapshot predates this
	// insert — and the harness requeues the session for a follow-up turn once
	// the in-flight one settles. `queued` makes that surface explicit instead
	// of implying the message is being answered right now.
	queued := false
	switch currentStatus {
	case "idle", "booting", "failed":
		// BUG-014 / INT-CI-CONSENSUS-005: compare-and-set on the observed
		// status+iteration, never a blind UPDATE — a turn that completed
		// between the status read above and this statement already settled
		// the session, and overwriting that settle strands the session in
		// 'thinking' (the shim waiter then starves on the already-present
		// answer). A missed CAS means the session has an owner: the row
		// queues behind it (same as the busy-status arms below).
		// INT-CI-017 residual (attempt7): the wake CAS was the second
		// API-layer busy site ("api: failed to wake session for message ...
		// sqlite: query: database is locked (5)"). A busy CAS attempt never
		// applied (the UPDATE...RETURNING returned no rows because the
		// statement itself failed), so re-running it is a clean re-attempt;
		// the CAS semantics (transitioned=false → queued) are unchanged.
		transitioned, casErr := transitionToThinkingWithBusyRetry(ctx, s.db, id, currentStatus, currentIteration, now)
		if casErr != nil {
			slog.Error("api: failed to wake session for message", "session_id", id, "error", casErr)
			writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to resume session")
			return
		}
		if !transitioned {
			queued = true
			break
		}
		s.events.PublishSessionUpdate(id, "thinking", currentIteration+1)
		// PERF-CONSENSUS-11 fire-on-message wake: signal the harness to
		// dispatch this session now instead of waiting for the next
		// heartbeat tick. The hook is non-blocking on the harness side and
		// a no-op when unconfigured (nil).
		if s.wake != nil {
			s.wake(id)
		}
	case "paused":
		// Message queues for next iteration, leave paused
		queued = true
	default:
		queued = true
	}

	writeJSON(w, map[string]any{
		"status":  "message_received",
		"session": id,
		"queued":  queued,
	})
}

func (s *Server) handleIdempotentSessionMessage(w http.ResponseWriter, r *http.Request, id string, req SendMessageRequest) {
	ctx := r.Context()
	key := r.Header.Get("Idempotency-Key")

	// Fast replay path. The durable row is the source of truth, so this also
	// serves retries after a process restart without touching the message ledger.
	// The replay body is byte-identical to the original delivery (the parity
	// contract, TestSendMessage_IdempotencyReplaySurvivesServerRestart): no
	// queued field here, because the original post's queueing state is not
	// stored and re-deriving it from the CURRENT status would flip when the
	// wake itself moved the session (idle -> thinking). The explicit queued
	// surface lives on the plain (no Idempotency-Key) path, which is the path
	// a raced mid-turn message takes (DF-CONSENSUS-084).
	if row, err := s.db.QueryRow(ctx,
		`SELECT response_message_id FROM idempotency_keys WHERE session_id = $1 AND key = $2`, id, key); err == nil {
		messageID := toInt64(row["response_message_id"])
		if messageID <= 0 {
			slog.Error("api: invalid idempotency mapping", "session_id", id)
			writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to replay message")
			return
		}
		writeJSON(w, map[string]any{
			"status":     "message_received",
			"session":    id,
			"message_id": messageID,
		})
		return
	}

	// Preserve the route's existing missing/deleted-session errors before
	// reserving the key. The session is rechecked inside the transaction below.
	existsRow, err := s.db.QueryRow(ctx, `SELECT deleted_at FROM sessions WHERE id = $1`, id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "session not found")
		return
	}
	if existsRow["deleted_at"] != nil {
		writeError(w, r, http.StatusGone, "GONE", "session has been deleted")
		return
	}

	tx, err := s.db.BeginTx(ctx)
	if err != nil {
		slog.Error("api: failed to begin idempotent message transaction", "session_id", id, "error", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to store message")
		return
	}
	defer func() {
		if tx.IsActive() {
			_ = tx.Rollback()
		}
	}()

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.QueryRow(ctx,
		`INSERT INTO idempotency_keys (key, session_id, created_at)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (session_id, key) DO NOTHING
		 RETURNING key`, key, id, now); err != nil {
		// Another request may have committed this key while this request was
		// waiting on the unique index. Return that committed response.
		row, replayErr := tx.QueryRow(ctx,
			`SELECT response_message_id FROM idempotency_keys WHERE session_id = $1 AND key = $2`, id, key)
		if replayErr != nil {
			slog.Error("api: failed to reserve idempotency key", "session_id", id, "error", err)
			writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to store message")
			return
		}
		messageID := toInt64(row["response_message_id"])
		if messageID <= 0 {
			slog.Error("api: invalid concurrent idempotency mapping", "session_id", id)
			writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to replay message")
			return
		}
		_ = tx.Rollback()
		writeJSON(w, map[string]any{
			"status":     "message_received",
			"session":    id,
			"message_id": messageID,
		})
		return
	}

	row, err := tx.QueryRow(ctx,
		`SELECT status, iteration, deleted_at FROM sessions WHERE id = $1`, id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "session not found")
		return
	}
	if row["deleted_at"] != nil {
		writeError(w, r, http.StatusGone, "GONE", "session has been deleted")
		return
	}
	currentStatus := toString(row["status"])
	currentIteration := toInt64(row["iteration"])

	// DF-CONSENSUS-9: drop a byte-identical re-send for the same session
	// inside the dedupe window. The idempotency-key path already replays the
	// stored response when the SAME key retries; this covers a retry that
	// arrives without the header (or with a new one). Advisory probe — see
	// the non-idempotent path above for the TOCTOU caveat. A dropped
	// duplicate returns the same 200 shape as the delivered original.
	//
	// INT-CI-11: the probe runs ON THE TRANSACTION. Querying through the pool
	// here would need a second connection while this request already holds one
	// (plus the write lock), so a handful of concurrent retries deadlocked the
	// bounded pool instead of returning.
	if memory.SkipDuplicateUserMessageTx(ctx, tx, id, req.Content) {
		writeJSON(w, map[string]any{
			"status":     "message_received",
			"session":    id,
			"message_id": 0,
		})
		return
	}

	messageRow, err := tx.QueryRow(ctx,
		`INSERT INTO memory_events (type, content, session_id, iteration_created, created_at)
		 VALUES ('user_message', $1, $2, $3, $4)
		 RETURNING id`, req.Content, id, currentIteration+1, now)
	if err != nil {
		slog.Error("api: failed to insert idempotent memory event", "session_id", id, "error", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to store message")
		return
	}
	messageID := toInt64(messageRow["id"])
	if messageID <= 0 {
		slog.Error("api: message insert returned invalid id", "session_id", id)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to store message")
		return
	}

	wakeSession := currentStatus == "idle" || currentStatus == "booting" || currentStatus == "failed"
	if wakeSession {
		// BUG-014 / INT-CI-CONSENSUS-005: same compare-and-set guard as the
		// other admission paths, evaluated inside this transaction — on
		// Postgres READ COMMITTED the statement sees the latest committed
		// row, so a turn that settled after our SELECT makes the CAS match
		// zero rows and the completed idle is never overwritten.
		transitioned, casErr := transitionToThinkingIfUnchanged(ctx, tx, id, currentStatus, currentIteration, now)
		if casErr != nil {
			slog.Error("api: failed to wake session for idempotent message", "session_id", id, "error", casErr)
			writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to resume session")
			return
		}
		wakeSession = transitioned
	}

	if err := tx.Exec(ctx,
		`UPDATE idempotency_keys SET response_message_id = $1 WHERE session_id = $2 AND key = $3`,
		messageID, id, key); err != nil {
		slog.Error("api: failed to complete idempotency mapping", "session_id", id, "error", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to store message")
		return
	}
	if err := tx.Commit(); err != nil {
		slog.Error("api: failed to commit idempotent message", "session_id", id, "error", err)
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to store message")
		return
	}

	if wakeSession {
		s.events.PublishSessionUpdate(id, "thinking", currentIteration+1)
		if s.wake != nil {
			s.wake(id)
		}
	}
	// No queued field on the idempotent path: the replay body must stay
	// byte-identical to the original delivery, and the original post's
	// queueing state is not persisted (see the fast-replay note above).
	writeJSON(w, map[string]any{
		"status":     "message_received",
		"session":    id,
		"message_id": messageID,
	})
}

// ============================================================================
// Helpers
// ============================================================================

func rowToSessionResponse(row db.Row) SessionResponse {
	resp := SessionResponse{
		ID:               toString(row["id"]),
		AgentName:        toString(row["agent_name"]),
		ModelID:          toString(row["model_id"]),
		Status:           toString(row["status"]),
		ContextBudget:    toInt(row["context_budget"]),
		BudgetLimitCents: toInt64(row["budget_limit_cents"]),
		TokensUsedIn:     toInt64(row["tokens_used_in"]),
		TokensUsedOut:    toInt64(row["tokens_used_out"]),
		Iteration:        toInt64(row["iteration"]),
		PlanningMaxTurns: toInt(row["planning_max_turns"]),
		HeartbeatAt:      toString(row["heartbeat_at"]),
		CreatedAt:        toString(row["created_at"]),
	}

	if pid := row["parent_id"]; pid != nil {
		s := toString(pid)
		resp.ParentID = &s
	}
	if goal := row["goal"]; goal != nil {
		s := toString(goal)
		resp.Goal = &s
	}
	if cat := row["completed_at"]; cat != nil {
		s := toString(cat)
		resp.CompletedAt = &s
	}
	if projID := row["project_id"]; projID != nil {
		s := toString(projID)
		resp.ProjectID = &s
	}

	return resp
}

func toInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}

func newUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	// Set version 4
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func generateAPIKey() string {
	b := make([]byte, 32)
	rand.Read(b)
	return "cs_sk_" + hex.EncodeToString(b)
}
