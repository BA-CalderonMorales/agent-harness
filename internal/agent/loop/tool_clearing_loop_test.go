package loop

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

func toolCallPairForLoop(id, name string, input map[string]any, result string, isError bool) []types.Message {
	return []types.Message{
		{
			UUID:      id + "-call",
			Role:      types.RoleAssistant,
			Timestamp: time.Now(),
			Content:   []types.ContentBlock{types.ToolUseBlock{ID: id, Name: name, Input: input}},
		},
		{
			UUID:      id + "-result",
			Role:      types.RoleUser,
			Timestamp: time.Now(),
			Content:   []types.ContentBlock{types.ToolResultBlock{ToolUseID: id, Content: result, IsError: isError}},
		},
	}
}

func TestCompactMessagesSkipsSummarizerWhenToolClearingFitsTarget(t *testing.T) {
	client := &compactionContractClient{
		compactionSummary: "should not be called",
		mainResponse:      "done",
	}
	loop := NewLoop(client)
	// Target is 80% of 1000 = 800 tokens (~3200 chars).
	loop.Config.BlockingTokenLimit = 1000

	big := strings.Repeat("a", 3000) // ~750 tokens each
	small := "brief result"
	var msgs []types.Message
	msgs = append(msgs, types.Message{
		UUID:    "u0",
		Role:    types.RoleUser,
		Content: []types.ContentBlock{types.TextBlock{Text: "check files"}},
	})
	msgs = append(msgs, toolCallPairForLoop("old-1", "read", map[string]any{"file_path": "a.go"}, big, false)...)
	msgs = append(msgs, toolCallPairForLoop("old-2", "grep", map[string]any{"pattern": "foo", "path": "."}, big, false)...)
	msgs = append(msgs, toolCallPairForLoop("rec-1", "read", map[string]any{"file_path": "b.go"}, small, false)...)
	msgs = append(msgs, toolCallPairForLoop("rec-2", "read", map[string]any{"file_path": "c.go"}, small, false)...)
	msgs = append(msgs, toolCallPairForLoop("rec-3", "read", map[string]any{"file_path": "d.go"}, small, false)...)

	state := edgeLoopState(msgs)
	outcome, err := loop.compactMessages(context.Background(), state, false)
	if err != nil {
		t.Fatalf("compactMessages() error = %v", err)
	}
	if !outcome.changed() || outcome.ClearedCount != 2 || outcome.RemovedCount != 0 {
		t.Fatalf("outcome = %+v, want ClearedCount=2, RemovedCount=0", outcome)
	}
	if len(client.recordedRequests()) != 0 {
		t.Fatalf("summarizer received %d requests, want 0 when clearing suffices", len(client.recordedRequests()))
	}
	if len(state.messages) != len(msgs) {
		t.Fatalf("message count changed from %d to %d; clearing must keep all messages", len(msgs), len(state.messages))
	}
	if outcome.AfterTokens >= outcome.BeforeTokens {
		t.Fatalf("tokens did not drop: before=%d after=%d", outcome.BeforeTokens, outcome.AfterTokens)
	}
}

func TestCompactMessagesFallsThroughAtomicallyWhenClearingInsufficient(t *testing.T) {
	client := &blockingCompactionClient{started: make(chan struct{})}
	loop := NewLoop(client)
	loop.Config.BlockingTokenLimit = 200

	big := strings.Repeat("z", 2000)
	var msgs []types.Message
	msgs = append(msgs, toolCallPairForLoop("old-1", "read", map[string]any{"file_path": "a.go"}, big, false)...)
	// Keep 3 recent reads that still exceed the tiny 200-token window.
	msgs = append(msgs, toolCallPairForLoop("rec-1", "read", map[string]any{"file_path": "b.go"}, big, false)...)
	msgs = append(msgs, toolCallPairForLoop("rec-2", "read", map[string]any{"file_path": "c.go"}, big, false)...)
	msgs = append(msgs, toolCallPairForLoop("rec-3", "read", map[string]any{"file_path": "d.go"}, big, false)...)

	state := edgeLoopState(msgs)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := loop.compactMessages(ctx, state, false)
	if err == nil {
		t.Fatal("compactMessages() succeeded with canceled context, want error")
	}
	// On failure, state.messages must remain untouched (original big payload preserved).
	gotOld := state.messages[1].Content[0].(types.ToolResultBlock).Content
	if gotOld != big {
		t.Fatal("failed compaction left partially cleared state in state.messages")
	}
}
