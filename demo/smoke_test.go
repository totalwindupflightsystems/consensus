// Package demo: keyless smoke test (C-GAP-019).
//
// TestSmokeKeyless runs the full agent harness loop end-to-end against a
// mocked OpenAI-compatible LLM endpoint: real server binary, real SQLite
// database, real session → heartbeat → LLM call → memory events. It needs
// no API key, no network egress, and no cost.
//
// Run: make smoke   (or: timeout 60 go test -run Smoke ./demo/)
package demo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func reserveSmokePort(t *testing.T) (net.Listener, int) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("smoke: reserve loopback port: %v", err)
	}
	return listener, listener.Addr().(*net.TCPAddr).Port
}

func TestSmokePortReservationsAreIndependent(t *testing.T) {
	first, firstPort := reserveSmokePort(t)
	defer func() { _ = first.Close() }()
	second, secondPort := reserveSmokePort(t)
	defer func() { _ = second.Close() }()

	if firstPort == secondPort {
		t.Fatalf("concurrent smoke reservations reused port %d", firstPort)
	}
}

// TestSmokeKeyless is the keyless smoke path for a fresh checkout: it proves
// the server boots, migrates a scratch SQLite DB, serves the API, claims a
// session on the heartbeat, calls the configured LLM endpoint, and finishes
// the loop — all against a local mock, in under 60 seconds.
func TestSmokeKeyless(t *testing.T) {
	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════════════════════════╗")
	fmt.Println("║     CONSENSUS — Keyless Smoke Test (mocked LLM)             ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════╝")
	fmt.Println()

	portReservation, smokePort := reserveSmokePort(t)
	t.Cleanup(func() { _ = portReservation.Close() })

	// ---- Phase 1: mock OpenAI-compatible /v1/chat/completions endpoint ----
	var mu sync.Mutex
	llmCalls := 0
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		llmCalls++
		n := llmCalls
		mu.Unlock()
		fmt.Printf("smoke: LLM request received by mock (#%d)\n", n)
		w.Header().Set("Content-Type", "application/json")
		// Minimal valid chat.completions body; content is a JSON AgentOutput
		// that answers with a terminal respond action (INT-CI-016). The
		// previous fixture returned an all-empty output, which the planner
		// classifies as a no-op every turn: max-turns-no-productive-work then
		// ROLLS BACK the transaction holding the turn-1 user-message
		// consumption stamps, requeueArrivedUserMessages re-wakes the session
		// on the "unconsumed" message, and the loop re-plans forever —
		// 250-440 mocked calls per smoke run (live-probed 2026-11-28). A
		// respond output commits the consumption stamps with the iteration,
		// so the loop converges on turn 1 and the smoke measures the real
		// harness loop instead of racing a churn window.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    "smoke-1",
			"model": "smoke-model",
			"choices": []map[string]any{{
				"message": map[string]any{
					"role":    "assistant",
					"content": `{"internal_monologue":"keyless smoke ok","memory_state_changes":[],"system_actions":["respond"],"message_to_user":"keyless smoke: loop complete","tool_requests":[],"sub_agent_spawns":[]}`,
				},
			}},
			"usage": map[string]int64{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		})
	}))
	defer mock.Close()

	// ---- Phase 2: scratch config — dummy key, mock base URL, SQLite DB ----
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "smoke.db")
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
  max_consecutive_errors: 2
  budget_limit_cents: 100
database:
  url: "sqlite://%s"
  max_open_conns: 4
logging:
  level: info
compression:
  enabled: false
