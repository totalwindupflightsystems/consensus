// Package api: INT-CI-017 residual contention tests (S9 soak attempt7,
// 8 API-layer busy errors, 0 in the previously-fixed arms).
//
// Attempt7 attribution: every remaining "database is locked" in serve.log
// was the message-admission write path in handleSessionMessage —
//
//   - 7x "api: failed to insert memory event ... sqlite: exec: database is
//     locked (5) (SQLITE_BUSY)" — the user_message INSERT
//     (internal/api/sessions.go, handleSessionMessage);
//   - 1x "api: failed to wake session for message ... sqlite: query:
//     database is locked (5) (SQLITE_BUSY)" — the wake CAS
//     (transitionToThinkingIfUnchanged) on the idle/booting/failed arm.
//
// Both statements now route through the bounded busy-retry seam
// (internal/api/sqlite_busy.go), the same pattern as the harness seams
// (internal/harness/planning.go retryOnSQLiteBusy / claimSessionWithRetry).
// busy_timeout is NOT widened. These tests must FAIL pre-fix: pre-fix the
// contended INSERT surfaces HTTP 500 "failed to store message" and the
// contended CAS surfaces HTTP 500 "failed to resume session", both carrying
// the byte-identical production error "database is locked (5)" on the log
// surface the soak gate greps.
package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wojons/consensus/internal/db"
	"github.com/wojons/consensus/internal/db/driver"
	"github.com/wojons/consensus/internal/hitl"
)

// apiBusyErrorText is the modernc.org/sqlite SQLITE_BUSY rendering that
// reaches serve.log through the wrapped error chain — the exact string the
// S9 soak gate greps for ("database is locked").
const apiBusyErrorText = "database is locked (5) (SQLITE_BUSY)"

// apiBusyLikeError matches the sqliteBusyCoder seam (Code() int, code 5)
// and renders exactly like the driver's busy error.
type apiBusyLikeError struct{}

func (apiBusyLikeError) Error() string { return apiBusyErrorText }
func (apiBusyLikeError) Code() int     { return 5 }

// failBusyQuerier fails the first failQueries Query calls with the
// production busy error chain ("sqlite: query: %w", as the sqlite driver
// wrapper renders it), then succeeds.
type failBusyQuerier struct {
	failQueries int
	queries     int
}

func (q *failBusyQuerier) Query(context.Context, string, ...any) ([]db.Row, error) {
	q.queries++
	if q.failQueries > 0 {
		q.failQueries--
		return nil, fmt.Errorf("sqlite: query: %w", apiBusyLikeError{})
	}
	return []db.Row{{"id": "woken"}}, nil
}

// apiSlogCapture collects INFO+ records so tests can assert no
// "database is locked" text reaches serve.log-class output.
type apiSlogCapture struct {
	mu      sync.Mutex
	entries []string
}

func (c *apiSlogCapture) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelInfo
}

func (c *apiSlogCapture) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		fmt.Fprintf(&b, " %s=%v", a.Key, a.Value.Resolve())
		return true
	})
	c.mu.Lock()
	c.entries = append(c.entries, b.String())
	c.mu.Unlock()
	return nil
}

func (c *apiSlogCapture) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c *apiSlogCapture) WithGroup(string) slog.Handler      { return c }

func (c *apiSlogCapture) contains(needle string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.entries {
		if strings.Contains(e, needle) {
			return true
		}
	}
	return false
}

func installAPISlogCapture(t *testing.T) *apiSlogCapture {
	t.Helper()
	capture := &apiSlogCapture{}
	prev := slog.Default()
	slog.SetDefault(slog.New(capture))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return capture
}

