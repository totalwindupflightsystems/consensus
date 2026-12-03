package llm_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/wojons/consensus/internal/harness"
	"github.com/wojons/consensus/internal/llm"
)

// TestLLMClient_FastFailOnInvalidKey is the cheap deterministic companion to
// the real-LLM E2E tests (QA-CONSENSUS-19): with a deliberately invalid key the
// client must fail FAST with a 401 auth error naming the key configuration fix,
// not retry-loop or hang.
//
// QA-CONSENSUS-054: the 401 is served by a local httptest server instead of the
// public DeepSeek endpoint. The previous form needed live egress, so under the
// chaos-disconnect cut (HTTP(S)_PROXY pointed at a dead port) the dial failed
// before any HTTP status existed and the "401" assertion became unsatisfiable —
// a red that said nothing about disconnect handling. This version keeps the
// real llm.NewOpenAIClient + Call path under test while dropping the network
// dependency: it still fails if the client stops surfacing the status and the
// actionable key hint.
func TestLLMClient_FastFailOnInvalidKey(t *testing.T) {
	var sawAuthorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuthorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"Incorrect API key provided","type":"invalid_request_error","code":"invalid_api_key"}}`))
	}))
	defer server.Close()

	client := llm.NewOpenAIClient(&llm.Config{
		Provider:  "openai",
		BaseURL:   server.URL + "/v1",
		APIKey:    "test-fake-key-not-a-real-secret",
		Model:     "deepseek-chat",
		MaxTokens: 32,
	})

	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := client.Call(ctx, []harness.Message{{Role: "user", Content: "ping"}})
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected auth failure with invalid key, got nil error")
	}
	if elapsed > 30*time.Second {
		t.Errorf("invalid key should fail fast, took %s: %v", elapsed, err)
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("expected HTTP 401 in error, got: %v", err)
	}
	if !strings.Contains(err.Error(), "API key") {
		t.Errorf("expected actionable key hint in error, got: %v", err)
	}
	if sawAuthorization == "" {
		t.Error("client did not send an Authorization header to the endpoint")
	}
}
