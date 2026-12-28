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

// TestSessionReloadRebuildsLiveTurnShape pins the reopened-chat layout:
// persisted assistant steps and tool results must rebuild the same
// single Agent turn block the live transcript showed — prose as prose,
// tool calls as nested rows with their results attached, and no empty
// row for each separate tool-result message.
func TestSessionReloadRebuildsLiveTurnShape(t *testing.T) {
	m := NewChatModel()
	m.resize(120, 30)
	t0 := time.Date(2026, 12, 27, 17, 40, 0, 0, time.Local)
	m.SetMessages([]types.Message{
		{UUID: "u1", Role: types.RoleUser, Content: []types.ContentBlock{
			types.TextBlock{Text: "find an improvement"},
		}, Timestamp: t0},
		{UUID: "a1", Role: types.RoleAssistant, Content: []types.ContentBlock{
			types.TextBlock{Text: "I will inspect the repo."},
			types.ToolUseBlock{ID: "call-1", Name: "bash", Input: map[string]any{"command": "git status"}},
		}, Timestamp: t0.Add(5 * time.Second)},
		{Role: types.RoleUser, Content: []types.ContentBlock{
			types.ToolResultBlock{ToolUseID: "call-1", Content: "clean\nbranch main"},
		}},
		{UUID: "a2", Role: types.RoleAssistant, Content: []types.ContentBlock{
			types.TextBlock{Text: "The tree is clean."},
		}, Timestamp: t0.Add(12 * time.Second)},
	})

	if len(m.messages) != 3 {
		t.Fatalf("reload built %d messages, want user + tool + assistant: %+v", len(m.messages), m.messages)
	}
	if m.messages[0].Role != "user" || m.messages[1].Role != "tool" || m.messages[2].Role != "assistant" {
		t.Fatalf("roles = %q/%q/%q, want user/tool/assistant", m.messages[0].Role, m.messages[1].Role, m.messages[2].Role)
	}
	toolMsg := m.messages[1]
	if toolMsg.ID != "call-1" || !toolMsg.IsTool || toolMsg.ToolDisplayName != "Shell" || toolMsg.ToolDetail != "git status" {
		t.Fatalf("tool row = %+v, want call-1 Shell git status", toolMsg)
	}
	if toolMsg.ToolStatus != ToolStatusSuccess || !strings.Contains(toolMsg.ToolOutput, "branch main") {
		t.Fatalf("tool row result = status %s output %q, want success with the result attached", toolMsg.ToolStatus, toolMsg.ToolOutput)
	}
	assistant := m.messages[2]
	wantParts := []TurnPart{{Text: "I will inspect the repo."}, {ToolID: "call-1"}, {Text: "The tree is clean."}}
	if len(assistant.Parts) != len(wantParts) {
		t.Fatalf("assistant parts = %+v, want %+v", assistant.Parts, wantParts)
	}
	for i, want := range wantParts {
		if assistant.Parts[i] != want {
			t.Fatalf("assistant part %d = %+v, want %+v", i, assistant.Parts[i], want)
		}
	}
	if assistant.Turn == 0 || assistant.Turn != toolMsg.Turn {
		t.Fatalf("turn stamps = assistant %d tool %d, want one shared non-zero turn", assistant.Turn, toolMsg.Turn)
	}
	if !assistant.Timestamp.Equal(t0.Add(12 * time.Second)) {
		t.Fatalf("assistant stamp = %v, want the last step's stamp", assistant.Timestamp)
	}

	view := ansi.Strip(m.View())
	for _, want := range []string{"Agent", "I will inspect the repo.", "Shell", "git status", "The tree is clean."} {
		if !strings.Contains(view, want) {
			t.Fatalf("reopened view is missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "00:00:00") {
		t.Fatalf("reopened view kept an empty tool-result row:\n%s", view)
	}
}

// TestSessionReloadSkipsCompactedSummary keeps model-only compaction state
// out of the reopened chat while visible system notes survive.
func TestSessionReloadSkipsCompactedSummary(t *testing.T) {
	m := NewChatModel()
	m.resize(100, 24)
	now := time.Now()
	m.SetMessages([]types.Message{
		{Role: types.RoleSystem, Content: []types.ContentBlock{
			types.TextBlock{Text: "[Earlier conversation summarized]: # Durable Handoff Record\nsecret planning context"},
		}, Timestamp: now},
		{Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: "continue"}}, Timestamp: now},
		{UUID: "a1", Role: types.RoleAssistant, Content: []types.ContentBlock{types.TextBlock{Text: "Here is the answer."}}, Timestamp: now},
		{Role: types.RoleSystem, Content: []types.ContentBlock{
			types.TextBlock{Text: "[Tool loop detected: bash repeated.]"},
		}, Timestamp: now},
	})
	view := ansi.Strip(m.View())
	if strings.Contains(view, "Durable Handoff Record") || strings.Contains(view, "secret planning context") {
		t.Fatalf("reopened view leaked compacted model context:\n%s", view)
	}
	if !strings.Contains(view, "Here is the answer.") {
		t.Fatalf("reopened view lost the answer:\n%s", view)
	}
	if !strings.Contains(view, "Tool loop detected") {
		t.Fatalf("reopened view dropped a visible system note:\n%s", view)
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
