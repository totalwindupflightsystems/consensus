package opencode

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wojons/consensus/internal/db"
)

// warpSessionDB is the mockDB with an id-aware lookup: the warp handler must
// distinguish a held session from an unknown one, and mockDB's QueryRow
// answers every id with the same row.
type warpSessionDB struct {
	*mockDB
	missingID string
}

func (w *warpSessionDB) QueryRow(ctx context.Context, query string, args ...any) (db.Row, error) {
	if len(args) > 0 {
		if id, ok := args[0].(string); ok && id == w.missingID {
			return nil, nil
		}
	}
	return w.mockDB.QueryRow(ctx, query, args...)
}

func newServerWithDB(database db.DB) (*Server, *httptest.Server) {
	s := NewServer(database, "test-key", nil, nil)
	s.skipAuth = true
	return s, httptest.NewServer(s.Handler())
}

// ROUTE-ADD-078 .. ROUTE-ADD-082: the declared /experimental/workspace
// siblings each answer every response code their pinned operation declares.
// These are the focused live probes the rows ask for: an httptest server in
// front of the real mux, one sub-test per declared arm.

func experimentalWorkspaceJSON(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		t.Fatalf("response is not a JSON object: %v (%s)", err, body)
	}
	return obj
}

func TestExperimentalWorkspaceAdapterServesDeclaredContract(t *testing.T) {
	_, srv := newTestServer(&mockDB{})
	defer srv.Close()

	// Declared 200: the honest empty adapter registry, never null.
	status, _, body := doShimRequest(t, srv.URL, http.MethodGet, "/experimental/workspace/adapter")
	if status != http.StatusOK {
		t.Fatalf("GET /experimental/workspace/adapter: got %d, want declared 200; body=%s", status, body)
	}
	var adapters []any
	if err := json.Unmarshal(body, &adapters); err != nil || adapters == nil || len(adapters) != 0 {
		t.Fatalf("GET /experimental/workspace/adapter body = %s, want an empty (non-null) array", body)
	}

	// Declared 400 BadRequestError: a present-but-blank selector.
	for _, path := range []string{
		"/experimental/workspace/adapter?directory=",
		"/experimental/workspace/adapter?workspace=",
	} {
		status, _, body := doShimRequest(t, srv.URL, http.MethodGet, path)
		if status != http.StatusBadRequest {
			t.Errorf("GET %s: got %d, want declared 400; body=%s", path, status, body)
			continue
		}
		if got := experimentalWorkspaceJSON(t, body)["name"]; got != "BadRequest" {
			t.Errorf("GET %s: name = %v, want declared BadRequestError envelope", path, got)
		}
	}

	// Undeclared method on the exact path keeps the honest 405.
	if status, _, body := doShimRequestBody(t, srv.URL, http.MethodPost, "/experimental/workspace/adapter", ""); status != http.StatusMethodNotAllowed {
		t.Errorf("POST /experimental/workspace/adapter: got %d, want 405; body=%s", status, body)
	}
}

func TestExperimentalWorkspaceStatusServesDeclaredContract(t *testing.T) {
	_, srv := newTestServer(&mockDB{})
	defer srv.Close()

	// Declared 200: no registered workspace has an event connection status.
	status, _, body := doShimRequest(t, srv.URL, http.MethodGet, "/experimental/workspace/status")
	if status != http.StatusOK {
		t.Fatalf("GET /experimental/workspace/status: got %d, want declared 200; body=%s", status, body)
	}
	var statuses []any
	if err := json.Unmarshal(body, &statuses); err != nil || statuses == nil || len(statuses) != 0 {
		t.Fatalf("GET /experimental/workspace/status body = %s, want an empty (non-null) array", body)
	}

	// Declared 400 BadRequestError.
	for _, path := range []string{
		"/experimental/workspace/status?directory=",
		"/experimental/workspace/status?workspace=",
	} {
		status, _, body := doShimRequest(t, srv.URL, http.MethodGet, path)
		if status != http.StatusBadRequest {
			t.Errorf("GET %s: got %d, want declared 400; body=%s", path, status, body)
			continue
		}
		if got := experimentalWorkspaceJSON(t, body)["name"]; got != "BadRequest" {
			t.Errorf("GET %s: name = %v, want declared BadRequestError envelope", path, got)
		}
	}

	if status, _, body := doShimRequestBody(t, srv.URL, http.MethodPost, "/experimental/workspace/status", ""); status != http.StatusMethodNotAllowed {
		t.Errorf("POST /experimental/workspace/status: got %d, want 405; body=%s", status, body)
	}
}

