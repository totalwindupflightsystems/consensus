package opencode

import (
	"fmt"
	"net/http"
	"strings"
)

// ROUTE-ADD-075 — POST /experimental/session/{sessionID}/background
// (experimental.session.background)
//
// The pinned upstream document (specs/openapi/upstream/openapi-1.18.33.json,
// paths."/experimental/session/{sessionID}/background".post) declares
// experimental.session.background — summary "Background subagents",
// description "Detach any synchronous subagents currently blocking the session
// and continue them in the background." — with the required path parameter
//
//	sessionID  string, pattern ^ses
//
// the optional query selectors directory and workspace (plain strings), NO
// requestBody, and the declared responses
//
//	200 — boolean ("Backgrounded subagents")
//	400 — anyOf BadRequest | InvalidRequestError
//
// POST is the ONLY method the document declares on this exact path.
//
// Before this change the exact path had no shim route at all, so every method
// fell through to net/http's default 404 — the declared-vs-served artifact's
// NOT-SERVED class (source item SHIM-DRIFT-072 in the board row's citation;
// positional id SHIM-DRIFT-002 in the pre-change artifact), indistinguishable
// from "no such opencode operation". The route is registered as its own EXACT
// pattern (server.go, beside the sibling /experimental/session registration);
// the /experimental/* MountPatterns entry already carries the subtree to a
// parent chi mount. It is never an /experimental/* or /experimental/session/*
// catch-all, so the sibling declared operations keep the classification their
// own contract rows are filed against and deeper sub-paths keep the net/http
// default 404.
//
// Arms:
//
//	200 false — the sessionID names a session this instance really holds and
//	      the request is well formed. The truthful boolean is FALSE: this
//	      runtime's sub-agent model is already ASYNCHRONOUS — a spawn is queued
//	      as a task row that the harness claim loop picks up and executes
//	      later, with sessions.parent_id lineage and the subagent_max_depth
//	      setting (SPEC-004; handleExperimentalCapabilities documents the same
//	      capability from the same build fact) — so no synchronous subagent can
//	      ever be blocking a session here and there is nothing to detach into
//	      the background. false claims that no subagents were backgrounded,
//	      which is what actually happened (the ROUTE-ADD-041 switchAgent /
//	      ROUTE-ADD-067 console.switch truthful-false precedent).
//	400 InvalidRequestError — a present-but-blank sessionID segment (%20), a
//	      sessionID this instance does not hold, and a sessions store the shim
//	      cannot read. This operation declares NO 404 and NO 5xx arm, so absence
//	      and store failure are reported through the declared
//	      InvalidRequestError rather than a fabricated 200 (which would claim
//	      the request applied to a session the runtime does not hold) or an
//	      undeclared 404/500 (the handleApiSessionList no-5xx convention,
//	      expressed through THIS operation's declared arm set). Absence is never
//	      claimed from a store that could not be read: a read failure that is
//	      not the driver's own "no rows in result" is a store-failure message,
//	      not "no such session".
//	400 BadRequestError — a present-but-blank directory/workspace selector
//	      (the declared string is malformed when blank; kind Query, the
//	      handleExperimentalCapabilities / handleExperimentalSession convention).
//	      A valued selector is well-formed and filters nothing: the session
//	      lookup is by id and this adapter serves one workspace per instance.
//	405 METHOD_NOT_ALLOWED — every method other than POST (only POST is
//	      declared on this path; sibling method-guard convention,
//	      handleExperimentalConsole).
//	401 UNAUTHENTICATED — the standard api-key wall (/experimental/* is not a
//	      v2 envelope path and the operation declares no 401 arm).
//
// ch:trace row=ROUTE-ADD-075 spec=specs/openapi/upstream/openapi-1.18.33.json#experimental.session.background test=internal/shim/opencode/api_experimental_session_background_test.go doc=specs/openapi/upstream/consensus-shim-served-surface.yaml evidence=specs/openapi/upstream/opencode-declared-vs-served-1.18.33.json witness=none:unattended-worker-session

// handleExperimentalSessionBackground serves
// POST /experimental/session/{sessionID}/background — upstream
// experimental.session.background (ROUTE-ADD-075, declared responses 200
// boolean, 400 anyOf BadRequest|InvalidRequestError). See the file doc comment
// for the arm-by-arm contract and for why the declared 200 carries false.
func (s *Server) handleExperimentalSessionBackground(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeOpencodeError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST")
		return
	}

	sessionID := strings.TrimSpace(r.PathValue("sessionID"))
	if sessionID == "" {
		writeV2InvalidRequest(w, "Path", "sessionID", "sessionID path parameter must not be blank")
		return
	}

	// directory / workspace — declared plain strings naming a thing; a
	// present-but-blank value is malformed input, not "no filter" (the
	// handleExperimentalCapabilities blank-selector rule). The declared query
	// parameter list sets no additionalProperties:false, so an undeclared
	// query parameter is not refused.
	for _, param := range []string{"directory", "workspace"} {
		if values, present := r.URL.Query()[param]; present && (len(values) == 0 || strings.TrimSpace(values[0]) == "") {
			writeOpencodeBadRequest(w, r, "Query",
				fmt.Sprintf("query parameter %q must not be blank", param))
			return
		}
	}

	// Resolve the session against the runtime's real session store. The
	// drivers in internal/db report a missing row as an error (there is no
	// sql.ErrNoRows sentinel on this seam — the ROUTE-ADD-042 pattern), so the
	// two answers are told apart explicitly. This operation declares no 5xx
	// arm, so an unreadable store answers the declared InvalidRequestError
	// instead of an undeclared 500, and absence is never claimed from it.
	if s.db == nil {
		writeV2InvalidRequest(w, "", "",
			"failed to background subagents: the shim has no session store")
		return
	}
	row, err := s.db.QueryRow(r.Context(), `SELECT id FROM sessions WHERE id = $1`, sessionID)
	if err != nil {
		if isNoRowsResult(err) {
			writeV2InvalidRequest(w, "Path", "sessionID",
				fmt.Sprintf("no session %q in this runtime: nothing to background", sessionID))
			return
		}
		writeV2InvalidRequest(w, "", "",
			"failed to background subagents: "+err.Error())
		return
	}
	if row == nil {
		writeV2InvalidRequest(w, "Path", "sessionID",
			fmt.Sprintf("no session %q in this runtime: nothing to background", sessionID))
		return
	}

	// The session is one this instance holds and the request is well formed.
	// The declared 200 boolean is the truthful false: this runtime queues
	// sub-agent spawns as asynchronous task rows (SPEC-004), so no synchronous
	// subagent exists to detach and none was moved to the background.
	writeJSON(w, false)
}
