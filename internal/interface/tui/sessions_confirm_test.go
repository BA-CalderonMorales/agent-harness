package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestSessionsDeleteNeedsY: during delete confirmation only y commits,
// matching the footer; Enter must not delete by accident.
func TestSessionsDeleteNeedsY(t *testing.T) {
	m := NewSessionsModel()
	m.Focus()
	m.SetSessions([]SessionInfo{{ID: "s1", Title: "One"}})

	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	m = model.(SessionsModel)
	if !m.confirmingDelete {
		t.Fatal("d did not open the delete confirmation")
	}

	model, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = model.(SessionsModel)
	if !m.confirmingDelete {
		t.Fatal("Enter confirmed the delete; only y should")
	}

	model, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	m = model.(SessionsModel)
	if m.confirmingDelete {
		t.Fatal("y did not confirm the delete")
	}
}