// TestWakeCASRetriesUnderSQLiteBusy pins the wake-CAS seam: 4 contended
// attempts (the depth that killed the attempt7 wake) recover on attempt 5;
// exhaustion stays bounded at the seam budget and stays busy-typed; a
// non-busy error is never retried.
func TestWakeCASRetriesUnderSQLiteBusy(t *testing.T) {
	t.Run("recovers after contended attempts", func(t *testing.T) {
		q := &failBusyQuerier{failQueries: 4}
		applied, err := transitionToThinkingWithBusyRetry(context.Background(), q, "s1", "idle", 3, "2026-12-07T00:00:00Z")
		if err != nil {
			t.Fatalf("wake CAS after 4 busy attempts: %v", err)
		}
		if !applied {
			t.Fatal("wake CAS applied = false, want true")
		}
		if q.queries != 5 {
			t.Errorf("wake CAS attempts = %d, want 5 (4 busy + 1 success)", q.queries)
		}
	})

	t.Run("exhaustion stays bounded and busy-typed", func(t *testing.T) {
		q := &failBusyQuerier{failQueries: 1000}
		_, err := transitionToThinkingWithBusyRetry(context.Background(), q, "s1", "idle", 3, "2026-12-07T00:00:00Z")
		if err == nil {
			t.Fatal("wake CAS error = nil, want the busy error at budget exhaustion")
		}
		if !isSQLiteBusyError(err) {
			t.Fatalf("wake CAS error = %v, want a busy-class error", err)
		}
		if !strings.Contains(err.Error(), apiBusyErrorText) {
			t.Errorf("wake CAS error =\n  %q\nwant it to carry the byte-identical production busy text:\n  %q", err.Error(), apiBusyErrorText)
		}
		if got, want := q.queries, apiSQLiteBusyMaxRetries+1; got != want {
			t.Errorf("wake CAS attempts = %d, want %d (bounded by apiSQLiteBusyMaxRetries)", got, want)
		}
	})

	t.Run("non-busy error is never retried", func(t *testing.T) {
		// A querier whose failure is NOT busy-class must surface the error
		// immediately, un-retried.
		plain := errors.New("sqlite: query: not a busy error")
		stub := &plainFailQuerier{err: plain}
		_, err := transitionToThinkingWithBusyRetry(context.Background(), stub, "s1", "idle", 3, "2026-12-07T00:00:00Z")
		if !errors.Is(err, plain) {
			t.Fatalf("wake CAS error = %v, want the plain error surfaced un-retried", err)
		}
		if stub.queries != 1 {
			t.Errorf("wake CAS attempts = %d, want 1 (non-busy errors are not retried)", stub.queries)
		}
	})
}

// plainFailQuerier always fails with a fixed non-busy error.
type plainFailQuerier struct {
	err     error
	queries int
}

func (q *plainFailQuerier) Query(context.Context, string, ...any) ([]db.Row, error) {
	q.queries++
	return nil, q.err
}

// holdAPIWriteLock grabs SQLite's write lock on a dedicated connection (BEGIN
// IMMEDIATE) and releases it after holdFor — the same technique as
// internal/harness/planning_contention_residual_test.go.
func holdAPIWriteLock(t *testing.T, conn db.DB, holdFor time.Duration) {
	t.Helper()
	holder, err := conn.(db.WriteTxBeginner).BeginWriteTx(context.Background())
	if err != nil {
		t.Fatalf("grab write lock: %v", err)
	}
	go func() {
		time.Sleep(holdFor)
		_ = holder.Rollback()
	}()
}

