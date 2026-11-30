// Package opencode: ROUTE-ADD-075 contract tests for
// POST /experimental/session/{sessionID}/background (upstream operationId
// experimental.session.background, declared responses 200 boolean | 400 anyOf
// BadRequest|InvalidRequestError).
//
// ch:trace row=ROUTE-ADD-075 spec=specs/openapi/upstream/openapi-1.18.33.json#experimental.session.background test=internal/shim/opencode/api_experimental_session_background_test.go witness=none:unattended-worker-session
//
// Before this change the exact path had no shim route at all, so every method
// fell through to net/http's default 404 — the declared-vs-served comparison's
// NOT-SERVED class (source item SHIM-DRIFT-072 in the board row's citation,
// positional id SHIM-DRIFT-002 in the pre-change artifact). These tests pin the
// post-change contract arm by arm.
package opencode

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"
)

const (
	experimentalSessionBackgroundKnownID   = "9b1c4d2e-2222-4000-8000-abcdefabcdef"
	experimentalSessionBackgroundUnknownID = "00000000-0000-4000-8000-ffffffffffff"
)

func experimentalSessionBackgroundPath(id string) string {
	return "/experimental/session/" + id + "/background"
}

// TestExperimentalSessionBackgroundKnownSessionAnswersDeclared200False pins the
// declared success arm: a session the instance really holds answers the
// declared 200 boolean FALSE — this runtime queues sub-agent spawns as
// asynchronous task rows (SPEC-004), so no synchronous subagent exists to
// detach and none was moved to the background. The answer must come AFTER a
// real read of the sessions store, not from a hardcoded reply, and the
// declared optional selectors are well-formed with values.
func TestExperimentalSessionBackgroundKnownSessionAnswersDeclared200False(t *testing.T) {
	for _, path := range []string{
		experimentalSessionBackgroundPath(experimentalSessionBackgroundKnownID),
		experimentalSessionBackgroundPath(experimentalSessionBackgroundKnownID) + "?directory=/tmp/ws",
		experimentalSessionBackgroundPath(experimentalSessionBackgroundKnownID) + "?workspace=ws1",
	} {
		mdb := &mockDB{queryRow: rowOf(map[string]any{"id": experimentalSessionBackgroundKnownID})}
		_, srv := newTestServer(mdb)

		status, header, body := doShimRequest(t, srv.URL, http.MethodPost, path)
		srv.Close()

		if status != http.StatusOK {
			t.Fatalf("POST %s for a known session: got %d, want 200. Body: %s", path, status, body)
		}
		if ct := header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("POST %s: Content-Type = %q, want application/json", path, ct)
		}
		var got any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("POST %s: body is not JSON: %v (%s)", path, err, body)
		}
		if got != false {
			t.Errorf("POST %s: body = %v, want the truthful boolean false (no synchronous subagent exists to background in this runtime)", path, got)
		}

		queried := false
		for _, q := range mdb.queries {
			if strings.Contains(q, "FROM sessions") && strings.Contains(q, "WHERE id =") {
				queried = true
			}
		}
		if !queried {
			t.Errorf("POST %s: the handler never read the sessions store (queries: %v) — the 200 must be decided from a real read", path, mdb.queries)
		}
	}
}

// TestExperimentalSessionBackgroundMalformedSelectorsAreDeclared400 pins the
// declared BadRequest arm for the optional plain-string selectors: a
// present-but-blank directory or workspace is malformed input (kind Query) and
// must not read the store at all.
func TestExperimentalSessionBackgroundMalformedSelectorsAreDeclared400(t *testing.T) {
	base := experimentalSessionBackgroundPath(experimentalSessionBackgroundKnownID)
	for _, path := range []string{
		base + "?directory=",
		base + "?workspace=",
		base + "?directory=%20",
		base + "?workspace=%20",
	} {
		mdb := &mockDB{queryRow: rowOf(map[string]any{"id": experimentalSessionBackgroundKnownID})}
		_, srv := newTestServer(mdb)

		status, header, body := doShimRequest(t, srv.URL, http.MethodPost, path)
		srv.Close()

		if status != http.StatusBadRequest {
			t.Fatalf("POST %s: got %d, want 400. Body: %s", path, status, body)
		}
		if ct := header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("POST %s: Content-Type = %q, want application/json", path, ct)
		}
		assertBadRequestEnvelope(t, path, body, "Query")
		if len(mdb.queries) != 0 {
			t.Errorf("POST %s: malformed input must not read the sessions store; queries: %v", path, mdb.queries)
		}
	}
}

