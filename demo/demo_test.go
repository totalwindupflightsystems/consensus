// Package demo: live demonstration — real server, real LLM calls, real results.
//
// Run: DEEPSEEK_API_KEY=sk-... go test -v -run TestDemo -timeout 300s ./demo/
//
// This launches Consensus, creates sessions that the heartbeat picks up,
// waits for the planning loop to process them with real LLM calls, then
// displays the results: memory events, session status, and audit trail.
package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/wojons/consensus/internal/db"
	"github.com/wojons/consensus/internal/db/driver"
	"github.com/wojons/consensus/internal/recoverydiag"
)

const demoPort = 18885

var demoBin string

func TestMain(m *testing.M) {
	projectRoot, err := findProjectRoot()
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}
	// Build into a per-run unique temp dir: a fixed os.TempDir()/consensus-demo path
	// collides across users on clean machines (QA-CONSENSUS-14 — stale binary owned
	// by another user => 'permission denied' on go build output).
	tmpDir, err := os.MkdirTemp("", "consensus-demo-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	tmpBin := filepath.Join(tmpDir, "consensus-demo")
	build := exec.Command("go", "build", "-o", tmpBin, "./cmd/consensus/")
	build.Dir = projectRoot
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "BUILD FAILED: %v\n%s\n", err, out)
		os.Exit(1)
	}
	demoBin = tmpBin
	os.Exit(m.Run())
}

