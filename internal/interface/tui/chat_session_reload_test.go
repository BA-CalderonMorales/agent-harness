package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

// These tests pin the 0.3.28 session-reload fix: after loading a saved
// session, tool rows rendered as bare carets ("▸ ✓  0.0s") because
// chatMessageFromSessionMessage set ToolName but never ToolDisplayName
// or ToolDetail — the collapse machinery merges on empty display names
// and renders nothing readable.

// TestSessionReloadToolRowHasDisplayName: a persisted bash tool call
// must round-trip to a rendered row containing the display name and the
// command detail, not a bare caret.
func TestSessionReloadToolRowHasDisplayName(t *testing.T) {
	m := NewChatModel()
	m.width = 120
	m.height = 24
	m.resize(120, 24)

	sessionMsgs := []types.Message{
		{
			UUID:      "u1",
			Role:      types.RoleUser,
			Content:   []types.ContentBlock{types.TextBlock{Text: "list the files"}},
			Timestamp: time.Now(),
		},
		{
			UUID: "t1",
			Role: types.RoleAssistant,
			Content: []types.ContentBlock{
				types.ToolUseBlock{ID: "call-1", Name: "bash", Input: map[string]any{"command": "ls -la"}},
				types.ToolResultBlock{ToolUseID: "call-1", Content: "file.txt"},
			},
			Timestamp: time.Now(),
		},
	}

	m.SetMessages(sessionMsgs)

	var toolMsg *ChatMessage
	for i := range m.messages {
		if m.messages[i].IsTool {
			toolMsg = &m.messages[i]
		}
	}
	if toolMsg == nil {
		t.Fatal("session reload produced no tool message")
	}
	if toolMsg.ToolDisplayName != "Shell" {
		t.Fatalf("ToolDisplayName = %q, want Shell", toolMsg.ToolDisplayName)
	}
	if toolMsg.ToolDetail != "ls -la" {
		t.Fatalf("ToolDetail = %q, want the command", toolMsg.ToolDetail)
	}
	if toolMsg.ToolStartedAt.IsZero() {
		t.Fatal("ToolStartedAt not carried from the persisted timestamp")
	}

	// The rendered row must name the tool and show the command.
	rendered, _, _ := m.renderSingleGroup(m.messages, indexTool(m.messages), m.toolsCollapsed)
	if !strings.Contains(rendered, "Shell") {
		t.Fatalf("rendered tool row missing display name:\n%s", rendered)
	}
	if !strings.Contains(rendered, "ls -la") {
		t.Fatalf("rendered tool row missing command detail:\n%s", rendered)
	}
}

// TestSessionReloadMultipleToolTypesRenderDistinct: two different tool
// types must not merge into one unnamed group (the bare-caret collapse).
func TestSessionReloadMultipleToolTypesRenderDistinct(t *testing.T) {
	m := NewChatModel()
	m.width = 120
	m.height = 24
	m.resize(120, 24)

	sessionMsgs := []types.Message{
		{
			UUID: "t1", Role: types.RoleAssistant,
			Content: []types.ContentBlock{
				types.ToolUseBlock{ID: "c1", Name: "bash", Input: map[string]any{"command": "ls"}},
				types.ToolResultBlock{ToolUseID: "c1", Content: "ok"},
			},
			Timestamp: time.Now(),
		},
		{
			UUID: "t2", Role: types.RoleAssistant,
			Content: []types.ContentBlock{
				types.ToolUseBlock{ID: "c2", Name: "grep", Input: map[string]any{"pattern": "todo"}},
				types.ToolResultBlock{ToolUseID: "c2", Content: "match"},
			},
			Timestamp: time.Now(),
		},
	}

	m.SetMessages(sessionMsgs)

	names := map[string]bool{}
	for i := range m.messages {
		if m.messages[i].IsTool {
			names[m.messages[i].ToolDisplayName] = true
		}
	}
	if !names["Shell"] || !names["Search"] {
		t.Fatalf("tool display names after reload = %v, want Shell and Search", names)
	}
}

