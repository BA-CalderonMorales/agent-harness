package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestSlashSuggestionsLetLettersType: while the slash-suggestion list is
// open the user is still typing, so j and k must insert letters instead of
// moving the suggestion cursor. Typing "/keys" used to swallow the k.
func TestSlashSuggestionsLetLettersType(t *testing.T) {
	chat := NewChatModel()
	chat.Focus()
	chat.SetCommandCompletions([]string{"/keys", "/clear", "/skills"})

	for _, r := range "/keys" {
		model, _ := chat.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		chat = model.(ChatModel)
	}
	if got := chat.textarea.Value(); got != "/keys" {
		t.Fatalf("composer value after typing /keys = %q, want %q", got, "/keys")
	}
}

// TestSuggestionTabUsesHighlightedRow: Tab completes the highlighted
// suggestion, not always the first one.
func TestSuggestionTabUsesHighlightedRow(t *testing.T) {
	chat := NewChatModel()
	chat.Focus()
	chat.SetCommandCompletions([]string{"/clear", "/compact", "/config"})
	chat.showSuggestions = true
	chat.suggestions = chat.filterSuggestions("/")
	chat.suggestionCursor = 0

	for i := 0; i < 2; i++ {
		model, _ := chat.Update(tea.KeyMsg{Type: tea.KeyDown})
		chat = model.(ChatModel)
	}
	if chat.suggestionCursor != 2 {
		t.Fatalf("cursor = %d, want 2", chat.suggestionCursor)
	}
	model, _ := chat.Update(tea.KeyMsg{Type: tea.KeyTab})
	chat = model.(ChatModel)
	if chat.textarea.Value() != "/config " {
		t.Fatalf("Tab completed %q, want the highlighted /config", chat.textarea.Value())
	}
	if chat.showSuggestions {
		t.Fatal("suggestions stayed open after Tab")
	}
}

// TestSuggestionFilterResetsScrollWindow: filtering the list must bring
// the scroll window back to the top, or a shrunk list renders blank rows.
func TestSuggestionFilterResetsScrollWindow(t *testing.T) {
	chat := NewChatModel()
	chat.Focus()
	chat.width = 120
	chat.SetCommandCompletions([]string{
		"/agents", "/branch", "/clear", "/compact", "/config",
		"/cost", "/diff", "/export", "/help", "/model",
	})
	chat.SetInput("/")
	chat.showSuggestions = true
	chat.suggestions = chat.filterSuggestions("/")
	chat.suggestionCursor = 7
	chat.syncSuggestionOffset()
	if chat.suggestionOffset == 0 {
		t.Fatal("setup: expected a scrolled suggestion window")
	}

	model, _ := chat.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	chat = model.(ChatModel)
	if chat.suggestionOffset != 0 {
		t.Fatalf("offset after filtering = %d, want 0", chat.suggestionOffset)
	}
	rendered := SanitizeANSI(chat.renderSuggestions())
	if !strings.Contains(rendered, "/clear") {
		t.Fatalf("filtered suggestions rendered blank:\n%s", rendered)
	}
}

// TestSuggestionRenderClampsOffset guards against stale offsets after the
// list shrinks through any path.
func TestSuggestionRenderClampsOffset(t *testing.T) {
	chat := NewChatModel()
	chat.width = 120
	chat.showSuggestions = true
	chat.suggestions = []string{"/only"}
	chat.suggestionCursor = 0
	chat.suggestionOffset = 5
	if out := SanitizeANSI(chat.renderSuggestions()); !strings.Contains(out, "/only") {
		t.Fatalf("suggestion missing with stale offset:\n%s", out)
	}
}

// TestClearInputFoldsSuggestions: Ctrl+C clears the draft and must not
// leave a stale suggestion dropdown over the empty composer.
func TestClearInputFoldsSuggestions(t *testing.T) {
	chat := NewChatModel()
	chat.Focus()
	chat.SetInput("/")
	chat.showSuggestions = true
	chat.suggestions = []string{"/help"}
	chat.suggestionCursor = 2
	chat.suggestionOffset = 2

	chat.ClearInput()
	if chat.showSuggestions || len(chat.suggestions) != 0 || chat.suggestionCursor != 0 || chat.suggestionOffset != 0 {
		t.Fatalf("ClearInput left suggestion state: show=%v n=%d cursor=%d offset=%d",
			chat.showSuggestions, len(chat.suggestions), chat.suggestionCursor, chat.suggestionOffset)
	}
}

// TestPhoneSuggestionRowsMatchHeightBudget: a phone pane reserves the
// three visible rows plus the overflow row, exactly what the dropdown draws.
func TestPhoneSuggestionRowsMatchHeightBudget(t *testing.T) {
	chat := NewChatModel()
	chat.width = 60
	chat.height = 24
	chat.Focus()
	chat.SetCommandCompletions([]string{
		"/agents", "/branch", "/clear", "/compact", "/config",
		"/cost", "/diff", "/export", "/help", "/model",
	})
	chat.SetInput("/")
	chat.showSuggestions = true
	chat.suggestions = chat.filterSuggestions("/")

	if got := chat.suggestionRows(); got != 4 {
		t.Fatalf("suggestionRows() = %d, want 4 (3 visible + overflow)", got)
	}
	rendered := chat.renderSuggestions()
	if rows := strings.Count(rendered, "\n") + 1; rows != chat.suggestionRows() {
		t.Fatalf("rendered suggestion rows = %d, budget = %d", rows, chat.suggestionRows())
	}
}