func TestDemo_FullAgentHarness(t *testing.T) {
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		t.Skip("DEEPSEEK_API_KEY not set")
	}
	// Prevent unrelated inherited keys from overriding the selected provider.
	t.Setenv("OPENROUTER_API_KEY", "")
	t.Setenv("CONSENSUS_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")

	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════════════════════════╗")
	fmt.Println("║     Consensus — Real LLM-Powered Agent Harness Demo         ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════╝")
	fmt.Println()

	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "demo.db")
	configPath := filepath.Join(tmpDir, "consensus.yaml")

	config := fmt.Sprintf(`server:
  port: %d
  bootstrap_api_key_ttl: 2160h
  admin_api_key_ttl: 2160h
llm:
  default_model: deepseek-flash
  provider: openai
  base_url: https://api.deepseek.com/v1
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
`, demoPort, dbPath)
	_ = os.WriteFile(configPath, []byte(config), 0644)

	// Start server
	adminKey, cmd, serverLog, err := startServer(t, configPath)
	t.Cleanup(func() {
		if t.Failed() && serverLog != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			for _, line := range strings.Split(serverLog.String(), "\n") {
				if strings.Contains(line, "level=ERROR") {
					t.Log(strings.ReplaceAll(line, apiKey, "[REDACTED]"))
				}
			}
		}
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	serverURL := fmt.Sprintf("http://127.0.0.1:%d", demoPort)
	if !waitForHealth(serverURL, 15*time.Second) {
		t.Fatal("not healthy")
	}
	fmt.Printf("✓ Server started — admin key: %s...\n", adminKey[:25])
	fmt.Println("✓ Heartbeat loop active — will auto-process sessions")

	// DEMO 1: Create a session and let the heartbeat process it.
	// The goal stays on whitelisted tables (tasks, memory_events — see
	// internal/security/classifier.go NewTableWhitelist): a goal that writes a
	// NEW agent-owned table fails deterministically when the model emits the
	// SQL and ["commit"] in the same turn — the commit path enforces the
	// DML table whitelist on memory_state_changes (planning.go
	// applyMemoryStateChanges), while mid-planning turns stage the same SQL
	// unpoliced. Channel choice is the model's, so only whitelisted writes
	// are turn-structure-proof.
	// ===================================================================
	fmt.Println()
	fmt.Println("━━━ DEMO 1: Agent Plans & Executes via LLM ━━━")

	s1 := createSession(t, serverURL, adminKey, "Insert 3 sample rows into the existing tasks table (use your session id, titles task-1, task-2, task-3), then record a text_block memory event confirming the insert. Use only the existing tasks and memory_events tables; do not create any new tables.")
	fmt.Printf("   Session %s created\n", s1[:20]+"...")
	// Wake session: send a message to transition from "booting" to "thinking"
	sendMsg(t, serverURL, adminKey, s1, "Start working on the task now.")
	fmt.Println("   Waking session for heartbeat pickup...")

	// Wait for heartbeat to pick it up (max 3 iterations at 3s heartbeat = ~15s)
	fmt.Println("   Waiting for heartbeat to process session...")
	if !waitForStatus(t, serverURL, adminKey, s1, []string{"completed", "idle"}, settleBudget(t, 75*time.Second)) {
		t.Fatalf("demo 1 did not reach a terminal status: %s", sessionStatus(t, serverURL, adminKey, s1))
	}

	showSessionResult(t, serverURL, adminKey, s1, "Demo 1")

	// ===================================================================
	// DEMO 2: Two sessions with different topics
	// ===================================================================
	fmt.Println()
	fmt.Println("━━━ DEMO 2: Multi-Topic Sessions ━━━")

	s2 := createSession(t, serverURL, adminKey, "You are a security auditor. List 3 common web vulnerabilities and store each as a text_block event in the existing memory_events table. Do not create tables or write to any other table.")
	sendMsg(t, serverURL, adminKey, s2, "Start the security audit now.")
	s3 := createSession(t, serverURL, adminKey, "You are a performance engineer. Identify 3 database optimization strategies and record each as a text_block event in the existing memory_events table. Do not create tables or write to any other table.")
	sendMsg(t, serverURL, adminKey, s3, "Start the performance analysis now.")

	fmt.Println("   Waiting for both sessions to process...")
	if !waitForStatus(t, serverURL, adminKey, s2, []string{"completed", "idle"}, settleBudget(t, 75*time.Second)) {
		t.Fatalf("demo 2a did not reach a terminal status: %s", sessionStatus(t, serverURL, adminKey, s2))
	}
	if !waitForStatus(t, serverURL, adminKey, s3, []string{"completed", "idle"}, settleBudget(t, 75*time.Second)) {
		t.Fatalf("demo 2b did not reach a terminal status: %s", sessionStatus(t, serverURL, adminKey, s3))
	}

	showSessionResult(t, serverURL, adminKey, s2, "Demo 2a (Security)")
	fmt.Println()
	showSessionResult(t, serverURL, adminKey, s3, "Demo 2b (Performance)")

	// ===================================================================
	// DEMO 3: Crash Recovery
	// ===================================================================
	fmt.Println()
	fmt.Println("━━━ DEMO 3: Crash Recovery ━━━")

	s4 := createSession(t, serverURL, adminKey, "Record a text_block memory event in the existing memory_events table whose content is the committed crash-test result: survived=yes. Use only the existing memory_events table; do not create any new tables.")
	sendMsg(t, serverURL, adminKey, s4, "Commit the crash test task and its memory record now.")
	fmt.Printf("   Session %s created — waiting for one committed agent artifact...\n", s4[:20]+"...")
	if !waitForStatus(t, serverURL, adminKey, s4, []string{"completed", "idle"}, settleBudget(t, 75*time.Second)) {
		// INT-CI-016: name the session and its last observed status — under
		// host load the setup stall was a paused session, and the bare
		// message burned the remaining budgets with no attribution.
		t.Fatalf("crash recovery setup did not reach a terminal status: session %s last observed in %q (INT-CI-016 attribution)",
			s4, sessionStatus(t, serverURL, adminKey, s4))
	}

	// Establish committed progress before the crash. User input alone is not
	// sufficient evidence: the snapshot must contain an agent memory row,
	// iteration commit, or committed audit row.
	preRecovery := readRecoverySnapshot(t, dbPath, s4)
	if err := recoverydiag.VerifyDurableAgentProgress(preRecovery, preRecovery); err != nil {
		t.Fatalf("crash recovery setup: %v (%s)", err, preRecovery.Diagnostic())
	}
	fmt.Printf("   Pre-crash committed evidence: %s\n", preRecovery.Diagnostic())

	// Wake a second iteration and observe the durable planning claim before
	// killing the process. This is an in-flight crash, not a post-completion kill.
	sendMsg(t, serverURL, adminKey, s4, "Begin a second transaction that records another memory event noting the in-flight verification pass, but do not reuse the previous result.")
	inFlightStatus := waitForInFlightStatus(t, serverURL, adminKey, s4, settleBudget(t, 20*time.Second))
	if inFlightStatus == "" {
		t.Fatal("session never entered an in-flight status; refusing to claim a crash-recovery proof")
	}
	fmt.Printf("   ✓ Observed in-flight status %q\n", inFlightStatus)

	// Kill server while the second transaction is open.
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	fmt.Println("   💥 Server killed while work was in flight")

	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		t.Fatal("database missing!")
	}
	fmt.Println("   ✓ Database intact on disk")

	crashRecovery := readRecoverySnapshot(t, dbPath, s4)
	if err := recoverydiag.VerifyDurableAgentProgress(preRecovery, crashRecovery); err != nil {
		t.Fatalf("committed evidence lost at crash boundary: %v", err)
	}
	fmt.Printf("   Recovery diagnostics after abnormal exit: %s\n", crashRecovery.Diagnostic())

	// Restart — same DB, key survives in DB.
	cmd2, err2 := restartServer(t, configPath)
	if err2 != nil {
		t.Fatalf("restart: %v", err2)
	}
	defer func() { _ = cmd2.Process.Kill() }()

	if !waitForHealth(serverURL, 15*time.Second) {
		t.Fatal("restart not healthy")
	}
	fmt.Println("   ✓ Server restarted")

	postRecovery := readRecoverySnapshot(t, dbPath, s4)
	if err := recoverydiag.VerifyDurableAgentProgress(preRecovery, postRecovery); err != nil {
		t.Fatalf("crash recovery proof failed: %v (pre: %s; post: %s)",
			err, preRecovery.Diagnostic(), postRecovery.Diagnostic())
	}
	fmt.Printf("   ✓ Committed agent artifact survived restart: %s\n", postRecovery.Diagnostic())
	fmt.Println("   ℹ In-flight transaction is not claimed as durable; staged/executed residue is reported above")

	// ===================================================================
	// SUMMARY
	// ===================================================================
	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════════════════════════╗")
	fmt.Println("║                      DEMO COMPLETE                          ║")
	fmt.Println("╠══════════════════════════════════════════════════════════════╣")
	fmt.Println("║  Real LLM calls: DeepSeek V4 Flash (via HTTPS API)          ║")
	fmt.Println("║  Agent plans, executes SQL, stores memory — autonomously    ║")
	fmt.Println("║  Committed agent progress survives restart                  ║")
	fmt.Println("║  Sessions queryable via REST API                            ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════╝")
	fmt.Println()

	_ = cmd2.Process.Kill()
}

