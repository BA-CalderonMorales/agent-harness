package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

// AddMessage adds a message to the chat.
func (m *ChatModel) AddMessage(role, content string) {
	msg := ChatMessage{
		Role:      role,
		Content:   SanitizeTerminalText(content),
		Timestamp: time.Now(),
	}
	m.messages = append(m.messages, msg)
	// Immediate: user-visible follow semantics (submit yanks to
	// bottom). The per-frame hot paths (chunks, ticks, session load)
	// defer; appends arrive at human scale.
	m.refreshViewportFollow()
}

// PrependSystemNote inserts a system note as the first message of the
// conversation so session notices land under the chat header exactly once;
// the user can always scroll back up to it.
func (m *ChatModel) PrependSystemNote(content string) {
	note := ChatMessage{
		Role:      "system",
		Content:   SanitizeTerminalText(content),
		Timestamp: time.Now(),
	}
	m.messages = append([]ChatMessage{note}, m.messages...)
	m.refreshDeferred()
}

// SetMessages replaces the visible chat transcript from persisted session
// messages.
//
// The live transcript renders one assistant bubble per user turn: prose and
// nested tool rows interleave through Parts, with the tool calls in separate
// messages ahead of the answer. Persisted sessions store each model step
// instead (an assistant message with prose and tool_use, then a tool-result
// message), so reload rebuilds that turn shape. Without it a reopened chat
// showed each assistant step as a bare tool row, lost the prose, and added
// an empty unnamed row for every tool result.
func (m *ChatModel) SetMessages(messages []types.Message) {
	m.messages = make([]ChatMessage, 0, len(messages))
	r := &sessionRestorer{chat: m}
	for _, persisted := range messages {
		switch persisted.Role {
		case types.RoleUser:
			r.addUser(persisted)
		case types.RoleAssistant:
			r.addAssistant(persisted)
		case types.RoleSystem:
			r.addSystem(persisted)
		default:
			r.addAssistant(persisted)
		}
	}
	r.flush()
	m.refreshViewportFollow()
}

// sessionRestorer rebuilds the live render shape from persisted messages.
// A user text prompt opens a new turn. Every assistant message and
// tool-result message until the next prompt belongs to that turn: tool calls
// become their own rows, results fill those rows (never a row of their own),
// and the assistant prose plus tool markers collect into one assistant
// bubble.
type sessionRestorer struct {
	chat        *ChatModel
	turn        *restoredTurn
	turnCounter int
}

type restoredTurn struct {
	number      int
	tools       []ChatMessage
	toolIndex   map[string]int
	parts       []TurnPart
	prose       strings.Builder
	assistantID string
	timestamp   time.Time
}

func (r *sessionRestorer) addUser(msg types.Message) {
	var texts []string
	for _, block := range msg.Content {
		switch b := block.(type) {
		case types.TextBlock:
			if text := SanitizeTerminalText(b.Text); strings.TrimSpace(text) != "" {
				texts = append(texts, text)
			}
		case types.ToolResultBlock:
			if r.turn != nil {
				r.turn.applyResult(b)
			}
		}
	}
	if len(texts) == 0 {
		return
	}
	r.flush()
	r.turnCounter++
	r.chat.messages = append(r.chat.messages, ChatMessage{
		ID:        msg.UUID,
		Role:      "user",
		Content:   strings.Join(texts, "\n"),
		Timestamp: msg.Timestamp,
	})
}

func (r *sessionRestorer) addAssistant(msg types.Message) {
	hasBody := false
	for _, block := range msg.Content {
		switch block.(type) {
		case types.TextBlock, types.ToolUseBlock:
			hasBody = true
		}
	}
	if hasBody {
		t := r.ensureTurn()
		if t.assistantID == "" && msg.UUID != "" {
			t.assistantID = msg.UUID
		}
		if !msg.Timestamp.IsZero() {
			t.timestamp = msg.Timestamp
		}
	}
	for _, block := range msg.Content {
		switch b := block.(type) {
		case types.TextBlock:
			text := SanitizeTerminalText(b.Text)
			if strings.TrimSpace(text) == "" {
				continue
			}
			t := r.ensureTurn()
			t.prose.WriteString(text)
			t.parts = append(t.parts, TurnPart{Text: text})
		case types.ToolUseBlock:
			t := r.ensureTurn()
			t.addTool(r.chat, b, msg.Timestamp)
		case types.ToolResultBlock:
			if r.turn != nil {
				r.turn.applyResult(b)
			}
		}
	}
}

