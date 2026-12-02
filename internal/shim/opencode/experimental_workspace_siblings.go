package opencode

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ============================================================================
// ROUTE-ADD-078 — GET /experimental/workspace/adapter
//              (experimental.workspace.adapter.list, declared 200, 400)
// ROUTE-ADD-079 — GET /experimental/workspace/status
//              (experimental.workspace.status, declared 200, 400)
// ROUTE-ADD-080 — POST /experimental/workspace/sync-list
//              (experimental.workspace.syncList, declared 204, 400)
// ROUTE-ADD-081 — POST /experimental/workspace/warp
//              (experimental.workspace.warp, declared 204, 400, 404)
// ROUTE-ADD-082 — DELETE /experimental/workspace/{id}
//              (experimental.workspace.remove, declared 200, 400)
//
// The five operations are the declared siblings of GET/POST
// /experimental/workspace (ROUTE-ADD-076 / ROUTE-ADD-077). Before this change
// none of them had a shim route at all, so every request fell through to
// net/http's default 404 — the declared-vs-served artifact's NOT-SERVED class,
// indistinguishable from "no such opencode operation". Each path is registered
// EXACTLY (server.go) and never as an /experimental/workspace subtree
// catch-all, so the sibling operations keep the answers their own contract rows
// are filed against.
//
// The runtime keeps no workspace adapter registry and no persistent workspace
// store (the ROUTE-ADD-077 create rationale, SHIM-NARROWED-108). That single
// truth decides every arm below, and it is answered differently per operation
// according to what each declared response can truthfully mean:
//
//   - adapter.list (200 Adapter[] | 400 BadRequestError): an empty array is the
//     honest registry — this runtime operates no workspace adapters, so no
//     {type, name, description} row can be produced without inventing one.
//     A present-but-blank directory/workspace selector answers the declared 400.
//   - status (200 WorkspaceEventConnectionStatus[] | 400): the same empty array.
//     The declared element is a workspace event connection state; with no
//     workspace registered there is no connection whose status could be
//     reported, so an entry would assert a workspace that does not exist.
//     Blank selectors answer the declared 400.
//   - syncList (204 | 400): the operation registers missing workspaces returned
//     by workspace adapters. No adapter exists, so the adapter set is empty and
//     the declared 204 is the truthful outcome of registering nothing (the
//     ROUTE-ADD-042/049 truthful-204 no-op convention: the declared success
//     carries no body and therefore asserts nothing the runtime cannot back).
//     Blank selectors answer the declared 400.
//   - warp (204 | 400 | 404): the declared body is
//     {id: ^wrk|string|null (required), sessionID: string (required),
//     copyChanges?: boolean} (additionalProperties:false). The session is
//     resolved FIRST against the runtime's REAL sessions store: an id this
//     instance does not hold answers the declared 404 NotFoundError, and an
//     unreadable store answers the declared 400 InvalidRequestError (absence is
//     never claimed from a store the handler could not read). A well-formed
//     request for a held session with id=null asks to DETACH the session to the
//     local project — the runtime keeps no workspace binding to detach, so the
//     declared 204 is the truthful no-op. A request naming a target workspace
//     (id a ^wrk string) answers the declared 400 WorkspaceWarpError: there is
//     no adapter or workspace store to move the session's sync history into, so
//     the move cannot happen and is never claimed.
//   - remove (200 Workspace | 400): this runtime holds no workspace, so there is
//     nothing a well-formed ^wrk id could name. A 200 Workspace would assert
//     the removal of a workspace that never existed (the session.unshare
//     precedent, SHIM-NARROWED-021: "an unshare 200 would assert a removal that
//     never happened"), and the Workspace object itself would have to invent
//     type/name/projectID/timeUsed (SHIM-NARROWED-108). The handler therefore
//     validates the declared path id and selectors and answers the declared 400
//     InvalidRequestError naming the missing registry; the row is recorded as
//     an ERROR-CONTRACT NARROWING in the served surface, never a fabricated
//     success.
//
// ch:trace row=ROUTE-ADD-078 spec=specs/openapi/upstream/openapi-1.18.33.json#experimental.workspace.adapter.list test=internal/shim/opencode/experimental_workspace_siblings_test.go doc=specs/openapi/upstream/consensus-shim-served-surface.yaml witness=none:unattended-worker-session
// ch:trace row=ROUTE-ADD-079 spec=specs/openapi/upstream/openapi-1.18.33.json#experimental.workspace.status test=internal/shim/opencode/experimental_workspace_siblings_test.go doc=specs/openapi/upstream/consensus-shim-served-surface.yaml witness=none:unattended-worker-session
// ch:trace row=ROUTE-ADD-080 spec=specs/openapi/upstream/openapi-1.18.33.json#experimental.workspace.syncList test=internal/shim/opencode/experimental_workspace_siblings_test.go doc=specs/openapi/upstream/consensus-shim-served-surface.yaml witness=none:unattended-worker-session
// ch:trace row=ROUTE-ADD-081 spec=specs/openapi/upstream/openapi-1.18.33.json#experimental.workspace.warp test=internal/shim/opencode/experimental_workspace_siblings_test.go doc=specs/openapi/upstream/consensus-shim-served-surface.yaml witness=none:unattended-worker-session
// ch:trace row=ROUTE-ADD-082 spec=specs/openapi/upstream/openapi-1.18.33.json#experimental.workspace.remove test=internal/shim/opencode/experimental_workspace_siblings_test.go doc=specs/openapi/upstream/consensus-shim-served-surface.yaml witness=none:unattended-worker-session

