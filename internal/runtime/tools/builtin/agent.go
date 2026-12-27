package builtin

import (
	"fmt"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
)

// AgentTool spawns a sub-agent with its own message context.
var AgentTool = tools.NewTool(tools.Tool{
	Name:        "agent",
	Description: "Spawn a sub-agent to work on a specific task with clean context.",
	InputSchema: func() map[string]any {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"prompt": map[string]any{
					"type":        "string",
					"description": "The task to delegate to the sub-agent",
				},
				"agent_type": map[string]any{
					"type": "string",
					"description": "Optional sub-agent to delegate to, by name (e.g. 'reviewer', " +
						"'tester'). The installed sub-agents are listed in the system prompt; " +
						"omit it for a generic worker.",
				},
			},
			"required": []string{"prompt"},
		}
	},
	Capabilities: tools.CapabilityFlags{
		IsEnabled:         func() bool { return true },
		IsConcurrencySafe: func(map[string]any) bool { return true },
		IsReadOnly:        func(map[string]any) bool { return false },
	},
	ValidateInput: func(input map[string]any, ctx tools.Context) tools.ValidationResult {
		if getString(input, "prompt") == "" {
			return tools.ValidationResult{Valid: false, Message: "prompt is required"}
		}
		// Prevent infinite recursion
		if ctx.QueryTracking.Depth >= 5 {
			return tools.ValidationResult{Valid: false, Message: "agent recursion limit reached"}
		}
		return tools.ValidationResult{Valid: true}
	},
	CheckPermissions: func(input map[string]any, ctx tools.Context) tools.PermissionDecision {
		return tools.PermissionDecision{Behavior: tools.Allow, UpdatedInput: input}
	},
	Call: func(input map[string]any, ctx tools.Context, canUse tools.CanUseToolFn, onProgress tools.OnProgress) (tools.ToolResult, error) {
		prompt := getString(input, "prompt")
		// An empty agent_type means the generic worker. A named one
		// selects an installed sub-agent definition.
		agentType := getString(input, "agent_type")
		displayType := agentType
		if displayType == "" {
			displayType = "default"
		}

		// If SubAgentQuery is wired, use it for real execution
		if ctx.SubAgentQuery != nil {
			result, err := ctx.SubAgentQuery(prompt, agentType)
			if err != nil {
				return tools.ToolResult{}, fmt.Errorf("sub-agent failed: %w", err)
			}
			return tools.ToolResult{Data: fmt.Sprintf("[Sub-agent %s]\n%s", displayType, result)}, nil
		}

		return tools.ToolResult{}, fmt.Errorf("sub-agent unavailable: delegated execution is not configured")
	},
	MapResult: func(result any, toolUseID string) types.ToolResultBlock {
		return types.ToolResultBlock{ToolUseID: toolUseID, Content: result.(string)}
	},
	UserFacingName: func(map[string]any) string { return "agent" },
	GetActivityDescription: func(input map[string]any) string {
		if t, ok := input["agent_type"].(string); ok && t != "" {
			return "Spawning " + t + " agent"
		}
		return "Spawning sub-agent"
	},
})
