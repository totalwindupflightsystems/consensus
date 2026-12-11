package harness

import (
	"strings"
	"testing"
)

// A fresh user instruction must not be followed by a replay of an earlier
// tool result: that transcript tells the model the old call answers the new
// instruction. Continuations without a new instruction still end in the result.
func TestSCN037NewInstructionFollowsPriorToolReplay(t *testing.T) {
	h := &Harness{}
	ic := &IterationContext{Goal: "work", PendingUserMessages: []PendingUserMessage{{Content: "edit target"}}}
	buffer := &StagingBuffer{}
	cfg := DefaultPlanningConfig()
	history := []Message{{Role: "user", Content: "read seed"}, {Role: "assistant", Content: "read complete"}}
	tools := []Message{{Role: "assistant", Content: "read call"}, {Role: "user", Content: "old read result"}}
	messages := h.buildPlanningMessages(ic, buffer, 1, cfg, "context", history, tools)
	if got := messages[len(messages)-1].Content; got != "edit target" {
		t.Fatalf("last message = %q, want latest instruction after old tool replay", got)
	}
	var transcript strings.Builder
	for _, m := range messages {
		transcript.WriteString(m.Content + "\n")
	}
	if !strings.Contains(transcript.String(), "old read result") || !strings.Contains(transcript.String(), "read complete") {
		t.Fatal("prior context lost")
	}
	ic.PendingUserMessages = nil
	messages = h.buildPlanningMessages(ic, buffer, 1, cfg, "context", history, tools)
	if got := messages[len(messages)-1].Content; got != "old read result" {
		t.Fatalf("continuation last message = %q, want tool result", got)
	}
}
