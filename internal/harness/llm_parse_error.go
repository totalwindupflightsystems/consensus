// Package harness: provider-shape LLM parse failure classification
// (SCN-CONSENSUS-030).
//
// A provider that occasionally returns empty or non-JSON content produces an
// AgentOutput parse failure. That is a shape problem with the model's reply,
// not a provider/infrastructure failure (bad API key, rate limit, outage), so
// the consecutive-errors circuit breaker must NOT count it toward its trip
// threshold — a soak session must survive transient provider shape noise
// without being paused. The failure is still observable: the harness writes
// the usual audit entry / slog warning before skipping the breaker increment.
//
// axiom:trace task=SCN-CONSENSUS-030 impl=internal/harness/llm_parse_error.go
package harness

import (
	"errors"
	"fmt"
)

// ProviderShapeError marks a provider-shape failure: the provider returned
// content that is not valid AgentOutput JSON (empty or non-JSON). The LLM
// client surfaces wrap their AgentOutput decode errors in this type so the
// harness can distinguish them from genuine failures (HTTP errors, timeouts,
// context limits), which the consecutive-errors breaker still counts.
type ProviderShapeError struct {
	// Source names the client surface that produced the error
	// (e.g. "openai", "anthropic", "responses").
	Source string
	// Raw is the truncated raw content that failed to parse (diagnostics).
	Raw string
	// Err is the underlying JSON decode error.
	Err error
}

func (e *ProviderShapeError) Error() string {
	return fmt.Sprintf("llm: %s parse AgentOutput JSON: %v\nRaw content: %s", e.Source, e.Err, e.Raw)
}

// Unwrap exposes the underlying JSON decode error.
func (e *ProviderShapeError) Unwrap() error { return e.Err }

// IsProviderShapeParse reports whether err (or any error in its chain) is a
// provider-shape AgentOutput parse failure.
func IsProviderShapeParse(err error) bool {
	var pse *ProviderShapeError
	return errors.As(err, &pse)
}
