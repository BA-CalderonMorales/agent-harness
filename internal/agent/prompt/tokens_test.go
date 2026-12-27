package prompt

import (
	"testing"

	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
)

// TestEstimatePromptTokensCountsSchemas pins the fixed-cost estimate: the
// system prompt alone is not the request. Tool names, descriptions, and
// JSON schemas ride on every call and must count against the window.
func TestEstimatePromptTokensCountsSchemas(t *testing.T) {
	tool := tools.NewTool(tools.Tool{
		Name:        "read",
		Description: "Read a file from disk.",
		InputSchema: func() map[string]any {
			return map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file_path": map[string]any{"type": "string"},
				},
			}
		},
	})

	withoutTools := EstimatePromptTokens("system", nil)
	withTools := EstimatePromptTokens("system", []tools.Tool{tool})
	if withTools <= withoutTools {
		t.Fatalf("tool schema was not counted: without=%d with=%d", withoutTools, withTools)
	}
}