func TestExperimentalWorkspaceSyncListServesDeclaredContract(t *testing.T) {
	_, srv := newTestServer(&mockDB{})
	defer srv.Close()

	// Declared 204: no adapters, so the set of workspaces to register is empty
	// and the body-less success is the truthful no-op.
	status, _, body := doShimRequestBody(t, srv.URL, http.MethodPost, "/experimental/workspace/sync-list", "")
	if status != http.StatusNoContent {
		t.Fatalf("POST /experimental/workspace/sync-list: got %d, want declared 204; body=%s", status, body)
	}
	if len(body) != 0 {
		t.Errorf("POST /experimental/workspace/sync-list body = %q, want no body", body)
	}

	// Declared 400 BadRequestError.
	for _, path := range []string{
		"/experimental/workspace/sync-list?directory=",
		"/experimental/workspace/sync-list?workspace=",
	} {
		status, _, body := doShimRequestBody(t, srv.URL, http.MethodPost, path, "")
		if status != http.StatusBadRequest {
			t.Errorf("POST %s: got %d, want declared 400; body=%s", path, status, body)
			continue
		}
		if got := experimentalWorkspaceJSON(t, body)["name"]; got != "BadRequest" {
			t.Errorf("POST %s: name = %v, want declared BadRequestError envelope", path, got)
		}
	}

	if status, _, body := doShimRequest(t, srv.URL, http.MethodGet, "/experimental/workspace/sync-list"); status != http.StatusMethodNotAllowed {
		t.Errorf("GET /experimental/workspace/sync-list: got %d, want 405; body=%s", status, body)
	}
}