// TestExperimentalSessionBackgroundBlankSessionIDIsDeclared400 pins the
// declared InvalidRequestError arm for a present-but-blank path parameter (a
// blank segment is the only malformed spelling a handler can observe on a
// plain required string).
func TestExperimentalSessionBackgroundBlankSessionIDIsDeclared400(t *testing.T) {
	_, srv := newTestServer(&mockDB{})
	defer srv.Close()

	path := "/experimental/session/%20/background"
	status, header, body := doShimRequest(t, srv.URL, http.MethodPost, path)
	if status != http.StatusBadRequest {
		t.Fatalf("POST %s: got %d, want 400. Body: %s", path, status, body)
	}
	if ct := header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	assertInvalidRequestEnvelope(t, path, body, "Path", "sessionID")
}

// TestExperimentalSessionBackgroundUnknownSessionIsDeclared400 pins the
// absence arm in both spellings the runtime's store seam produces: a nil row
// and the driver's own "no rows in result" error. This operation declares NO
// 404 arm, so an id this instance does not hold must answer the declared
// InvalidRequestError — never a fabricated 200 false, which would claim the
// request applied to a session the runtime does not have, and never an
// undeclared 404.
func TestExperimentalSessionBackgroundUnknownSessionIsDeclared400(t *testing.T) {
	cases := []struct {
		name string
		mdb  *mockDB
	}{
		{"nil row", &mockDB{}},
		{"no rows in result", &mockDB{queryRowErr: errors.New("sqlite: no rows in result")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, srv := newTestServer(tc.mdb)
			defer srv.Close()

			path := experimentalSessionBackgroundPath(experimentalSessionBackgroundUnknownID)
			status, _, body := doShimRequest(t, srv.URL, http.MethodPost, path)
			if status != http.StatusBadRequest {
				t.Fatalf("unknown session (%s): got %d, want 400 (the operation declares no 404 arm). Body: %s", tc.name, status, body)
			}
			assertInvalidRequestEnvelope(t, path, body, "Path", "sessionID")
			if !strings.Contains(string(body), experimentalSessionBackgroundUnknownID) {
				t.Errorf("unknown session (%s): 400 body does not name the session: %s", tc.name, body)
			}
			if len(tc.mdb.queries) == 0 {
				t.Errorf("unknown session (%s): the 400 must come from a real store read", tc.name)
			}
		})
	}
}

// TestExperimentalSessionBackgroundUnreadableStoreIsDeclared400 pins the store
// failure arm: the operation declares no 5xx code, so a store the shim cannot
// read answers the declared InvalidRequestError instead of an undeclared 500 —
// and the failure is never reported as "no such session".
func TestExperimentalSessionBackgroundUnreadableStoreIsDeclared400(t *testing.T) {
	t.Run("no store at all", func(t *testing.T) {
		s := NewServer(nil, "test-key", nil, nil)
		s.skipAuth = true
		s.workdir = t.TempDir()
		srv := httptest.NewServer(s.Handler())
		defer srv.Close()

		path := experimentalSessionBackgroundPath(experimentalSessionBackgroundKnownID)
		status, _, body := doShimRequest(t, srv.URL, http.MethodPost, path)
		if status != http.StatusBadRequest {
			t.Fatalf("no session store: got %d, want 400 (the operation declares no 5xx arm). Body: %s", status, body)
		}
		assertInvalidRequestEnvelope(t, path, body, "", "")
	})

	t.Run("read failure that is not a missing row", func(t *testing.T) {
		_, srv := newTestServer(&mockDB{queryRowErr: errors.New("disk I/O error")})
		defer srv.Close()

		path := experimentalSessionBackgroundPath(experimentalSessionBackgroundKnownID)
		status, _, body := doShimRequest(t, srv.URL, http.MethodPost, path)
		if status != http.StatusBadRequest {
			t.Fatalf("unreadable sessions store: got %d, want 400 (the operation declares no 5xx arm). Body: %s", status, body)
		}
		assertInvalidRequestEnvelope(t, path, body, "", "")
		if strings.Contains(string(body), "nothing to background") {
			t.Errorf("read failure must not be reported as absence: %s", body)
		}
	})
}

