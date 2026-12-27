package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestSuggestionOffsetSyncsOnResize: narrowing the pane while the
// dropdown is open keeps the highlighted row inside the visible window so
// Tab completes the command the user sees.
func TestSuggestionOffsetSyncsOnResize(t *testing.T) {
	chat := NewChatModel()
	chat.width = 120
	chat.height = 40
	chat.Focus()
	chat.SetInput("/")
	chat.showSuggestions = true
	chat.suggestions = []string{"/agents", "/branch", "/clear", "/compact", "/config", "/cost"}
	chat.suggestionCursor = 4
	chat.syncSuggestionOffset()

	chat.resize(60, 24)
	if chat.suggestionOffset != 2 {
		t.Fatalf("suggestion offset after resize = %d, want 2", chat.suggestionOffset)
	}
	rendered := SanitizeANSI(chat.renderSuggestions())
	if !strings.Contains(rendered, "/config") {
		t.Fatalf("highlighted suggestion is not visible after resize:\n%s", rendered)
	}
	next, _, handled := chat.handleKeys(tea.KeyMsg{Type: tea.KeyTab})
	if !handled {
		t.Fatal("Tab on the suggestion dropdown was not handled")
	}
	if got := next.textarea.Value(); got != "/config " {
		t.Fatalf("Tab completed %q, want the visible highlighted /config", got)
	}
}
