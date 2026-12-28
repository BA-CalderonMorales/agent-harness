package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// These tests pin the expanded tool record: the command or target shows
// once, input JSON appears only when it adds fields beyond that target,
// and the last lines of the result output are readable inline.

func TestExpandedShellRecordShowsCommandAndOutputOnce(t *testing.T) {
	m := NewChatModel()
	m.resize(120, 40)
	model, _ := m.Update(AgentStartMsg{Timestamp: time.Now()})
	m = model.(ChatModel)
	model, _ = m.Update(AgentToolStartMsg{
		ToolID: "t1", ToolName: "bash", DisplayName: "Shell",
		Input: map[string]any{"command": "go test ./..."},
	})
	m = model.(ChatModel)
	model, _ = m.Update(AgentToolDoneMsg{
		ToolID: "t1", Success: true, Output: "ok  example.com/pkg 0.4s\n",
	})
	m = model.(ChatModel)

	var tool ChatMessage
	for _, msg := range m.messages {
		if msg.ID == "t1" && msg.IsTool {
			tool = msg
		}
	}
	if tool.ToolOutput != "ok  example.com/pkg 0.4s" {
		t.Fatalf("ToolOutput = %q, want the sanitized result tail", tool.ToolOutput)
	}
	record := ansiStrip(m.renderToolExpansion(tool))
	if n := strings.Count(record, "go test ./..."); n != 1 {
		t.Fatalf("expanded record showed the command %d times, want 1:\n%s", n, record)
	}
	if strings.Contains(record, `"command"`) {
		t.Fatalf("expanded record repeated the command as raw JSON:\n%s", record)
	}
	for _, want := range []string{"┌─ Shell", "$ go test ./...", "output:", "ok  example.com/pkg 0.4s", "esc to close"} {
		if !strings.Contains(record, want) {
			t.Fatalf("expanded record missing %q:\n%s", want, record)
		}
	}
}

func TestExpandedRecordKeepsInputBeyondDetail(t *testing.T) {
	m := NewChatModel()
	msg := ChatMessage{
		ID: "e1", Role: "tool", ToolName: "edit", ToolDisplayName: "Update",
		ToolStatus: ToolStatusSuccess, ToolDetail: "Update main.go",
		ToolInputJSON: `{"path":"main.go","old_string":"a","new_string":"b"}`,
	}
	record := ansiStrip(m.renderToolExpansion(msg))
	if n := strings.Count(record, "Update main.go"); n != 1 {
		t.Fatalf("expanded record showed the target %d times, want 1:\n%s", n, record)
	}
	for _, want := range []string{`"old_string": "a"`, `"new_string": "b"`, `"path": "main.go"`} {
		if !strings.Contains(record, want) {
			t.Fatalf("expanded record dropped input field %q:\n%s", want, record)
		}
	}
}

func TestExpandedRecordOutputShowsLastLines(t *testing.T) {
	var out strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&out, "line %02d\n", i)
	}
	msg := ChatMessage{
		ID: "t1", Role: "tool", ToolName: "bash", ToolDisplayName: "Shell",
		ToolStatus: ToolStatusSuccess, ToolDetail: "run tests",
		ToolOutput: toolOutputTail(out.String()),
	}
	record := ansiStrip(renderToolOutputBlock(msg))
	if !strings.Contains(record, "output:") || !strings.Contains(record, "…") {
		t.Fatalf("output block missing its label or cut marker:\n%s", record)
	}
	if !strings.Contains(record, "line 19") || !strings.Contains(record, "line 12") {
		t.Fatalf("output block missing the tail lines:\n%s", record)
	}
	if strings.Contains(record, "line 11") || strings.Contains(record, "line 00") {
		t.Fatalf("output block kept lines before the tail window:\n%s", record)
	}
}

func TestExpandedRecordHidesEmptyOutput(t *testing.T) {
	msg := ChatMessage{ToolName: "bash", ToolOutput: toolOutputTail("   \n")}
	if block := renderToolOutputBlock(msg); block != "" {
		t.Fatalf("empty output rendered a block: %q", block)
	}
}

func TestToolOutputTailIsBoundedAndSanitized(t *testing.T) {
	big := strings.Repeat("0123456789abcdef\n", 600) + "final line"
	tail := toolOutputTail(big)
	if len(tail) > toolOutputMaxBytes {
		t.Fatalf("tail is %d bytes, want at most %d", len(tail), toolOutputMaxBytes)
	}
	if !strings.HasSuffix(tail, "final line") {
		t.Fatalf("tail lost the end of the output: %q", tail[len(tail)-40:])
	}
	if strings.HasPrefix(tail, "\n") {
		t.Fatalf("tail starts with a blank line: %q", tail[:20])
	}
	first := strings.SplitN(tail, "\n", 2)[0]
	if first != "0123456789abcdef" {
		t.Fatalf("tail starts mid-line: %q", first)
	}
	sanitized := toolOutputTail("\x1b]52;c;cGF5bG9hZA==\x07done")
	if strings.Contains(sanitized, "\x1b") || !strings.HasSuffix(sanitized, "done") {
		t.Fatalf("tail kept a terminal escape: %q", sanitized)
	}
}