// TestExperimentalSessionBackgroundMethodGuard pins the sibling method-guard
// convention: POST is the only method the pinned document declares on this
// path, so every other method answers the 405 METHOD_NOT_ALLOWED envelope.
func TestExperimentalSessionBackgroundMethodGuard(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		_, srv := newTestServer(&mockDB{})
		path := experimentalSessionBackgroundPath(experimentalSessionBackgroundKnownID)
		status, header, body := doShimRequest(t, srv.URL, method, path)
		srv.Close()

		if status != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: got %d, want 405. Body: %s", method, path, status, body)
			continue
		}
		if ct := header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("%s %s: Content-Type = %q, want application/json", method, path, ct)
		}
		var envelope struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(body, &envelope); err != nil {
			t.Errorf("%s %s: body is not the error envelope: %v (%s)", method, path, err, body)
			continue
		}
		if envelope.Error.Code != "METHOD_NOT_ALLOWED" {
			t.Errorf("%s %s: error.code = %q, want METHOD_NOT_ALLOWED", method, path, envelope.Error.Code)
		}
	}
}

// TestExperimentalSessionBackgroundMountWiring pins the chi mount contract:
// the /experimental/* parent mount must reach the exact pattern, the sibling
// /experimental/session GET keeps its own answer, and no catch-all is
// introduced — deeper /experimental/session/* sub-paths keep the net/http
// default 404.
func TestExperimentalSessionBackgroundMountWiring(t *testing.T) {
	s := NewServer(&mockDB{queryRow: rowOf(map[string]any{"id": experimentalSessionBackgroundKnownID})}, "test-key", nil, nil)
	s.skipAuth = true
	s.workdir = t.TempDir()

	mounted := map[string]bool{}
	for _, pattern := range MountPatterns {
		mounted[pattern] = true
	}
	if !mounted["/experimental/*"] {
		t.Fatalf("/experimental/* is not registered in MountPatterns — a parent chi mount would 404 the route")
	}

	r := chi.NewRouter()
	for _, pattern := range MountPatterns {
		r.Handle(pattern, s.Handler())
	}
	srv := httptest.NewServer(r)
	defer srv.Close()

	status, _, body := doShimRequest(t, srv.URL, http.MethodPost,
		experimentalSessionBackgroundPath(experimentalSessionBackgroundKnownID))
	if status != http.StatusOK {
		t.Fatalf("chi-mounted POST background: got %d, want 200 (the mount must reach the shim route). Body: %s", status, body)
	}

	// The sibling declared GET /experimental/session keeps its own handler.
	status, _, body = doShimRequest(t, srv.URL, http.MethodGet, "/experimental/session")
	if status != http.StatusOK {
		t.Errorf("GET /experimental/session after the new registration: got %d, want 200 (the sibling route must stay intact). Body: %s", status, body)
	}

	// No catch-all: deeper and sibling sub-paths keep the default 404.
	for _, path := range []string{
		"/experimental/session/" + experimentalSessionBackgroundKnownID + "/background/extra",
		"/experimental/session/" + experimentalSessionBackgroundKnownID,
	} {
		status, _, _ := doShimRequest(t, srv.URL, http.MethodPost, path)
		if status != http.StatusNotFound {
			t.Errorf("POST %s: got %d, want 404 — the registration is the exact three-segment pattern, never a catch-all", path, status)
		}
	}
}