// newBusyTestServer is newIntegrationServer on a temp FILE-backed SQLite
// database. The in-memory shared-cache variant masks busy_timeout expiry
// (shared-cache unlock-notify semantics let the contended INSERT wait out
// the whole hold), so the contention regression must run on the same
// file-backed WAL store the harness contention tests use — there, a single
// attempt expires exactly one busy_timeout (5000ms) after it starts, which
// is the production behavior this seam fixes.
func newBusyTestServer(t *testing.T) *integrationServer {
	t.Helper()

	ctx := context.Background()
	tmpFile, err := os.CreateTemp("", "consensus-api-busy-*.db")
	if err != nil {
		t.Fatalf("create temp db: %v", err)
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	t.Cleanup(func() {
		_ = os.Remove(tmpPath)
		_ = os.Remove(tmpPath + "-wal")
		_ = os.Remove(tmpPath + "-shm")
	})

	conn, err := driver.Open(ctx, db.Config{URL: "sqlite://" + tmpPath})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	if err := runIntegrationMigration(ctx, conn); err != nil {
		t.Fatalf("migration: %v", err)
	}
	if err := conn.Exec(ctx, `INSERT INTO model_registry (model_id, tier, max_context, cost_per_m_in, cost_per_m_out) VALUES ('gpt-4o', 1, 128000, 2.50, 10.00)`); err != nil {
		t.Fatalf("seed model: %v", err)
	}

	adminKey := "cs_ak_admin_test_1234567890_abcdef"
	hash := sha256Hash(adminKey)
	prefix := "cs_ak_ad"
	if err := conn.Exec(ctx, `INSERT INTO api_keys (id, key_hash, key_prefix, scope, created_at) VALUES ('key-admin-1', $1, $2, 'admin', datetime('now'))`, hash, prefix); err != nil {
		t.Fatalf("create admin key: %v", err)
	}

	srv := NewServer(ServerConfig{
		Addr: ":0",
		DB:   conn,
		HITL: hitl.New(conn),
	})
	_ = hitl.New(conn).SetConfiguration(ctx, hitl.DefaultConfiguration())
	return &integrationServer{Server: srv, conn: conn, adminKey: adminKey}
}

// TestSessionMessageRetriesUnderWriteContention is the end-to-end Arm A
// regression on a real SQLite database: a message POST to an idle session
// races a writer that holds the single write lock past one full busy_timeout.
// Pre-fix the INSERT failed with "sqlite: exec: database is locked (5)" and
// the endpoint returned 500 "failed to store message" (attempt7: 7 such log
// lines); post-fix the bounded seam re-runs the INSERT once the lock frees
// and the endpoint returns 200 with the session woken.
func TestSessionMessageRetriesUnderWriteContention(t *testing.T) {
	captured := installAPISlogCapture(t)

	is := newBusyTestServer(t)
	defer is.close()

	sessionID := "01700000-0000-0000-0000-000000000001"
	if err := is.conn.Exec(context.Background(),
		`INSERT INTO sessions (id, agent_name, model_id, status, trust_level, goal)
		 VALUES ($1, 'intc017-agent', 'gpt-4o', 'idle', 'high', 'api busy retry regression')`,
		sessionID); err != nil {
		t.Fatalf("insert session: %v", err)
	}

	// Hold the write lock across TWO full busy_timeout budgets (11s > 2×5s):
	// the INSERT's first attempt starts ≈0.3s into the hold and expires at
	// ≈5.3s with the lock still held — pre-fix that busy error is the 500
	// response (no retry existed); post-fix the first retry begins ≈10ms
	// later, waits out the remainder of the hold, and acquires at ≈11s. The
	// 2× margin keeps the red arm deterministic (a 5.4s hold can expire a
	// late-starting attempt right at the release).
	holdAPIWriteLock(t, is.conn, 11*time.Second)

	body := `{"role":"user","content":"wake under contention"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sessions/"+sessionID+"/message", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+is.adminKey)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	is.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("POST message under contention: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "message_received") {
		t.Errorf("POST body = %s, want message_received", w.Body.String())
	}

	// No busy text anywhere on the serve.log-class surface.
	if captured.contains("database is locked") {
		t.Errorf("log surface contains 'database is locked' after the api seam fix:\n%s", strings.Join(captured.entries, "\n"))
	}
	if captured.contains("failed to insert memory event") {
		t.Errorf("log surface contains the insert failure signature:\n%s", strings.Join(captured.entries, "\n"))
	}

	// The insert is durable and the wake CAS applied (idle → thinking).
	row, err := is.conn.QueryRow(context.Background(), `SELECT status FROM sessions WHERE id = $1`, sessionID)
	if err != nil {
		t.Fatalf("query session: %v", err)
	}
	if got := toString(row["status"]); got != "thinking" {
		t.Errorf("session status = %q, want thinking (wake survived contention)", got)
	}
	rows, err := is.conn.Query(context.Background(),
		`SELECT COUNT(*) AS cnt FROM memory_events WHERE session_id = $1 AND type = 'user_message'`, sessionID)
	if err != nil {
		t.Fatalf("query messages: %v", err)
	}
	if got := toInt(rows[0]["cnt"]); got != 1 {
		t.Errorf("stored user messages = %d, want 1 (insert durable under contention)", got)
	}
}
