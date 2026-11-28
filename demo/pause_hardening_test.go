// Package demo: INT-CI-016 pause-wall hardening regression coverage.
//
// Root cause of the 2026-11-28 tier-1 reds ("session stuck in \"paused\"
// with 0 mocked LLM call(s)" after 47s; "crash recovery setup did not reach
// terminal status" after 121s): the mocked smoke output produced an endless
// no-op planning churn, and under host load the churn's SQLite/CPU pressure
// made pre-LLM dispatch steps (claim / context read) fail twice in a row —
// the consecutive-error circuit breaker parked the session before the first
// mocked call landed. The tests then polled the parked session for the full
// 45s/121s budgets with no attribution.
//
// The hardening pins two behaviors: a paused session is an immediate,
// attributed verdict naming the paused session (never a budget burn), and a
// genuinely stuck session times out with full attribution.
//
// ch:trace row=INT-CI-016 spec=none:board-task test=demo/pause_hardening_test.go doc=docs/testing/INT-CI-016.md evidence=docs/testing/INT-CI-016.md witness=none:worker-local-load-rig verdict=none:pending commit=none:pending memory=none:pending
package demo

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSessionServer serves GET /api/v1/sessions/{id} with a fixed status so
// the poll helpers can be driven without the real server binary.
func fakeSessionServer(t *testing.T, status string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v1/sessions/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":     strings.TrimPrefix(r.URL.Path, "/api/v1/sessions/"),
			"status": status,
		})
	}))
}

// TestPollSmokeOutcomeFailsFastOnPaused pins the INT-CI-016 fail-fast
// contract: a paused session is an immediate attributed verdict naming the
// paused session — it must never burn the poll budget.
func TestPollSmokeOutcomeFailsFastOnPaused(t *testing.T) {
	fake := fakeSessionServer(t, "paused")
	defer fake.Close()

	started := time.Now()
	passed, lastStatus, failMsg := pollSmokeOutcome(t, fake.URL, "k", "paused-sesh-intci016",
		func() int { return 0 }, 45*time.Second, func() string { return "server log tail" })
	elapsed := time.Since(started)

	if passed {
		t.Fatal("pollSmokeOutcome reported success for a paused session")
	}
	if lastStatus != "paused" {
		t.Fatalf("lastStatus = %q, want %q", lastStatus, "paused")
	}
	if !strings.Contains(failMsg, "FAIL FAST") {
		t.Errorf("failMsg missing FAIL FAST marker: %q", failMsg)
	}
	if !strings.Contains(failMsg, "paused session paused-sesh-intci016") {
		t.Errorf("failMsg does not name the paused session: %q", failMsg)
	}
	if !strings.Contains(failMsg, "0 mocked LLM call(s)") {
		t.Errorf("failMsg missing mocked-call attribution: %q", failMsg)
	}
	if elapsed > 10*time.Second {
		t.Errorf("paused verdict took %s — fail-fast must stay under 10s", elapsed)
	}
}

// TestPollSmokeOutcomeTimeoutAttribution pins the timeout verdict: a session
// that never reaches a terminal status still fails with full attribution
// (session id, stuck status, mocked-call count) instead of a bare timeout.
func TestPollSmokeOutcomeTimeoutAttribution(t *testing.T) {
	fake := fakeSessionServer(t, "thinking")
	defer fake.Close()

	passed, lastStatus, failMsg := pollSmokeOutcome(t, fake.URL, "k", "starved-sesh-intci016",
		func() int { return 0 }, 1500*time.Millisecond, func() string { return "server log tail" })

	if passed {
		t.Fatal("pollSmokeOutcome reported success for a never-terminating session")
	}
	if lastStatus != "thinking" {
		t.Fatalf("lastStatus = %q, want %q", lastStatus, "thinking")
	}
	if !strings.Contains(failMsg, "TIMEOUT") {
		t.Errorf("failMsg missing TIMEOUT marker: %q", failMsg)
	}
	if !strings.Contains(failMsg, "session starved-sesh-intci016 stuck in \"thinking\"") {
		t.Errorf("failMsg does not name the stuck session and status: %q", failMsg)
	}
}