// TestExperimentalSessionBackgroundDeclaredVsServedFlip pins the acceptance
// flip at the artifact level: the served surface declares exactly one POST
// /experimental/session/{sessionID}/background row with outcome 200, and the
// committed comparison artifact classifies experimental.session.background as
// COVERED with served_outcome "200" — never as drift. Rows are keyed by
// method+path+operationId, never by the positional SHIM-DRIFT ids (the
// comparator renumbers them on every regeneration).
func TestExperimentalSessionBackgroundDeclaredVsServedFlip(t *testing.T) {
	const wantPath = "/experimental/session/{sessionID}/background"

	servedRaw, err := os.ReadFile(filepath.FromSlash("../../../specs/openapi/upstream/consensus-shim-served-surface.yaml"))
	if err != nil {
		t.Fatalf("read served surface: %v", err)
	}
	var served struct {
		Routes []struct {
			Path         string `yaml:"path"`
			Method       string `yaml:"method"`
			Outcome      string `yaml:"outcome"`
			Auth         string `yaml:"auth"`
			OtherMethods string `yaml:"other_methods_outcome"`
		} `yaml:"routes"`
	}
	if err := yaml.Unmarshal(servedRaw, &served); err != nil {
		t.Fatalf("decode served surface: %v", err)
	}
	servedRows := 0
	for _, row := range served.Routes {
		if row.Method == http.MethodPost && row.Path == wantPath {
			servedRows++
			if row.Outcome != "200" {
				t.Errorf("served-surface row outcome = %q, want \"200\" (the declared success code)", row.Outcome)
			}
			if row.Auth != "api-key" {
				t.Errorf("served-surface row auth = %q, want api-key", row.Auth)
			}
			if row.OtherMethods != "method-missing" {
				t.Errorf("served-surface row other_methods_outcome = %q, want method-missing (non-POST answers 405)", row.OtherMethods)
			}
		}
	}
	if servedRows != 1 {
		t.Fatalf("served surface enumerates %d POST %s rows, want exactly 1", servedRows, wantPath)
	}

	artifactRaw, err := os.ReadFile(filepath.FromSlash("../../../specs/openapi/upstream/opencode-declared-vs-served-1.18.33.json"))
	if err != nil {
		t.Fatalf("read comparison artifact: %v", err)
	}
	var doc struct {
		Covered []consistencyOp `json:"covered"`
		Drift   []consistencyOp `json:"drift_declared_not_served"`
	}
	if err := json.Unmarshal(artifactRaw, &doc); err != nil {
		t.Fatalf("decode comparison artifact: %v", err)
	}
	covered := 0
	for _, op := range doc.Covered {
		if op.Method != http.MethodPost || op.Path != wantPath {
			continue
		}
		covered++
		if op.OperationID != "experimental.session.background" {
			t.Errorf("covered row operationId = %q, want experimental.session.background", op.OperationID)
		}
		if op.ServedOutcome != "200" {
			t.Errorf("covered row served_outcome = %q, want \"200\"", op.ServedOutcome)
		}
	}
	if covered != 1 {
		t.Errorf("comparison artifact lists POST %s %d time(s) in `covered`, want exactly 1", wantPath, covered)
	}
	for _, op := range doc.Drift {
		if op.Method == http.MethodPost && op.Path == wantPath {
			t.Errorf("comparison artifact still lists POST %s as drift (class %q) — the operation is served now", wantPath, op.Class)
		}
	}
}

// TestExperimentalSessionBackgroundTraceRow pins the ch:trace declaration of
// the handler so the traceability link cannot silently drift from the served
// surface.
func TestExperimentalSessionBackgroundTraceRow(t *testing.T) {
	raw, err := os.ReadFile("api_experimental_session_background.go")
	if err != nil {
		t.Fatalf("read api_experimental_session_background.go: %v", err)
	}
	src := string(raw)
	for _, want := range []string{
		"ch:trace row=ROUTE-ADD-075",
		"spec=specs/openapi/upstream/openapi-1.18.33.json#experimental.session.background",
		"test=internal/shim/opencode/api_experimental_session_background_test.go",
		"doc=specs/openapi/upstream/consensus-shim-served-surface.yaml",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("api_experimental_session_background.go trace marker is missing %q", want)
		}
	}
}

// assertInvalidRequestEnvelope decodes the declared InvalidRequestError body
// ({_tag:"InvalidRequestError", message, kind?, field?}) and asserts its
// shape; wantKind/wantField are asserted when non-empty.
func assertInvalidRequestEnvelope(t *testing.T, path string, body []byte, wantKind, wantField string) {
	t.Helper()
	var got struct {
		Tag     string `json:"_tag"`
		Message string `json:"message"`
		Kind    string `json:"kind"`
		Field   string `json:"field"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("POST %s: body is not the declared InvalidRequestError shape: %v (%s)", path, err, body)
	}
	if got.Tag != "InvalidRequestError" {
		t.Errorf("POST %s: _tag = %q, want InvalidRequestError (declared enum)", path, got.Tag)
	}
	if got.Message == "" {
		t.Errorf("POST %s: empty message, want the failure reason", path)
	}
	if wantKind != "" && got.Kind != wantKind {
		t.Errorf("POST %s: kind = %q, want %q", path, got.Kind, wantKind)
	}
	if wantField != "" && got.Field != wantField {
		t.Errorf("POST %s: field = %q, want %q", path, got.Field, wantField)
	}
}