`, smokePort, mock.URL, dbPath)
	if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
		t.Fatalf("smoke: write config: %v", err)
	}

	// ---- Phase 3: start the real server binary (built once in TestMain) ----
	if err := portReservation.Close(); err != nil {
		t.Fatalf("smoke: release loopback port reservation: %v", err)
	}
	adminKey, cmd, serverLog, err := startServer(t, configPath)
	if err != nil {
		t.Fatalf("smoke: start server: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	serverURL := fmt.Sprintf("http://127.0.0.1:%d", smokePort)
	if !waitForHealth(serverURL, 20*time.Second) {
		t.Fatalf("smoke: server not healthy within 20s")
	}
	fmt.Println("smoke: server up (health OK)")

	// ---- Phase 4: create session, wake it, let the heartbeat claim it ----
	sid := createSession(t, serverURL, adminKey, "Keyless smoke: return a short plan and finish.")
	fmt.Println("smoke: session created")
	sendMsg(t, serverURL, adminKey, sid, "Start working now.")
	fmt.Println("smoke: session woken — waiting for heartbeat + mocked LLM calls...")

	// ---- Phase 5: poll until the mock answered and the session is done ----
	callsFn := func() int { mu.Lock(); defer mu.Unlock(); return llmCalls }
	passed, status, failMsg := pollSmokeOutcome(t, serverURL, adminKey, sid, callsFn,
		settleBudget(t, 45*time.Second), func() string { return logTail(serverLog, 40) })
	if !passed {
		t.Fatalf("smoke: %s", failMsg)
	}
	fmt.Printf("smoke: session reached status %q after %d mocked LLM call(s)\n", status, callsFn())
	fmt.Println("smoke: PASS — keyless end-to-end harness loop works")

	// INT-CI-016 churn regression guard: the respond fixture converges the
	// planning loop on turn 1, so a healthy run spends a handful of mocked
	// calls at most. A double-digit count means the no-op requeue churn is
	// back (DF-CONSENSUS-084 requeue × rolled-back consumption stamps) and
	// the smoke is riding a transient idle window again — the load amplifier
	// behind the 2026-11-28 tier-1 pause stalls.
	if got := callsFn(); got > smokePassBudget {
		t.Fatalf("smoke: loop spent %d mocked LLM call(s), budget %d — the no-op requeue churn is back; see docs/testing/INT-CI-016.md", got, smokePassBudget)
	}
}

// smokePassBudget bounds the mocked-LLM calls one converged keyless smoke
// loop may spend (INT-CI-016). The mocked respond output ends planning on
// turn 1, so a healthy run lands in 1 call; the headroom covers client
// retries and a second dispatch.
const smokePassBudget = 6

// pollSmokeOutcome is the poll loop of TestSmokeKeyless (INT-CI-016).
//
// It returns passed=true when the mocked loop reaches a terminal status
// within budget with at least one mocked call. On failure it returns a fully
// attributed failMsg. Three verdicts:
//
//   - paused (fail fast): the consecutive-error circuit breaker parked the
//     session — two consecutive pre-LLM dispatch failures (claim / context
//     read) under host load, or repeated LLM errors. A paused session never
//     recovers by polling, so the verdict is decided the moment the pause is
//     observable and names the paused session; pre-fix, the test polled a
//     paused session for the full 45s budget ("session stuck in \"paused\"
//     with 0 mocked LLM call(s)" — tier-1 reds of 2026-11-28).
//   - pass: status completed/idle with calls >= 1 (unchanged contract).
//   - timeout: no terminal status in budget; the message names the session,
//     its stuck status, the mocked-call count and the server log tail.
func pollSmokeOutcome(t *testing.T, url, key, sid string, callsFn func() int, budget time.Duration, logTailFn func() string) (passed bool, lastStatus string, failMsg string) {
	t.Helper()
	started := time.Now()
	deadline := started.Add(budget)
	for time.Now().Before(deadline) {
		status := sessionStatus(t, url, key, sid)
		if status == "paused" {
			return false, status, fmt.Sprintf(
				"FAIL FAST after %s — paused session %s with %d mocked LLM call(s): the consecutive-error "+
					"circuit breaker parked it (pre-LLM dispatch failures under load, or repeated LLM errors), "+
					"and polling cannot resume a paused session.\nSession state: %s\nServer log tail:\n%s",
				time.Since(started).Round(time.Millisecond), sid, callsFn(),
				sessionJSON(t, url, key, sid), logTailFn(),
			)
		}
		if calls := callsFn(); calls >= 1 && (status == "completed" || status == "idle") {
			return true, status, ""
		}
		time.Sleep(2 * time.Second)
	}
	status := sessionStatus(t, url, key, sid)
	return false, status, fmt.Sprintf(
		"TIMEOUT after %s — session %s stuck in %q with %d mocked LLM call(s).\n"+
			"Session state: %s\nServer log tail:\n%s",
		time.Since(started).Round(time.Millisecond), sid, status, callsFn(),
		sessionJSON(t, url, key, sid), logTailFn(),
	)
}

// sessionStatus returns the session's status field ("" if absent).
func sessionStatus(t *testing.T, url, key, sid string) string {
	t.Helper()
	s := getSession(t, url, key, sid)
	if st, ok := s["status"].(string); ok {
		return st
	}
	return ""
}

// sessionJSON returns the raw session JSON for timeout diagnostics.
func sessionJSON(t *testing.T, url, key, sid string) string {
	t.Helper()
	return api(t, url, key, "GET", fmt.Sprintf("/api/v1/sessions/%s", sid), "").Body
}

// logTail returns the last n lines of a captured process log buffer.
func logTail(buf *bytes.Buffer, n int) string {
	lines := strings.Split(buf.String(), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
