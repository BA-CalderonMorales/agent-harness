package agent

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

// toolBatchClient serves one assistant message per request: the first
// request yields batchSize tool calls, the follow-up yields a text reply.
type toolBatchClient struct {
	llm.Client
	first     bool
	batchSize int
	calls     int
}

func (c *toolBatchClient) Stream(ctx context.Context, req llm.Request) (<-chan types.LLMEvent, error) {
	first := c.first
	c.first = false // synchronous: no goroutine race on the flag
	c.calls++
	out := make(chan types.LLMEvent, 16)
	go func() {
		defer close(out)
		if first {
			out <- types.LLMMessageStart{ID: "m1"}
			for i := 0; i < c.batchSize; i++ {
				out <- types.LLMToolUseDelta{ID: fmt.Sprintf("t%d", i), Name: "echo", Delta: fmt.Sprintf(`{"text":"%d"}`, i)}
			}
			out <- types.LLMMessageStop{StopReason: "tool_calls"}
			return
		}
		out <- types.LLMMessageStart{ID: "m2"}
		out <- types.LLMTextDelta{Delta: "done"}
		out <- types.LLMMessageStop{StopReason: "stop"}
	}()
	return out, nil
}

func TestQueryCompletesAcceptedWorkBeyondFourToolCalls(t *testing.T) {
	client := &toolBatchClient{first: true, batchSize: 5}
	loop := NewLoop(client)
	loop.Config.MaxToolCalls = 5
	loop.Config.MaxIdenticalToolUses = 1000
	var executedTools atomic.Int32

	params := QueryParams{
		Messages: []types.Message{{Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: "go"}}}},
		CanUseTool: func(name string, input map[string]any, ctx tools.Context) (tools.PermissionDecision, error) {
			return tools.PermissionDecision{Behavior: tools.Allow}, nil
		},
		ToolUseContext: tools.Context{
			Options:         tools.Options{Tools: []tools.Tool{echoToolWithCounter(&executedTools)}},
			AbortController: context.Background(),
		},
	}

	stream, err := loop.Query(context.Background(), params)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	for ev := range stream {
		if terminal, ok := ev.(types.StreamTerminal); ok && terminal.Reason != string(TerminalReasonComplete) {
			t.Fatalf("terminal reason = %q, want complete", terminal.Reason)
		}
	}
	if client.calls != 2 {
		t.Fatalf("provider calls = %d, want initial tool request plus completion", client.calls)
	}
	if got := executedTools.Load(); got != 5 {
		t.Fatalf("executed tool calls = %d, want 5", got)
	}
}

func TestQueryParamsMaxToolCallsOverridesLoopDefault(t *testing.T) {
	client := &toolBatchClient{first: true, batchSize: 4}
	loop := NewLoop(client)
	loop.Config.MaxToolCalls = 2 // the default ceiling would stop at 2

	params := QueryParams{
		Messages: []types.Message{{Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: "go"}}}},
		CanUseTool: func(name string, input map[string]any, ctx tools.Context) (tools.PermissionDecision, error) {
			return tools.PermissionDecision{Behavior: tools.Allow}, nil
		},
		ToolUseContext: tools.Context{
			Options:         tools.Options{Tools: []tools.Tool{echoTool()}},
			AbortController: context.Background(),
		},
		MaxToolCalls: 4, // the session /limit knob
	}

	stream, err := loop.Query(context.Background(), params)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	sawLimit := false
	for ev := range stream {
		if sm, ok := ev.(types.StreamMessage); ok && sm.Message.Role == types.RoleSystem {
			if containsText(sm.Message, "Tool call limit reached") {
				sawLimit = true
			}
		}
	}
	if sawLimit {
		t.Fatal("session override 4 must not trip the default ceiling of 2")
	}
}

func echoTool() tools.Tool {
	return echoToolWithCounter(nil)
}

func echoToolWithCounter(executed *atomic.Int32) tools.Tool {
	return tools.Tool{
		Name:        "echo",
		Description: "echo",
		InputSchema: func() map[string]any {
			return map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}}
		},
		ValidateInput: func(input map[string]any, ctx tools.Context) tools.ValidationResult {
			return tools.ValidationResult{Valid: true}
		},
		Call: func(input map[string]any, ctx tools.Context, canUse tools.CanUseToolFn, onProgress tools.OnProgress) (tools.ToolResult, error) {
			if executed != nil {
				executed.Add(1)
			}
			return tools.ToolResult{Data: "ok"}, nil
		},
		MapResult: func(data any, toolUseID string) types.ToolResultBlock {
			return types.ToolResultBlock{ToolUseID: toolUseID, Content: fmt.Sprintf("%v", data)}
		},
		Capabilities: tools.CapabilityFlags{IsReadOnly: func(map[string]any) bool { return true }},
	}
}

func containsText(m types.Message, substr string) bool {
	for _, b := range m.Content {
		if tb, ok := b.(types.TextBlock); ok && strings.Contains(tb.Text, substr) {
			return true
		}
	}
	return false
}

// TestQueryLimitSuggestionMath pins the limit-reached suggestion (goal
// 0.3.29 Task 5): the suggested bump is five times the current limit,
// clamped to maxToolLimit — the old ×2 suggestion (15→30) still ground
// the session into "keep saying continue".
func TestQueryLimitSuggestionMath(t *testing.T) {
	client := &toolBatchClient{first: true, batchSize: 5}
	loop := NewLoop(client)
	loop.Config.MaxToolCalls = 4
	loop.Config.MaxIdenticalToolUses = 1000 // keep the convergence guard out of the way

	params := QueryParams{
		Messages: []types.Message{{Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: "go"}}}},
		CanUseTool: func(name string, input map[string]any, ctx tools.Context) (tools.PermissionDecision, error) {
			return tools.PermissionDecision{Behavior: tools.Allow}, nil
		},
		ToolUseContext: tools.Context{
			Options:         tools.Options{Tools: []tools.Tool{echoTool()}},
			AbortController: context.Background(),
		},
	}

	stream, err := loop.Query(context.Background(), params)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	var suggestion string
	for ev := range stream {
		if sm, ok := ev.(types.StreamMessage); ok && sm.Message.Role == types.RoleSystem {
			if containsText(sm.Message, "/limit") {
				for _, b := range sm.Message.Content {
					if tb, ok := b.(types.TextBlock); ok {
						suggestion = tb.Text
					}
				}
			}
		}
	}
	if suggestion == "" {
		t.Fatal("no limit-reached suggestion emitted")
	}
	// 4 * 5 = 20, under the ceiling: the suggestion must be the ×5 bump.
	if !strings.Contains(suggestion, "/limit 20") {
		t.Fatalf("suggestion = %q, want /limit 20 (4×5, clamped to ceiling)", suggestion)
	}
}