// TestWaitForStatusFailsFastOnPaused pins the demo waitForStatus hardening:
// a paused session returns false immediately instead of waiting out the
// caller's full budget (the crash-recovery setup burned 4×30s this way).
func TestWaitForStatusFailsFastOnPaused(t *testing.T) {
	fake := fakeSessionServer(t, "paused")
	defer fake.Close()

	started := time.Now()
	ok := waitForStatus(t, fake.URL, "k", "paused-sesh-intci016",
		[]string{"completed", "idle", "failed"}, 30*time.Second)
	elapsed := time.Since(started)

	if ok {
		t.Fatal("waitForStatus reported success for a paused session")
	}
	if elapsed > 5*time.Second {
		t.Errorf("waitForStatus burned %s on a paused session — must fail fast", elapsed)
	}
}

// TestSmokePausedSessionFailsFastEndToEnd reproduces the measured tier-1
// stall against the real server binary: an LLM endpoint that refuses every
// request (HTTP 400 — non-retryable) trips the consecutive-error circuit
// breaker on the first dispatch, parking the session in "paused". The smoke
// poll must return the fail-fast paused verdict naming the session instead
// of burning its 45s budget.
func TestSmokePausedSessionFailsFastEndToEnd(t *testing.T) {
	refusingLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"paused-wall regression fixture"}}`, http.StatusBadRequest)
	}))
	defer refusingLLM.Close()

	portReservation, smokePort := reserveSmokePort(t)
	t.Cleanup(func() { _ = portReservation.Close() })

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "consensus.yaml")
	config := fmt.Sprintf(`server:
  hostname: 127.0.0.1
  port: %d
llm:
  default_model: deepseek-chat
  provider: openai
  base_url: %s/v1
  api_key: smoke-dummy-key
  max_context_tokens: 128000
  max_output_tokens: 16384
harness:
  heartbeat_interval_seconds: 3
  max_iterations: 3
  max_consecutive_errors: 1
  budget_limit_cents: 100
database:
  url: "sqlite://%s"
  max_open_conns: 4
logging:
  level: info
compression:
  enabled: false
`, smokePort, refusingLLM.URL, filepath.Join(tmpDir, "paused-wall.db"))
	if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	if err := portReservation.Close(); err != nil {
		t.Fatalf("release loopback port reservation: %v", err)
	}
	adminKey, cmd, serverLog, err := startServer(t, configPath)
	if err != nil {
		t.Fatalf("start server: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	serverURL := fmt.Sprintf("http://127.0.0.1:%d", smokePort)
	if !waitForHealth(serverURL, 20*time.Second) {
		t.Fatalf("server not healthy within 20s")
	}

	sid := createSession(t, serverURL, adminKey, "Paused-wall regression: this loop must trip the breaker.")
	sendMsg(t, serverURL, adminKey, sid, "Start working now.")

	passed, lastStatus, failMsg := pollSmokeOutcome(t, serverURL, adminKey, sid,
		func() int { return 0 }, 45*time.Second, func() string { return logTail(serverLog, 40) })

	if passed {
		t.Fatal("smoke poll reported success while the LLM endpoint refuses every request")
	}
	if lastStatus != "paused" {
		t.Fatalf("session ended in %q, want %q (failMsg: %s)", lastStatus, "paused", failMsg)
	}
	if !strings.Contains(failMsg, "FAIL FAST") {
		t.Errorf("failMsg missing FAIL FAST marker: %q", failMsg)
	}
	if !strings.Contains(failMsg, fmt.Sprintf("paused session %s", sid)) {
		t.Errorf("failMsg does not name the paused session: %q", failMsg)
	}
}
