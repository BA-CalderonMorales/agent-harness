package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

func toolCallPair(id, name string, input map[string]any, result string, isError bool) []types.Message {
	return []types.Message{
		{
			UUID:    "call-" + id,
			Role:    types.RoleAssistant,
			Content: []types.ContentBlock{types.ToolUseBlock{ID: id, Name: name, Input: input}},
		},
		{
			UUID:    "res-" + id,
			Role:    types.RoleUser,
			Content: []types.ContentBlock{types.ToolResultBlock{ToolUseID: id, Content: result, IsError: isError}},
		},
	}
}

func TestClearStaleToolResultsDropsOldReadPayloadsAndKeepsRecentTail(t *testing.T) {
	big := strings.Repeat("line of source code\n", 80) // 1600 chars
	var msgs []types.Message
	msgs = append(msgs, types.Message{
		UUID:    "u0",
		Role:    types.RoleUser,
		Content: []types.ContentBlock{types.TextBlock{Text: "audit the loop"}},
	})
	msgs = append(msgs, toolCallPair("t1", "read", map[string]any{"file_path": "internal/agent/loop.go"}, big, false)...)
	msgs = append(msgs, toolCallPair("t2", "grep", map[string]any{"pattern": "compact", "path": "internal/agent"}, big, false)...)
	msgs = append(msgs, toolCallPair("t3", "bash", map[string]any{"command": "go test ./..."}, big, false)...)
	msgs = append(msgs, toolCallPair("t4", "read", map[string]any{"file_path": "internal/agent/missing.go"}, big, true)...)
	msgs = append(msgs, toolCallPair("t5", "read", map[string]any{"file_path": "tiny.go"}, "short", false)...)
	// Last 3 tool results (t6, t7, t8) must stay untouched.
	msgs = append(msgs, toolCallPair("t6", "read", map[string]any{"file_path": "recent1.go"}, big, false)...)
	msgs = append(msgs, toolCallPair("t7", "glob", map[string]any{"pattern": "*.go", "path": "internal"}, big, false)...)
	msgs = append(msgs, toolCallPair("t8", "ls", map[string]any{"path": "internal/agent"}, big, false)...)

	cleared, n, _ := clearStaleToolResults(msgs, 3)
	if n != 2 {
		t.Fatalf("cleared count = %d, want 2 (only t1 read and t2 grep)", n)
	}

	// Original slice must not be mutated.
	origT1 := msgs[2].Content[0].(types.ToolResultBlock)
	if origT1.Content != big {
		t.Fatal("clearStaleToolResults mutated original message slice")
	}

	// t1 and t2 must be replaced with compact placeholders naming the tool and target.
	gotT1 := cleared[2].Content[0].(types.ToolResultBlock)
	if !strings.HasPrefix(gotT1.Content, clearedResultPrefix) || !strings.Contains(gotT1.Content, "internal/agent/loop.go") {
		t.Fatalf("t1 placeholder = %q, want cleared read placeholder with file path", gotT1.Content)
	}
	gotT2 := cleared[4].Content[0].(types.ToolResultBlock)
	if !strings.HasPrefix(gotT2.Content, clearedResultPrefix) || !strings.Contains(gotT2.Content, `pattern="compact"`) {
		t.Fatalf("t2 placeholder = %q, want cleared grep placeholder with pattern", gotT2.Content)
	}

	// Non-refetchable bash (t3), error read (t4), tiny read (t5), and recent tail (t6..t8) stay intact.
	if got := cleared[6].Content[0].(types.ToolResultBlock).Content; got != big {
		t.Fatal("non-refetchable bash result was unexpectedly cleared")
	}
	if got := cleared[8].Content[0].(types.ToolResultBlock).Content; got != big {
		t.Fatal("error tool result was unexpectedly cleared")
	}
	if got := cleared[10].Content[0].(types.ToolResultBlock).Content; got != "short" {
		t.Fatal("tiny tool result was unexpectedly cleared")
	}
	for _, idx := range []int{12, 14, 16} {
		if got := cleared[idx].Content[0].(types.ToolResultBlock).Content; got != big {
			t.Fatalf("recent tail result at msg %d was unexpectedly cleared", idx)
		}
	}

	// Second pass must be a no-op (idempotent).
	_, n2, _ := clearStaleToolResults(cleared, 3)
	if n2 != 0 {
		t.Fatalf("second clearStaleToolResults pass cleared %d, want 0", n2)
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
	msgs = append(msgs, toolCallPair("old-1", "read", map[string]any{"file_path": "a.go"}, big, false)...)
	msgs = append(msgs, toolCallPair("old-2", "grep", map[string]any{"pattern": "foo", "path": "."}, big, false)...)
	msgs = append(msgs, toolCallPair("rec-1", "read", map[string]any{"file_path": "b.go"}, small, false)...)
	msgs = append(msgs, toolCallPair("rec-2", "read", map[string]any{"file_path": "c.go"}, small, false)...)
	msgs = append(msgs, toolCallPair("rec-3", "read", map[string]any{"file_path": "d.go"}, small, false)...)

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
	msgs = append(msgs, toolCallPair("old-1", "read", map[string]any{"file_path": "a.go"}, big, false)...)
	// Keep 3 recent reads that still exceed the tiny 200-token window.
	msgs = append(msgs, toolCallPair("rec-1", "read", map[string]any{"file_path": "b.go"}, big, false)...)
	msgs = append(msgs, toolCallPair("rec-2", "read", map[string]any{"file_path": "c.go"}, big, false)...)
	msgs = append(msgs, toolCallPair("rec-3", "read", map[string]any{"file_path": "d.go"}, big, false)...)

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

func TestDropClearedToolSignaturesOnlyResetsActuallyCleared(t *testing.T) {
	readSig := `read|{"file_path":"a.go"}`
	listSig := `list_directory|{"path":"."}`
	executed := map[string]int{
		readSig:                        1,
		listSig:                        2,
		`search_files|{"pattern":"*"}`: 1,
		`bash|{"command":"go test"}`:   3,
		`edit|{"file_path":"a.go"}`:    1,
		`read|{"file_path":"other"}`:   1,
	}
	// Only readSig was actually cleared; list_directory + search_files + read(other) stay.
	out := dropClearedToolSignatures(executed, []string{readSig})
	if _, ok := out[readSig]; ok {
		t.Fatalf("cleared read sig not reset: %+v", out)
	}
	if out[listSig] != 2 {
		t.Fatalf("uncleared list_directory was reset: %+v", out)
	}
	if out[`search_files|{"pattern":"*"}`] != 1 {
		t.Fatalf("uncleared search_files was reset: %+v", out)
	}
	if out[`read|{"file_path":"other"}`] != 1 {
		t.Fatalf("uncleared read was reset: %+v", out)
	}
	if out[`bash|{"command":"go test"}`] != 3 {
		t.Fatalf("bash count lost: %+v", out)
	}
	// No cleared sigs -> identity.
	if got := dropClearedToolSignatures(executed, nil); len(got) != len(executed) {
		t.Fatalf("nil clearedSigs changed map size: %d", len(got))
	}
}

func TestClearStaleToolResultsSupportsListDirectoryAndSearchFilesAliases(t *testing.T) {
	big := strings.Repeat("entry\n", 100)
	var msgs []types.Message
	msgs = append(msgs, types.Message{UUID: "u", Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: "list"}}})
	msgs = append(msgs, toolCallPair("a1", "list_directory", map[string]any{"path": "."}, big, false)...)
	msgs = append(msgs, toolCallPair("a2", "search_files", map[string]any{"pattern": "*.go", "path": "."}, big, false)...)
	// 3 recent reads to satisfy keepRecent=3 tail.
	msgs = append(msgs, toolCallPair("r1", "read", map[string]any{"file_path": "x.go"}, big, false)...)
	msgs = append(msgs, toolCallPair("r2", "read", map[string]any{"file_path": "y.go"}, big, false)...)
	msgs = append(msgs, toolCallPair("r3", "read", map[string]any{"file_path": "z.go"}, big, false)...)

	cleared, n, _ := clearStaleToolResults(msgs, 3)
	if n != 2 {
		t.Fatalf("cleared %d, want 2 (list_directory + search_files aliases)", n)
	}
	// First pair = msgs[1], msgs[2]; list_directory result at msg idx 2.
	got := cleared[2].Content[0].(types.ToolResultBlock).Content
	if !strings.HasPrefix(got, clearedResultPrefix) {
		t.Fatalf("list_directory result not cleared: %q", got)
	}
}