// TestSessionReloadTextMessageUntouched: plain text messages must not
// gain tool fields.
func TestSessionReloadTextMessageUntouched(t *testing.T) {
	m := NewChatModel()
	m.SetMessages([]types.Message{
		{UUID: "u1", Role: types.RoleUser,
			Content:   []types.ContentBlock{types.TextBlock{Text: "hello"}},
			Timestamp: time.Now()},
	})
	if len(m.messages) != 1 || m.messages[0].IsTool {
		t.Fatalf("text message misrendered as tool: %+v", m.messages[0])
	}
	if m.messages[0].ToolDisplayName != "" {
		t.Fatal("text message gained a ToolDisplayName")
	}
}

func indexTool(messages []ChatMessage) int {
	for i := range messages {
		if messages[i].IsTool {
			return i
		}
	}
	return 0
}

// TestSessionReloadRendersToolRowsOfTurn: a persisted turn stores the
// tool call, its result, and the answer as separate messages. The
// resumed frame must show the tool row inside the answer's turn block,
// as the live turn did, not the answer alone.
func TestSessionReloadRendersToolRowsOfTurn(t *testing.T) {
	m := NewChatModel()
	m.resize(80, 24)
	now := time.Now()
	m.SetMessages([]types.Message{
		{UUID: "u1", Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: "say hi"}}, Timestamp: now},
		{UUID: "a1", Role: types.RoleAssistant, Content: []types.ContentBlock{
			types.ToolUseBlock{ID: "call-1", Name: "bash", Input: map[string]any{"command": "echo hi"}},
		}, Timestamp: now},
		{UUID: "r1", Role: types.RoleUser, Content: []types.ContentBlock{
			types.ToolResultBlock{ToolUseID: "call-1", Content: "hi"},
		}, Timestamp: now},
		{UUID: "a2", Role: types.RoleAssistant, Content: []types.ContentBlock{types.TextBlock{Text: "It said hi."}}, Timestamp: now},
	})

	view := ansi.Strip(m.View())
	for _, want := range []string{"Shell", "echo hi", "It said hi."} {
		if !strings.Contains(view, want) {
			t.Fatalf("resumed frame is missing %q:\n%s", want, view)
		}
	}
}

// TestSessionReloadSplitsParallelToolCalls: one persisted assistant
// message can hold several tool calls. Each must reload as its own row
// with its own name and command, the way the live turn showed them,
// and both rows must render inside the answer's turn block.
func TestSessionReloadSplitsParallelToolCalls(t *testing.T) {
	m := NewChatModel()
	m.resize(100, 30)
	now := time.Now()
	m.SetMessages([]types.Message{
		{UUID: "u1", Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: "look around"}}, Timestamp: now},
		{UUID: "a1", Role: types.RoleAssistant, Content: []types.ContentBlock{
			types.ToolUseBlock{ID: "call-1", Name: "bash", Input: map[string]any{"command": "echo first"}},
			types.ToolUseBlock{ID: "call-2", Name: "grep", Input: map[string]any{"pattern": "second-needle"}},
		}, Timestamp: now},
		{UUID: "r1", Role: types.RoleUser, Content: []types.ContentBlock{
			types.ToolResultBlock{ToolUseID: "call-1", Content: "first"},
			types.ToolResultBlock{ToolUseID: "call-2", Content: "match"},
		}, Timestamp: now},
		{UUID: "a2", Role: types.RoleAssistant, Content: []types.ContentBlock{types.TextBlock{Text: "Found both."}}, Timestamp: now},
	})

	rows := map[string]ChatMessage{}
	for _, msg := range m.messages {
		if msg.IsTool && msg.ToolName != "" {
			if _, dup := rows[msg.ID]; dup {
				t.Fatalf("two tool rows share ID %q", msg.ID)
			}
			rows[msg.ID] = msg
		}
	}
	if len(rows) != 2 {
		t.Fatalf("reload built %d named tool rows, want one per call (2): %+v", len(rows), rows)
	}
	byName := map[string]ChatMessage{}
	for _, row := range rows {
		byName[row.ToolDisplayName] = row
	}
	if got := byName["Shell"].ToolDetail; got != "echo first" {
		t.Fatalf("Shell row detail = %q, want its own command", got)
	}
	if got := byName["Search"].ToolDetail; !strings.Contains(got, "second-needle") {
		t.Fatalf("Search row detail = %q, want its own pattern", got)
	}

	view := ansi.Strip(m.View())
	for _, want := range []string{"Shell", "echo first", "Search", "second-needle", "Found both."} {
		if !strings.Contains(view, want) {
			t.Fatalf("resumed frame is missing %q:\n%s", want, view)
		}
	}
}
