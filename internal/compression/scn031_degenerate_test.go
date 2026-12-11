// Package compression: SCN-CONSENSUS-031 regression tests.
//
// Live failure (s9 run 3, port 18462, 2026-12-06): the summarizer LLM
// (z-ai/glm-5.3-flashx via commandcode) answered the degenerate fallback
// "No content was provided to compress. Please supply the text you'd like
// distilled into an abstract." even though the worker delivered non-empty
// staged content, and the worker accepted it as a valid summary_text — the
// scenario's non-empty assertion passed and a compressed record shipped with
// a useless summary.
//
// These tests pin three invariants:
//  1. a degenerate fallback reply is NEVER stored as summary_text for
//     non-empty staged content (the worker retries once, then fails the
//     queue item loudly);
//  2. empty staged content never reaches the summarizer at any tier;
//  3. the summarizer call shape frames the staged content explicitly in the
//     user turn, so content cannot be mistaken for an absent input.
package compression

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wojons/consensus/internal/db"
)

// degenerateFallback is the byte-exact reply observed live in the s9 compaction
// run (memory_events id=2 summary_text, evidence scn-006-20261206T201218Z).
const degenerateFallback = "No content was provided to compress. Please supply the text you'd like distilled into an abstract."

// stagedPayload is the known non-empty staged memory-event content the tests
// drive the pipeline with.
const stagedPayload = "The agent used bash to write SCN-S9-OK to s9.txt and reported DONE; session reached idle."

// execCall records one mockDB Exec invocation (query + args) so tests can
// assert exactly what the worker tried to write.
type execCall struct {
	query string
	args  []any
}

// scriptedSummarizer answers from a scripted reply list, popping one reply per
// call and repeating the last one; it records every call's content argument.
type scriptedSummarizer struct {
	replies  []string
	calls    int
	contents []string
}

func (s *scriptedSummarizer) Summarize(ctx context.Context, systemPrompt, content, modelID string) (string, error) {
	s.calls++
	s.contents = append(s.contents, content)
	r := s.replies[0]
	if len(s.replies) > 1 {
		s.replies = s.replies[1:]
	}
	return r, nil
}

func newWorkerForTest(mock *mockDB, sum *scriptedSummarizer) *Worker {
	cfg := DefaultWorkerConfig()
	cfg.CosineThreshold = 0.0 // accept every (genuine) summary deterministically
	return NewWorker(mock, &mockEmbedClient{}, sum, cfg)
}

func queueItemForTest() *QueueItem {
	return &QueueItem{ID: 1, EventID: 100, CurrentTier: 1, Attempts: 0, MaxAttempts: 3}
}

// ============================================================================
// 1. Degenerate detector
// ============================================================================