func (r *sessionRestorer) addSystem(msg types.Message) {
	var b strings.Builder
	for _, block := range msg.Content {
		if tb, ok := block.(types.TextBlock); ok && strings.TrimSpace(tb.Text) != "" {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString(tb.Text)
		}
	}
	text := SanitizeTerminalText(strings.TrimSpace(b.String()))
	if text == "" || isContextSummary(text) {
		return
	}
	// Visible system notes (loop guard, limit, recovery) keep their place
	// after the work that produced them. Context summaries are model-only
	// state, not chat bubbles, and are skipped above.
	r.flush()
	r.chat.messages = append(r.chat.messages, ChatMessage{
		Role:      "system",
		Content:   text,
		Timestamp: msg.Timestamp,
	})
}

// isContextSummary reports whether a persisted system message is the
// compacted handoff context sent to the model. It is not conversation
// content and must not reappear as a chat bubble after reload.
func isContextSummary(text string) bool {
	return strings.HasPrefix(text, "[Earlier conversation summarized]:") ||
		strings.HasPrefix(text, "Earlier turns were removed to fit the context window") ||
		strings.HasPrefix(text, "[Session record]")
}

func (r *sessionRestorer) ensureTurn() *restoredTurn {
	if r.turn == nil {
		if r.turnCounter == 0 {
			r.turnCounter = 1
		}
		r.turn = &restoredTurn{number: r.turnCounter, toolIndex: make(map[string]int)}
	}
	return r.turn
}

func (r *sessionRestorer) flush() {
	t := r.turn
	r.turn = nil
	if t == nil || (len(t.tools) == 0 && t.prose.Len() == 0) {
		return
	}
	for i := range t.tools {
		tool := &t.tools[i]
		tool.Content = r.chat.formatToolContent(
			tool.ToolDisplayName, tool.ToolDetail, tool.ToolStatus, tool.ToolStartedAt, tool.ToolElapsed)
	}
	r.chat.messages = append(r.chat.messages, t.tools...)
	id := t.assistantID
	if id == "" {
		id = fmt.Sprintf("reloaded-assistant-%d", t.number)
	}
	r.chat.messages = append(r.chat.messages, ChatMessage{
		ID:        id,
		Role:      "assistant",
		Content:   SanitizeTerminalText(t.prose.String()),
		Parts:     t.parts,
		Timestamp: t.timestamp,
		Turn:      t.number,
	})
}

// addTool records a tool call as its own row and adds its marker to the
// turn's parts at the call's position. The display fields match what the
// live tool-start path fills, so a reloaded row reads the same as the live
// row instead of a bare caret.
func (t *restoredTurn) addTool(chat *ChatModel, b types.ToolUseBlock, ts time.Time) {
	id := b.ID
	if id == "" {
		id = fmt.Sprintf("reloaded-tool-%d-%d", t.number, len(t.tools)+1)
	}
	if _, seen := t.toolIndex[id]; seen {
		return
	}
	detail := SanitizeTerminalText(chat.extractCommandFromToolInput(b.Name, b.Input))
	inputJSON := ""
	if len(b.Input) > 0 {
		if raw, err := json.Marshal(b.Input); err == nil {
			inputJSON = string(raw)
		}
	}
	t.toolIndex[id] = len(t.tools)
	t.tools = append(t.tools, ChatMessage{
		ID:              id,
		Role:            "tool",
		IsTool:          true,
		ToolName:        b.Name,
		ToolDisplayName: getToolDisplayName(b.Name),
		ToolStatus:      ToolStatusPending,
		ToolDetail:      detail,
		ToolInputJSON:   inputJSON,
		Timestamp:       ts,
		ToolStartedAt:   ts,
		Turn:            t.number,
	})
	t.parts = append(t.parts, TurnPart{ToolID: id})
}

// applyResult fills the row created by the matching tool call. A result
// never renders as a row of its own.
func (t *restoredTurn) applyResult(b types.ToolResultBlock) {
	idx, ok := t.toolIndex[b.ToolUseID]
	if !ok {
		return
	}
	status := ToolStatusSuccess
	if b.IsError {
		status = ToolStatusError
	}
	tool := &t.tools[idx]
	tool.ToolStatus = status
	tool.ToolOutput = toolOutputTail(b.Content)
	tool.bumpRev()
}