// handleExperimentalWorkspaceAdapter serves GET /experimental/workspace/adapter
// — upstream experimental.workspace.adapter.list (ROUTE-ADD-078, declared
// responses 200 Adapter[] and 400 BadRequestError). No workspace adapter
// registry exists in this runtime, so the declared 200 is the honest empty
// array; a present-but-blank directory/workspace selector is the declared 400.
func (s *Server) handleExperimentalWorkspaceAdapter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeOpencodeError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET")
		return
	}
	if !validateExperimentalWorkspaceSelectors(w, r) {
		return
	}
	writeJSON(w, []any{})
}

// handleExperimentalWorkspaceStatus serves GET /experimental/workspace/status —
// upstream experimental.workspace.status (ROUTE-ADD-079, declared responses
// 200 WorkspaceEventConnectionStatus[] and 400 BadRequestError). No workspace
// is registered in this runtime, so there is no event connection whose status
// could be reported and the declared 200 is the empty array; a
// present-but-blank directory/workspace selector is the declared 400.
func (s *Server) handleExperimentalWorkspaceStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeOpencodeError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET")
		return
	}
	if !validateExperimentalWorkspaceSelectors(w, r) {
		return
	}
	writeJSON(w, []any{})
}

// handleExperimentalWorkspaceSyncList serves POST /experimental/workspace/sync-list
// — upstream experimental.workspace.syncList (ROUTE-ADD-080, declared responses
// 204 and 400 BadRequestError). The operation registers the workspaces the
// adapters report; this runtime has no adapters, so the adapter set is empty
// and the declared 204 is the truthful result of registering nothing. The
// declared success carries no body, so it asserts nothing the runtime cannot
// back. A present-but-blank directory/workspace selector is the declared 400.
func (s *Server) handleExperimentalWorkspaceSyncList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeOpencodeError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST")
		return
	}
	if !validateExperimentalWorkspaceSelectors(w, r) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// experimentalWorkspaceWarpBody is the strictly decoded declared
// experimental.workspace.warp requestBody. id is the raw JSON member because
// the declared schema is string(^wrk) | null and null means "detach to the
// local project"; idPresent distinguishes the required-but-null spelling from
// an absent member.
type experimentalWorkspaceWarpBody struct {
	id          string
	idIsNull    bool
	sessionID   string
	copyChanges bool
}

