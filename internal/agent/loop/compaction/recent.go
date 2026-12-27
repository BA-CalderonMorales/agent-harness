package compaction

import (
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

// Boundary keeps the assistant call with its entire batch of tool replies.
// A user-role tool result becomes role=tool on the wire.
func Boundary(history []types.Message, start int) int {
	for start > 0 && hasResult(history[start]) {
		start--
	}
	return start
}

func hasResult(m types.Message) bool {
	for _, b := range m.Content {
		if _, ok := b.(types.ToolResultBlock); ok {
			return true
		}
	}
	return false
}

// Split preserves the real query when compacting in the middle of a tool
// turn. Remove it from the summary input so it appears exactly once.
func Split(history []types.Message, start int) (older, recent []types.Message) {
	older, recent = history[:start], history[start:]
	tools := false
	for i := len(history) - 1; i >= 0; i-- {
		m := history[i]
		if i >= start && hasResult(m) {
			tools = true
		}
		if m.Role != types.RoleUser {
			continue
		}
		var text []types.ContentBlock
		for _, b := range m.Content {
			if tb, ok := b.(types.TextBlock); ok && strings.TrimSpace(tb.Text) != "" {
				text = append(text, tb)
			}
		}
		if len(text) == 0 {
			continue
		}
		if i >= start || !tools {
			return older, recent
		}
		m.Content = text
		// Keep any co-located tool results with their earlier assistant call.
		older = append([]types.Message(nil), history[:i]...)
		if hasResult(history[i]) {
			rest := history[i]
			rest.Content = nil
			for _, b := range history[i].Content {
				if _, ok := b.(types.ToolResultBlock); ok {
					rest.Content = append(rest.Content, b)
				}
			}
			older = append(older, rest)
		}
		older = append(older, history[i+1:start]...)
		return older, append([]types.Message{m}, recent...)
	}
	return older, recent
}
