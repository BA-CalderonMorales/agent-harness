package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestSuggestionCtrlPBeatsCommandPalette: with the dropdown open, Ctrl+P
// moves the highlight instead of opening the global command palette. With
// the dropdown closed, Ctrl+P still opens the palette.
func TestSuggestionCtrlPBeatsCommandPalette(t *testing.T) {
	chat := NewChatModel()
	chat.width = 120
	chat.Focus()
	chat.SetCommandCompletions([]string{"/agents", "/branch", "/clear", "/config"})
	chat.SetInput("/")
	chat.showSuggestions = true
	chat.suggestions = chat.filterSuggestions("/")
	chat.suggestionCursor = 1

	a := App{activeView: viewChat, mode: ModeInsert, chatModel: chat}
	next, cmd, handled := a.handleKeys(tea.KeyMsg{Type: tea.KeyCtrlP})
	if !handled {
		t.Fatal("Ctrl+P with suggestions open was not handled")
	}
	if next.chatModel.suggestionCursor != 0 {
		t.Fatalf("suggestion cursor = %d, want 0", next.chatModel.suggestionCursor)
	}
	if cmd != nil {
		if _, isPalette := cmd().(openCommandPaletteMsg); isPalette {
			t.Fatal("Ctrl+P opened the command palette while suggestions were open")
		}
	}

	closed := App{activeView: viewChat, mode: ModeInsert, chatModel: NewChatModel()}
	_, paletteCmd, handled := closed.handleKeys(tea.KeyMsg{Type: tea.KeyCtrlP})
	if !handled || paletteCmd == nil {
		t.Fatal("Ctrl+P with suggestions closed did not open the command palette")
	}
	if _, isPalette := paletteCmd().(openCommandPaletteMsg); !isPalette {
		t.Fatalf("Ctrl+P command = %T, want openCommandPaletteMsg", paletteCmd())
	}
}
