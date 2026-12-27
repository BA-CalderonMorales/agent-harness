package loop

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
)

func TestLoopQueryStreamsStructuredToolFailureBeforeTerminalReason(t *testing.T) {
	client := &lifecycleScriptedClient{
		streams: [][]types.LLMEvent{
			{
				types.LLMMessageStart{ID: "assistant-tool"},
				types.LLMToolUseDelta{ID: "tool-failing", Name: "failing", Delta: `{}`},
				types.LLMMessageStop{StopReason: "tool_use", Model: "test-model"},
			},
			{
				types.LLMMessageStart{ID: "assistant-final"},
				types.LLMTextDelta{Delta: "finished after tool failure"},
				types.LLMMessageStop{StopReason: "stop", Model: "test-model"},
			},
		},
	}
	failingTool := tools.NewTool(tools.Tool{Name: "failing", Capabilities: tools.CapabilityFlags{IsConcurrencySafe: func(map[string]any) bool { return true }, InterruptBehavior: func() string { return "cancel" }}, Call: func(map[string]any, tools.Context, tools.CanUseToolFn, tools.OnProgress) (tools.ToolResult, error) {
		return tools.ToolResult{}, errors.New("deterministic failure")
	}})
	loop := NewLoop(client)
	loop.Config.AutoCompactEnabled = false
	// Keep this contract focused on the public stream's terminal visibility.
	// Structured batch failures use the same ToolResultBlock caller contract
	// without also exercising the known executor close/send race.
	loop.Config.StreamingToolExecution = false

	stream, err := loop.Query(context.Background(), QueryParams{
		SystemPrompt: "test",
		CanUseTool: func(string, map[string]any, tools.Context) (tools.PermissionDecision, error) {
			return tools.PermissionDecision{Behavior: tools.Allow}, nil
		},
		ToolUseContext: tools.Context{
			Options: tools.Options{
				MainLoopModel: "test-model",
				Tools:         []tools.Tool{failingTool},
			},
			AbortController: context.Background(),
		},
		MaxTurns: 3,
	})
	if err != nil {
		t.Fatalf("starting public query: %v", err)
	}

	var (
		failureSeen      bool
		terminalSeen     bool
		terminalCount    int
		terminalReason   string
		failurePosition  = -1
		terminalPosition = -1
		eventPosition    int
	)
	for event := range stream {
		if message, ok := event.(types.StreamMessage); ok {
			for _, content := range message.Message.Content {
				result, ok := content.(types.ToolResultBlock)
				if !ok || result.ToolUseID != "tool-failing" {
					continue
				}
				if !result.IsError || result.Content != "deterministic failure" {
					t.Fatalf("tool failure = %#v, want correlated structured failure", result)
				}
				failureSeen = true
				failurePosition = eventPosition
			}
		}
		if reason, ok := reflectedTerminalReason(event); ok {
			terminalSeen = true
			terminalCount++
			terminalReason = reason
			terminalPosition = eventPosition
		}
		eventPosition++
	}

	if !failureSeen {
		t.Error("public query stream did not expose the correlated failed-tool result")
	}
	if !terminalSeen {
		t.Fatal("public query stream closed without exposing its TerminalReason")
	}
	if terminalReason != string(TerminalReasonComplete) {
		t.Fatalf("public terminal reason = %q, want %q", terminalReason, TerminalReasonComplete)
	}
	if terminalCount != 1 {
		t.Fatalf("public terminal event count = %d, want exactly 1", terminalCount)
	}
	if failurePosition >= terminalPosition || terminalPosition != eventPosition-1 {
		t.Fatalf("failed-tool result position = %d, terminal position = %d, event count = %d; terminal must be last", failurePosition, terminalPosition, eventPosition)
	}
}

type lifecycleScriptedClient struct {
	streams [][]types.LLMEvent
	call    int
}

func (c *lifecycleScriptedClient) Stream(ctx context.Context, _ llm.Request) (<-chan types.LLMEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var events []types.LLMEvent
	if c.call < len(c.streams) {
		events = c.streams[c.call]
	}
	c.call++

	out := make(chan types.LLMEvent, len(events))
	for _, event := range events {
		out <- event
	}
	close(out)
	return out, nil
}

func reflectedTerminalReason(event types.StreamEvent) (string, bool) {
	value := reflect.ValueOf(event)
	if !value.IsValid() {
		return "", false
	}
	eventType := value.Type()
	if eventType.Kind() == reflect.Pointer {
		if value.IsNil() {
			return "", false
		}
		eventType = eventType.Elem()
		value = value.Elem()
	}
	if !strings.Contains(strings.ToLower(eventType.Name()), "terminal") {
		return "", false
	}
	if value.Kind() != reflect.Struct {
		return "", false
	}

	reason := value.FieldByName("Reason")
	if !reason.IsValid() {
		terminal := value.FieldByName("Terminal")
		if terminal.IsValid() {
			if terminal.Kind() == reflect.Pointer {
				if terminal.IsNil() {
					return "", false
				}
				terminal = terminal.Elem()
			}
			if terminal.Kind() == reflect.Struct {
				reason = terminal.FieldByName("Reason")
			}
		}
	}
	if !reason.IsValid() || reason.Kind() != reflect.String {
		return "", false
	}
	return reason.String(), true
}