func TestIsDegenerateSummary(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"live fallback byte-exact", degenerateFallback, true},
		{"fallback lowercased", strings.ToLower(degenerateFallback), true},
		{"short variant", "no content was provided to compress", true},
		{"supply-the-text variant", "Please provide the text you want summarized.", true},
		{"genuine summary", "Wrote SCN-S9-OK to s9.txt. Session reached idle with the work file verified.", false},
		{"genuine summary mentioning content word", "Summary of: Test content that will be compressed.", false},
		{"empty string", "", false},
		{"whitespace", "   \n\t", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsDegenerateSummary(tc.in); got != tc.want {
				t.Errorf("IsDegenerateSummary(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

// ============================================================================
// 2. FAILIF arm: fallback must never be stored as summary_text
// ============================================================================

func TestWorkerProcessOne_DegenerateReplyNeverStored(t *testing.T) {
	var execs []execCall
	mock := &mockDB{
		backend: db.BackendSQLite,
		queryFn: func(ctx context.Context, query string, args ...any) ([]db.Row, error) {
			if strings.Contains(query, "model_registry") {
				return []db.Row{{"model_id": "test-model"}}, nil
			}
			return nil, nil
		},
		queryRowFn: func(ctx context.Context, query string, args ...any) (db.Row, error) {
			return db.Row{
				"id":         int64(100),
				"content":    stagedPayload,
				"session_id": "session-scn031",
			}, nil
		},
		execFn: func(ctx context.Context, query string, args ...any) error {
			execs = append(execs, execCall{query: query, args: args})
			return nil
		},
	}

	sum := &scriptedSummarizer{replies: []string{degenerateFallback}}
	w := newWorkerForTest(mock, sum)
	item := queueItemForTest()

	err := w.processOne(context.Background(), item)
	if err == nil {
		t.Fatal("processOne accepted a degenerate fallback reply without error; want a loud failure")
	}
	if !strings.Contains(err.Error(), "degenerate") {
		t.Errorf("error does not name the degenerate reply: %v", err)
	}
	if sum.calls != 2 {
		t.Errorf("summarizer calls = %d, want 2 (initial + one retry)", sum.calls)
	}
	for _, ec := range execs {
		if strings.Contains(ec.query, "summary_text") {
			t.Errorf("summary_text was written despite the degenerate reply: %s", ec.query)
		}
		for _, a := range ec.args {
			if s, ok := a.(string); ok && IsDegenerateSummary(s) {
				t.Errorf("degenerate fallback reached the write path as an arg: %q", s)
			}
		}
	}
	// Every summarizer call must have carried the non-empty staged payload —
	// the fallback is the model's fault, not a lost-content bug.
	for _, c := range sum.contents {
		if c != stagedPayload {
			t.Errorf("summarizer received %q, want the staged payload %q", c, stagedPayload)
		}
	}
}

// ============================================================================
// 3. Retry recovers: fallback then a genuine summary IS stored
// ============================================================================

func TestWorkerProcessOne_DegenerateReplyRetriesOnceAndStoresGenuineSummary(t *testing.T) {
	const genuine = "Wrote SCN-S9-OK to s9.txt. Session reached idle with the work file verified."
	var execs []execCall
	mock := &mockDB{
		backend: db.BackendSQLite,
		queryFn: func(ctx context.Context, query string, args ...any) ([]db.Row, error) {
			if strings.Contains(query, "model_registry") {
				return []db.Row{{"model_id": "test-model"}}, nil
			}
			return nil, nil
		},
		queryRowFn: func(ctx context.Context, query string, args ...any) (db.Row, error) {
			if strings.Contains(query, "SELECT summary_text") {
				return db.Row{"summary_text": genuine}, nil
			}
			return db.Row{
				"id":         int64(100),
				"content":    stagedPayload,
				"session_id": "session-scn031",
			}, nil
		},
		execFn: func(ctx context.Context, query string, args ...any) error {
			execs = append(execs, execCall{query: query, args: args})
			return nil
		},
	}

	sum := &scriptedSummarizer{replies: []string{degenerateFallback, genuine}}
	w := newWorkerForTest(mock, sum)
	item := queueItemForTest()

	if err := w.processOne(context.Background(), item); err != nil {
		t.Fatalf("processOne with fallback-then-genuine replies failed: %v", err)
	}
	if sum.calls != 2 {
		t.Errorf("summarizer calls = %d, want 2", sum.calls)
	}

	found := false
	for _, ec := range execs {
		if strings.Contains(ec.query, "UPDATE memory_events SET summary_text") {
			found = true
			if len(ec.args) < 1 {
				t.Fatal("summary_text update carried no args")
			}
			stored, ok := ec.args[0].(string)
			if !ok {
				t.Fatalf("summary_text arg is not a string: %T", ec.args[0])
			}
			if stored != genuine {
				t.Errorf("stored summary_text = %q, want the genuine summary %q", stored, genuine)
			}
			if IsDegenerateSummary(stored) {
				t.Error("stored summary_text is degenerate")
			}
		}
	}
	if !found {
		t.Error("genuine summary was never written to summary_text")
	}
}

// ============================================================================
// 4. Empty staged content never reaches the summarizer (any tier)
// ============================================================================

func TestWorkerProcessOne_EmptyStagedContentNeverSummarized(t *testing.T) {
	for _, content := range []string{"", "   \n\t  "} {
		var execs []execCall
		mock := &mockDB{
			backend: db.BackendSQLite,
			queryFn: func(ctx context.Context, query string, args ...any) ([]db.Row, error) {
				if strings.Contains(query, "model_registry") {
					return []db.Row{{"model_id": "test-model"}}, nil
				}
				return nil, nil
			},
			queryRowFn: func(ctx context.Context, query string, args ...any) (db.Row, error) {
				return db.Row{
					"id":         int64(100),
					"content":    content,
					"session_id": "session-scn031",
				}, nil
			},
			execFn: func(ctx context.Context, query string, args ...any) error {
				execs = append(execs, execCall{query: query, args: args})
				return nil
			},
		}

		sum := &scriptedSummarizer{replies: []string{"unused"}}
		w := newWorkerForTest(mock, sum)
		item := queueItemForTest()

		err := w.processOne(context.Background(), item)
		if err == nil {
			t.Fatalf("content=%q: processOne succeeded; want an empty-content error", content)
		}
		if !strings.Contains(err.Error(), "empty content") {
			t.Errorf("content=%q: error does not name empty content: %v", content, err)
		}
		if sum.calls != 0 {
			t.Errorf("content=%q: summarizer called %d time(s) with empty staged content", content, sum.calls)
		}
		for _, ec := range execs {
			if strings.Contains(ec.query, "summary_text") {
				t.Errorf("content=%q: summary_text written despite empty content", content)
			}
		}
	}
}

// ============================================================================
// 5. Call shape: staged content framed explicitly in the user turn
// ============================================================================

func TestOpenAISummarizer_UserMessageCarriesStagedContent(t *testing.T) {
	var gotBody chatCompletionRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		resp := chatCompletionResponse{
			Choices: []chatChoice{
				{Message: chatMessage{Role: "assistant", Content: "Summary of the staged payload."}},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	const systemPrompt = "You are a memory compression agent."
	s := NewOpenAISummarizer(server.URL, "test-key")
	if _, err := s.Summarize(context.Background(), systemPrompt, stagedPayload, "test-model"); err != nil {
		t.Fatalf("Summarize failed: %v", err)
	}

	if len(gotBody.Messages) != 2 {
		t.Fatalf("messages = %d, want 2 (system + user)", len(gotBody.Messages))
	}
	if gotBody.Messages[0].Role != "system" || gotBody.Messages[0].Content != systemPrompt {
		t.Errorf("system message = %+v, want the summarizer prompt", gotBody.Messages[0])
	}
	user := gotBody.Messages[1]
	if user.Role != "user" {
		t.Errorf("second message role = %q, want user", user.Role)
	}
	if !strings.Contains(user.Content, stagedPayload) {
		t.Errorf("user message does not carry the staged payload verbatim: %q", user.Content)
	}
	if !strings.Contains(user.Content, "<content>") {
		t.Errorf("user message does not frame the payload in <content> markers: %q", user.Content)
	}
	if !strings.Contains(strings.ToLower(user.Content), "summarize") {
		t.Errorf("user message carries no explicit summarization instruction alongside the payload: %q", user.Content)
	}
}