// handleExperimentalWorkspaceWarp serves POST /experimental/workspace/warp —
// upstream experimental.workspace.warp (ROUTE-ADD-081, declared responses 204,
// 400 WorkspaceWarpError | VcsApplyError | InvalidRequestError and 404
// NotFoundError). See the file doc comment for the arm-by-arm contract.
func (s *Server) handleExperimentalWorkspaceWarp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeOpencodeError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST")
		return
	}

	// The operation declares plain directory/workspace query selectors; a
	// present-but-blank one is malformed input. BadRequestError is not in this
	// operation's declared 400 anyOf, so the declared InvalidRequestError arm
	// carries it (kind Query, the parameter named).
	if param, ok := experimentalWorkspaceBlankSelector(r); !ok {
		writeV2InvalidRequest(w, "Query", param,
			fmt.Sprintf("query parameter %q must not be blank", param))
		return
	}

	body, ok := decodeExperimentalWorkspaceWarpBody(w, r)
	if !ok {
		return
	}

	// Resolve the session against the runtime's REAL sessions store FIRST. The
	// shim's own ids are the runtime-native ids its create/get routes return, so
	// the declared ^ses pattern is not re-imposed here (the ROUTE-ADD-042
	// sessionID convention): presence/non-blankness is validated, the store
	// decides existence. An unreadable store is the declared 400 — absence is
	// never claimed from a store the handler could not read.
	if s.db == nil {
		writeV2InvalidRequest(w, "Shim", "sessions",
			"failed to resolve session: the shim has no session store")
		return
	}
	row, err := s.db.QueryRow(r.Context(), `SELECT id FROM sessions WHERE id = $1`, body.sessionID)
	if err != nil {
		if isNoRowsResult(err) {
			writeOpencodeNamedError(w, r, http.StatusNotFound, "NotFoundError",
				fmt.Sprintf("no session %q in this runtime: nothing to warp", body.sessionID))
			return
		}
		writeV2InvalidRequest(w, "Shim", "sessions", "failed to resolve session: "+err.Error())
		return
	}
	if row == nil {
		writeOpencodeNamedError(w, r, http.StatusNotFound, "NotFoundError",
			fmt.Sprintf("no session %q in this runtime: nothing to warp", body.sessionID))
		return
	}

	if body.idIsNull {
		// Detach to the local project. The runtime keeps no workspace binding
		// for a session, so there is nothing to detach and the declared 204 —
		// which carries no body — is the truthful no-op.
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// id names a target workspace. This runtime has no workspace adapter
	// registry or persistent workspace store, so the session's sync history
	// cannot be moved into it: the declared 400 WorkspaceWarpError names the
	// limitation and nothing is claimed to have moved.
	writeOpencodeNamedError(w, r, http.StatusBadRequest, "WorkspaceWarpError",
		fmt.Sprintf("workspace %q is not available in this runtime: no workspace adapter or persistent workspace store exists, so the session cannot be moved into it", body.id))
}

// handleExperimentalWorkspaceRemove serves DELETE /experimental/workspace/{id}
// — upstream experimental.workspace.remove (ROUTE-ADD-082, declared responses
// 200 Workspace and 400 BadRequest | InvalidRequestError). The runtime holds no
// workspace registry, so no ^wrk id names a workspace to remove and the
// declared 200 Workspace cannot be produced without inventing type, name,
// projectID and timeUsed for a removal that never happened (SHIM-NARROWED-108,
// the session.unshare precedent). The handler validates the declared path id
// and selectors and answers the declared 400 InvalidRequestError; the entry is
// recorded as an error-contract narrowing in the served surface.
func (s *Server) handleExperimentalWorkspaceRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeOpencodeError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use DELETE")
		return
	}

	// The declared path parameter is a required string with pattern ^wrk.
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || !strings.HasPrefix(id, "wrk") {
		writeV2InvalidRequest(w, "Path", "id",
			`path parameter "id" must be a non-blank string matching the declared pattern ^wrk`)
		return
	}

	// The declared BadRequestError arm for a blank query selector.
	if !validateExperimentalWorkspaceSelectors(w, r) {
		return
	}

	// No adapter registry and no persistent workspace store exist, so there is
	// no workspace this id could name and no removal to report.
	writeV2InvalidRequest(w, "Payload", "id",
		fmt.Sprintf("workspace %q is not available in this runtime: no workspace adapter registry or persistent workspace store exists, so there is no workspace to remove", id))
}

