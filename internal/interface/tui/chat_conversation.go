package tui

import (
	"encoding/json"
	"fmt"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"strings"
	"time"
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
// messages, preserving only user, assistant, system, and tool-result text.
func (m *ChatModel) SetMessages(messages []types.Message) {
	m.messages = make([]ChatMessage, 0, len(messages))
	for _, persisted := range messages {
		for _, msg := range splitParallelToolCalls(persisted) {
			chatMsg, ok := m.chatMessageFromSessionMessage(msg)
			if ok {
				m.messages = append(m.messages, chatMsg)
			}
		}
	}
	carryReloadedToolRuns(m.messages)
	m.refreshViewportFollow()
}

// splitParallelToolCalls returns one message per tool call when a
// persisted message holds several: a chat row carries one tool name and
// one input, so merging them kept only the last name (paired with the
// first input). Each call keeps its own ID, so the answer's Parts can
// name it, and any result in the same message that answers it. Leftover
// blocks (prose, unmatched results) stay in a message of their own,
// ahead of the calls. A message with at most one call is returned as is.
func splitParallelToolCalls(msg types.Message) []types.Message {
	uses := 0
	for _, block := range msg.Content {
		if _, ok := block.(types.ToolUseBlock); ok {
			uses++
		}
	}
	if uses < 2 {
		return []types.Message{msg}
	}
	answered := map[string]bool{}
	for _, block := range msg.Content {
		if b, ok := block.(types.ToolUseBlock); ok {
			answered[b.ID] = true
		}
	}
	var rest []types.ContentBlock
	var calls []types.Message
	for i, block := range msg.Content {
		switch b := block.(type) {
		case types.ToolUseBlock:
			call := msg
			call.UUID = b.ID
			if call.UUID == "" {
				call.UUID = fmt.Sprintf("%s-call-%d", msg.UUID, i)
			}
			call.Content = []types.ContentBlock{b}
			for _, other := range msg.Content {
				if r, ok := other.(types.ToolResultBlock); ok && r.ToolUseID == b.ID && b.ID != "" {
					call.Content = append(call.Content, r)
				}
			}
			calls = append(calls, call)
		case types.ToolResultBlock:
			if !answered[b.ToolUseID] || b.ToolUseID == "" {
				rest = append(rest, b)
			}
		default:
			rest = append(rest, block)
		}
	}
	var out []types.Message
	if len(rest) > 0 {
		lead := msg
		lead.Content = rest
		out = append(out, lead)
	}
	return append(out, calls...)
}

// carryReloadedToolRuns nests a reloaded turn's tool calls in the answer
// that follows them. A turn block renders the tool rows its assistant's
// Parts name, and a persisted answer carries only its own text: the
// tool_use lives in an earlier message. Without this, a resumed session
// showed the answer with every tool row of the turn missing.
func carryReloadedToolRuns(msgs []ChatMessage) {
	runStart := -1
	for i := range msgs {
		if msgs[i].Role == "tool" {
			if runStart < 0 {
				runStart = i
			}
			continue
		}
		if msgs[i].Role == "assistant" && runStart >= 0 && len(msgs[i].Parts) > 0 {
			var carried []TurnPart
			for k := runStart; k < i; k++ {
				if msgs[k].ToolName != "" && !toolPartCarried(msgs[i], msgs[k].ID) {
					carried = append(carried, TurnPart{ToolID: msgs[k].ID})
				}
			}
			if len(carried) > 0 {
				msgs[i].Parts = append(carried, msgs[i].Parts...)
			}
		}
		runStart = -1
	}
}

// chatMessageFromSessionMessage maps one persisted message onto its
// chat-render form. Tool calls must carry the same display fields the
// live path populates (getToolDisplayName / extractCommandFromToolInput):
// without them the collapse machinery renders bare carets — no tool
// name, no detail, no duration — after a session reload.
func (m ChatModel) chatMessageFromSessionMessage(msg types.Message) (ChatMessage, bool) {
	var content strings.Builder
	isTool := false
	toolName := ""
	status := ToolStatusComplete
	var parts []TurnPart

	for _, block := range msg.Content {
		switch b := block.(type) {
		case types.TextBlock:
			if b.Text != "" {
				text := SanitizeTerminalText(b.Text)
				content.WriteString(text)
				parts = append(parts, TurnPart{Text: text})
			}
		case types.ToolUseBlock:
			isTool = true
			toolName = b.Name
			input := fmt.Sprintf("%v", b.Input)
			if input != "" && input != "map[]" {
				if content.Len() > 0 {
					content.WriteString("\n")
				}
				fmt.Fprintf(&content, "→ %s %s", b.Name, input)
			} else {
				fmt.Fprintf(&content, "→ %s", b.Name)
			}
			parts = append(parts, TurnPart{ToolID: b.ID})
		case types.ToolResultBlock:
			isTool = true
			if b.IsError {
				status = ToolStatusError
			}
			if content.Len() > 0 {
				content.WriteString("\n")
			}
			fmt.Fprintf(&content, "%v", SanitizeTerminalText(b.Content))
		}
	}

	text := strings.TrimSpace(content.String())
	if text == "" {
		return ChatMessage{}, false
	}

	role := string(msg.Role)
	if isTool {
		role = "tool"
	}
	msgOut := ChatMessage{
		ID:         msg.UUID,
		Role:       role,
		Content:    text,
		Parts:      parts,
		Timestamp:  msg.Timestamp,
		IsTool:     isTool,
		ToolName:   toolName,
		ToolStatus: status,
	}
	if isTool && toolName != "" {
		msgOut.ToolDisplayName = getToolDisplayName(toolName)
		msgOut.ToolDetail = m.extractCommandFromToolInput(toolName, toolInputForSession(msg))
		if !msg.Timestamp.IsZero() {
			msgOut.ToolStartedAt = msg.Timestamp
		}
		if input := toolInputForSession(msg); len(input) > 0 {
			if raw, err := json.Marshal(input); err == nil {
				msgOut.ToolInputJSON = string(raw)
			}
		}
	}
	return msgOut, true
}

// toolInputForSession recovers the tool's input map from the message's
// tool-use block so the session-reload path can rebuild the same detail
// string the live path showed.
func toolInputForSession(msg types.Message) map[string]any {
	for _, block := range msg.Content {
		if b, ok := block.(types.ToolUseBlock); ok {
			return b.Input
		}
	}
	return nil
}

// AddToolMessage adds a tool message to the chat.
// If you need message replacement (for live updates), use AddOrUpdateToolMessage instead.