func TestExperimentalWorkspaceWarpServesDeclaredContract(t *testing.T) {
	// A session this instance holds: the id=null detach arm answers 204.
	_, srv := newTestServer(&mockDB{queryRow: rowOf(map[string]any{"id": "session-held"})})
	defer srv.Close()

	status, _, body := doShimRequestBody(t, srv.URL, http.MethodPost, "/experimental/workspace/warp",
		`{"id":null,"sessionID":"session-held"}`)
	if status != http.StatusNoContent {
		t.Fatalf("warp detach (held session): got %d, want declared 204; body=%s", status, body)
	}
	if len(body) != 0 {
		t.Errorf("warp detach body = %q, want no body", body)
	}

	// Declared 400 WorkspaceWarpError: the body names a target workspace this
	// runtime has no adapter or store for.
	status, _, body = doShimRequestBody(t, srv.URL, http.MethodPost, "/experimental/workspace/warp",
		`{"id":"wrk_target","sessionID":"session-held"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("warp into workspace: got %d, want declared 400; body=%s", status, body)
	}
	if got := experimentalWorkspaceJSON(t, body)["name"]; got != "WorkspaceWarpError" {
		t.Errorf("warp into workspace: name = %v, want WorkspaceWarpError", got)
	}

	// Declared 404 NotFoundError: a well-formed body for a session this
	// instance does not hold.
	missing := &warpSessionDB{
		mockDB:    &mockDB{queryRow: rowOf(map[string]any{"id": "session-held"})},
		missingID: "session-missing",
	}
	_, missingSrv := newServerWithDB(missing)
	defer missingSrv.Close()
	status, _, body = doShimRequestBody(t, missingSrv.URL, http.MethodPost, "/experimental/workspace/warp",
		`{"id":null,"sessionID":"session-missing"}`)
	if status != http.StatusNotFound {
		t.Fatalf("warp unknown session: got %d, want declared 404; body=%s", status, body)
	}
	if got := experimentalWorkspaceJSON(t, body)["name"]; got != "NotFoundError" {
		t.Errorf("warp unknown session: name = %v, want NotFoundError", got)
	}

	// Declared 400 InvalidRequestError: every malformed input spelling.
	for _, body := range []string{
		``,
		`{`,
		`[]`,
		`null`,
		`{}`,
		`{"id":null}`,
		`{"sessionID":"session-held"}`,
		`{"id":"nope","sessionID":"session-held"}`,
		`{"id":7,"sessionID":"session-held"}`,
		`{"id":null,"sessionID":7}`,
		`{"id":null,"sessionID":"  "}`,
		`{"id":null,"sessionID":"session-held","unknown":true}`,
		`{"id":null,"sessionID":"session-held","copyChanges":"yes"}`,
		`{"id":null,"sessionID":"session-held"}{"id":null,"sessionID":"session-held"}`,
	} {
		status, _, response := doShimRequestBody(t, srv.URL, http.MethodPost, "/experimental/workspace/warp", body)
		if status != http.StatusBadRequest {
			t.Errorf("warp body %q: got %d, want declared 400; response=%s", body, status, response)
			continue
		}
		if got := experimentalWorkspaceJSON(t, response)["_tag"]; got != "InvalidRequestError" {
			t.Errorf("warp body %q: _tag = %v, want InvalidRequestError", body, got)
		}
	}

	// A blank declared selector is the declared 400 (InvalidRequestError; this
	// operation does not declare BadRequestError).
	status, _, body = doShimRequestBody(t, srv.URL, http.MethodPost, "/experimental/workspace/warp?directory=",
		`{"id":null,"sessionID":"session-held"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("warp blank selector: got %d, want declared 400; body=%s", status, body)
	}
	if got := experimentalWorkspaceJSON(t, body)["_tag"]; got != "InvalidRequestError" {
		t.Errorf("warp blank selector: _tag = %v, want InvalidRequestError", got)
	}

	// An unreadable sessions store is never reported as "no such session".
	_, broken := newTestServer(&mockDB{queryRowErr: errors.New("database is locked")})
	defer broken.Close()
	status, _, body = doShimRequestBody(t, broken.URL, http.MethodPost, "/experimental/workspace/warp",
		`{"id":null,"sessionID":"session-held"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("warp unreadable store: got %d, want declared 400; body=%s", status, body)
	}
	if got := experimentalWorkspaceJSON(t, body)["_tag"]; got != "InvalidRequestError" {
		t.Errorf("warp unreadable store: _tag = %v, want InvalidRequestError (never a fabricated 404)", got)
	}

	// A driver-level "no rows" reply is the declared 404.
	_, empty := newTestServer(&mockDB{queryRowErr: errors.New("no rows in result")})
	defer empty.Close()
	if status, _, body := doShimRequestBody(t, empty.URL, http.MethodPost, "/experimental/workspace/warp",
		`{"id":null,"sessionID":"session-held"}`); status != http.StatusNotFound {
		t.Errorf("warp driver no-rows: got %d, want declared 404; body=%s", status, body)
	}

	if status, _, body := doShimRequest(t, srv.URL, http.MethodGet, "/experimental/workspace/warp"); status != http.StatusMethodNotAllowed {
		t.Errorf("GET /experimental/workspace/warp: got %d, want 405; body=%s", status, body)
	}
}

func TestExperimentalWorkspaceRemoveServesDeclaredErrorContract(t *testing.T) {
	_, srv := newTestServer(&mockDB{})
	defer srv.Close()

	// The declared 200 Workspace would assert a removal that never happened
	// (there is no workspace store); the handler answers the declared 400
	// InvalidRequestError naming the missing registry. This is the recorded
	// error-contract narrowing, pinned here so it cannot silently drift into a
	// fabricated success.
	status, _, body := doShimRequest(t, srv.URL, http.MethodDelete, "/experimental/workspace/wrk_1")
	if status != http.StatusBadRequest {
		t.Fatalf("DELETE /experimental/workspace/wrk_1: got %d, want declared 400; body=%s", status, body)
	}
	obj := experimentalWorkspaceJSON(t, body)
	if got := obj["_tag"]; got != "InvalidRequestError" {
		t.Errorf("DELETE well-formed id: _tag = %v, want InvalidRequestError", got)
	}
	if msg, _ := obj["message"].(string); !strings.Contains(msg, "no workspace") {
		t.Errorf("DELETE well-formed id: message = %q, want the missing-registry limitation named", msg)
	}

	// Declared 400 InvalidRequestError: the path id violates the declared ^wrk
	// pattern.
	status, _, body = doShimRequest(t, srv.URL, http.MethodDelete, "/experimental/workspace/nope")
	if status != http.StatusBadRequest {
		t.Fatalf("DELETE /experimental/workspace/nope: got %d, want declared 400; body=%s", status, body)
	}
	if got := experimentalWorkspaceJSON(t, body)["_tag"]; got != "InvalidRequestError" {
		t.Errorf("DELETE ill-shaped id: _tag = %v, want InvalidRequestError", got)
	}

	// Declared 400 BadRequestError: a blank query selector.
	status, _, body = doShimRequest(t, srv.URL, http.MethodDelete, "/experimental/workspace/wrk_1?workspace=")
	if status != http.StatusBadRequest {
		t.Fatalf("DELETE blank selector: got %d, want declared 400; body=%s", status, body)
	}
	if got := experimentalWorkspaceJSON(t, body)["name"]; got != "BadRequest" {
		t.Errorf("DELETE blank selector: name = %v, want BadRequest", got)
	}

	if status, _, body := doShimRequest(t, srv.URL, http.MethodGet, "/experimental/workspace/wrk_1"); status != http.StatusMethodNotAllowed {
		t.Errorf("GET /experimental/workspace/wrk_1: got %d, want 405; body=%s", status, body)
	}
}
