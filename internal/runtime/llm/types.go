package llm

import (
	"context"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
)

// Client abstracts the language model provider.
type Client interface {
	// Stream sends a request and yields response events.
	Stream(ctx context.Context, req Request) (<-chan types.LLMEvent, error)
}

// Request is the payload sent to the LLM.
type Request struct {
	Messages     []types.Message
	SystemPrompt string
	Tools        []tools.Tool
	Model        string
	MaxTokens    int
	Temperature  float64
	// TemperatureSet distinguishes an explicit 0.0 (deterministic)
	// from "caller left it unset". Zero is a legal sampling choice and
	// providers must receive it when the user selected it.
	TemperatureSet bool
	// ReasoningEffort controls the provider's reasoning effort
	// (low, medium, high, or "" to leave unset). Each provider expresses
	// it in its own documented vocabulary (see applyReasoningParams).
	ReasoningEffort string
}