// ============================================================================
// Server lifecycle
// ============================================================================

func startServer(t *testing.T, configPath string) (string, *exec.Cmd, *bytes.Buffer, error) {
	t.Helper()
	cmd := exec.Command(demoBin, "--config", configPath, "serve")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stdout
	if err := cmd.Start(); err != nil {
		return "", nil, nil, err
	}
	adminKey := ""
	deadline := time.After(20 * time.Second)
	for adminKey == "" {
		select {
		case <-deadline:
			_ = cmd.Process.Kill()
			return "", nil, nil, fmt.Errorf("key timeout. Output:\n%s", stdout.String())
		default:
			for _, line := range strings.Split(stdout.String(), "\n") {
				for _, f := range strings.Fields(line) {
					if strings.HasPrefix(f, "key=cs_ak_") {
						adminKey = strings.TrimPrefix(f, "key=")
						adminKey = strings.Trim(strings.TrimSuffix(adminKey, ","), `"'`)
					}
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	return adminKey, cmd, &stdout, nil
}

// restartServer starts serve without parsing a new key (DB already has one).
func restartServer(t *testing.T, configPath string) (*exec.Cmd, error) {
	t.Helper()
	cmd := exec.Command(demoBin, "--config", configPath, "serve")
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

// sendMsg sends a message to a session, waking it from "booting" to "thinking".
func sendMsg(t *testing.T, url, key, sid, content string) {
	body := fmt.Sprintf(`{"type":"user_instruction","content":"%s"}`, strings.ReplaceAll(content, `"`, `\"`))
	api(t, url, key, "POST", fmt.Sprintf("/api/v1/sessions/%s/message", sid), body)
}

// ============================================================================
// API helpers
// ============================================================================

func createSession(t *testing.T, url, key, goal string) string {
	body := fmt.Sprintf(`{"agent_name":"demo","model_id":"deepseek-flash","goal":"%s"}`, goal)
	resp := api(t, url, key, "POST", "/api/v1/sessions", body)
	var r struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(resp.Body), &r)
	if r.ID == "" {
		t.Fatalf("create session: %d %s", resp.Status, resp.Body)
	}
	return r.ID
}

func getMemory(t *testing.T, url, key, sid string) []map[string]interface{} {
	resp := api(t, url, key, "GET", fmt.Sprintf("/api/v1/sessions/%s/memory", sid), "")
	var r []map[string]interface{}
	_ = json.Unmarshal([]byte(resp.Body), &r)
	return r
}

func getSession(t *testing.T, url, key, sid string) map[string]interface{} {
	resp := api(t, url, key, "GET", fmt.Sprintf("/api/v1/sessions/%s", sid), "")
	var r map[string]interface{}
	_ = json.Unmarshal([]byte(resp.Body), &r)
	return r
}

func readRecoverySnapshot(t *testing.T, dbPath, sessionID string) recoverydiag.Snapshot {
	t.Helper()
	ctx := context.Background()
	database, err := driver.Open(ctx, db.Config{URL: "sqlite://" + dbPath, MaxOpenConns: 1})
	if err != nil {
		t.Fatalf("open recovery diagnostics database: %v", err)
	}
	defer func() { _ = database.Close() }()

	snapshot, err := recoverydiag.Read(ctx, database, sessionID)
	if err != nil {
		t.Fatalf("read recovery diagnostics: %v", err)
	}
	return snapshot
}

func waitForInFlightStatus(t *testing.T, url, key, sid string, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		session := getSession(t, url, key, sid)
		status, _ := session["status"].(string)
		switch status {
		case "planning", "tool_exec", "executing":
			return status
		case "failed", "paused":
			return ""
		}
		time.Sleep(100 * time.Millisecond)
	}
	return ""
}

func waitForStatus(t *testing.T, url, key, sid string, targets []string, timeout time.Duration) bool {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case <-deadline:
			return false
		default:
			s := getSession(t, url, key, sid)
			status := ""
			if st, ok := s["status"].(string); ok {
				status = st
			}
			for _, tgt := range targets {
				if status == tgt {
					return true
				}
			}
			// INT-CI-016: a paused session never reaches a terminal target by
			// polling — the circuit-breaker / HITL pause wall holds it until an
			// operator resumes. Return early with attribution instead of burning
			// the caller's full budget (the tier-1 reds of 2026-11-28 waited out
			// sequential 30s budgets here on a paused session).
			if status == "paused" || status == "failed" {
				t.Logf("waitForStatus: session %s ended in %q (fail-fast)", sid, status)
				return false
			}
			time.Sleep(2 * time.Second)
		}
	}
}

func showSessionResult(t *testing.T, url, key, sid, label string) {
	s := getSession(t, url, key, sid)
	status := ""
	if st, ok := s["status"].(string); ok {
		status = st
	}
	iteration := float64(0)
	if it, ok := s["iteration"].(float64); ok {
		iteration = it
	}
	tokensIn := float64(0)
	if ti, ok := s["tokens_used_in"].(float64); ok {
		tokensIn = ti
	}
	tokensOut := float64(0)
	if to, ok := s["tokens_used_out"].(float64); ok {
		tokensOut = to
	}

	fmt.Printf("   ┌─ %s ─────────────────────────────\n", label)
	fmt.Printf("   │ Status: %s | Iterations: %.0f | Tokens: %.0f in / %.0f out\n",
		status, iteration, tokensIn, tokensOut)

	mem := getMemory(t, url, key, sid)
	fmt.Printf("   │ Memory events: %d\n", len(mem))

	// Show the most recent events first
	sort.Slice(mem, func(i, j int) bool {
		// Sort by ID descending (newest first)
		idi := float64(0)
		idj := float64(0)
		if v, ok := mem[i]["id"].(float64); ok {
			idi = v
		}
		if v, ok := mem[j]["id"].(float64); ok {
			idj = v
		}
		return idi > idj
	})

	shown := 0
	for _, evt := range mem {
		if shown >= 5 {
			break
		}
		etype := ""
		if t, ok := evt["type"].(string); ok {
			etype = t
		}
		content := ""
		if c, ok := evt["content"].(string); ok {
			content = c
		}
		if etype == "thinking" || etype == "system" {
			continue
		} // skip noise
		var prefix string
		switch etype {
		case "tool_call":
			prefix = "  🔧"
		case "tool_result":
			prefix = "  📊"
		case "text_block":
			prefix = "  💬"
		default:
			prefix = "   "
		}
		fmt.Printf("%s [%s] %s\n", prefix, etype, truncate(content, 80))
		shown++
	}
	fmt.Println("   └─────────────────────────────────────────")
}

// ============================================================================
// HTTP helpers
// ============================================================================

type apiResp struct {
	Status int
	Body   string
}

func api(t *testing.T, url, key, method, path, body string) apiResp {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, _ := http.NewRequest(method, url+path, r)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return apiResp{resp.StatusCode, string(b)}
}

func waitForHealth(url string, timeout time.Duration) bool {
	deadline := time.After(timeout)
	for {
		select {
		case <-deadline:
			return false
		default:
			resp, err := http.Get(url + "/api/v1/health")
			if err == nil && resp.StatusCode == 200 {
				_ = resp.Body.Close()
				return true
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func findProjectRoot() (string, error) {
	dir, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found")
		}
		dir = parent
	}
}