// experimentalWorkspaceBlankSelector reports the first declared
// directory/workspace query parameter sent without a value. The shared
// experimental.* selector rule: a present-but-blank selector is malformed
// input, not "no filter".
func experimentalWorkspaceBlankSelector(r *http.Request) (string, bool) {
	q := r.URL.Query()
	for _, param := range []string{"directory", "workspace"} {
		if values, present := q[param]; present && (len(values) == 0 || strings.TrimSpace(values[0]) == "") {
			return param, false
		}
	}
	return "", true
}

// decodeExperimentalWorkspaceWarpBody validates the declared
// experimental.workspace.warp requestBody:
//
//	{"id": string(^wrk) | null, "sessionID": string, "copyChanges"?: boolean}
//
// with id and sessionID required and additionalProperties:false. The requestBody
// is required by the declared contract (its two members are required), so an
// absent or empty body is the declared 400 as well. Malformed/non-object/
// multi-value bodies and wrong-typed members are the declared
// InvalidRequestError (kind Body / Payload, the offending member named).
func decodeExperimentalWorkspaceWarpBody(w http.ResponseWriter, r *http.Request) (experimentalWorkspaceWarpBody, bool) {
	var body experimentalWorkspaceWarpBody

	if r.Body == nil {
		writeV2InvalidRequest(w, "Body", "", "request body must be one JSON object carrying id and sessionID")
		return body, false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		if errors.Is(err, io.EOF) {
			writeV2InvalidRequest(w, "Body", "", "request body must be one JSON object carrying id and sessionID")
			return body, false
		}
		writeV2InvalidRequest(w, "Body", "", "request body must be one JSON object: "+err.Error())
		return body, false
	}
	var trailing json.RawMessage
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeV2InvalidRequest(w, "Body", "", "request body must contain exactly one JSON object")
		return body, false
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		writeV2InvalidRequest(w, "Body", "", "request body must be a JSON object")
		return body, false
	}
	for field := range fields {
		if field != "id" && field != "sessionID" && field != "copyChanges" {
			writeV2InvalidRequest(w, "Body", field, fmt.Sprintf("unknown field %q", field))
			return body, false
		}
	}

	rawID, ok := fields["id"]
	if !ok {
		writeV2InvalidRequest(w, "Payload", "id", `required field "id" is missing`)
		return body, false
	}
	if strings.TrimSpace(string(rawID)) == "null" {
		body.idIsNull = true
	} else {
		var id string
		if err := json.Unmarshal(rawID, &id); err != nil {
			writeV2InvalidRequest(w, "Payload", "id", `field "id" must be a string or null`)
			return body, false
		}
		if !strings.HasPrefix(id, "wrk") {
			writeV2InvalidRequest(w, "Payload", "id", `field "id" must be null or a string matching the declared pattern ^wrk`)
			return body, false
		}
		body.id = id
	}

	rawSession, ok := fields["sessionID"]
	if !ok {
		writeV2InvalidRequest(w, "Payload", "sessionID", `required field "sessionID" is missing`)
		return body, false
	}
	if err := json.Unmarshal(rawSession, &body.sessionID); err != nil {
		writeV2InvalidRequest(w, "Payload", "sessionID", `field "sessionID" must be a string`)
		return body, false
	}
	body.sessionID = strings.TrimSpace(body.sessionID)
	if body.sessionID == "" {
		writeV2InvalidRequest(w, "Payload", "sessionID", `field "sessionID" must not be blank`)
		return body, false
	}

	if rawCopy, ok := fields["copyChanges"]; ok {
		if strings.TrimSpace(string(rawCopy)) == "null" {
			writeV2InvalidRequest(w, "Payload", "copyChanges", `field "copyChanges" must be a boolean, not null`)
			return body, false
		}
		if err := json.Unmarshal(rawCopy, &body.copyChanges); err != nil {
			writeV2InvalidRequest(w, "Payload", "copyChanges", `field "copyChanges" must be a boolean`)
			return body, false
		}
	}

	return body, true
}
