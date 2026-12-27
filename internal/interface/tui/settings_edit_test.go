package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func editingSettingsModel(t *testing.T, setting Setting) SettingsModel {
	t.Helper()
	m := NewSettingsModel()
	m.width = 80
	m.height = 24
	m.SetDelegate(&testSettingsDelegate{})
	m.Focus()
	m.SetSettings([]Setting{setting})
	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return model.(SettingsModel)
}

func settingsKey(m SettingsModel, msg tea.KeyMsg) SettingsModel {
	next, _ := m.Update(msg)
	return next.(SettingsModel)
}

func typedKeys(m SettingsModel, text string) SettingsModel {
	for _, r := range text {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
		if r == ' ' {
			msg = tea.KeyMsg{Type: tea.KeySpace}
		}
		m = settingsKey(m, msg)
	}
	return m
}

// TestSettingsEditAcceptsSpaces: space arrives as its own key type in
// Bubble Tea, so it must insert a space instead of being dropped.
func TestSettingsEditAcceptsSpaces(t *testing.T) {
	m := editingSettingsModel(t, Setting{Key: "tagline", Label: "Home Tagline", Value: "hello", Type: "string"})
	m = typedKeys(m, " world")
	if m.editBuf != "hello world" {
		t.Fatalf("editBuf = %q, want %q", m.editBuf, "hello world")
	}
}

// TestSettingsEditCursorMovement inserts, backspaces, and deletes at the
// caret instead of only editing from the tail.
func TestSettingsEditCursorMovement(t *testing.T) {
	m := editingSettingsModel(t, Setting{Key: "tagline", Label: "Home Tagline", Value: "abcd", Type: "string"})
	if m.editCursor != 4 {
		t.Fatalf("start cursor = %d, want 4", m.editCursor)
	}

	m = settingsKey(m, tea.KeyMsg{Type: tea.KeyLeft})
	m = settingsKey(m, tea.KeyMsg{Type: tea.KeyLeft})
	m = typedKeys(m, "X")
	if m.editBuf != "abXcd" {
		t.Fatalf("insert at cursor = %q, want abXcd", m.editBuf)
	}
	if m.editCursor != 3 {
		t.Fatalf("cursor after insert = %d, want 3", m.editCursor)
	}

	m = settingsKey(m, tea.KeyMsg{Type: tea.KeyBackspace})
	if m.editBuf != "abcd" || m.editCursor != 2 {
		t.Fatalf("backspace at cursor gave buf=%q cursor=%d, want abcd/2", m.editBuf, m.editCursor)
	}

	m = settingsKey(m, tea.KeyMsg{Type: tea.KeyDelete})
	if m.editBuf != "abd" || m.editCursor != 2 {
		t.Fatalf("delete at cursor gave buf=%q cursor=%d, want abd/2", m.editBuf, m.editCursor)
	}

	m = settingsKey(m, tea.KeyMsg{Type: tea.KeyHome})
	if m.editCursor != 0 {
		t.Fatalf("Home left cursor at %d", m.editCursor)
	}
	m = settingsKey(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.editCursor != 1 {
		t.Fatalf("Right left cursor at %d", m.editCursor)
	}
	m = settingsKey(m, tea.KeyMsg{Type: tea.KeyCtrlE})
	if m.editCursor != 3 {
		t.Fatalf("Ctrl+E left cursor at %d", m.editCursor)
	}
	m = settingsKey(m, tea.KeyMsg{Type: tea.KeyCtrlU})
	if m.editBuf != "" || m.editCursor != 0 {
		t.Fatalf("Ctrl+U gave buf=%q cursor=%d, want empty/0", m.editBuf, m.editCursor)
	}
}

// TestSettingsEditRuneSafeCursor keeps multi-byte text intact while
// moving and deleting around the caret.
func TestSettingsEditRuneSafeCursor(t *testing.T) {
	m := editingSettingsModel(t, Setting{Key: "tagline", Label: "Home Tagline", Value: "café", Type: "string"})
	m = settingsKey(m, tea.KeyMsg{Type: tea.KeyLeft})
	m = settingsKey(m, tea.KeyMsg{Type: tea.KeyBackspace})
	if m.editBuf != "caé" {
		t.Fatalf("editBuf = %q, want caé", m.editBuf)
	}
	if !strings.Contains(m.editDisplay(), "█") {
		t.Fatalf("edit display lost the caret: %q", m.editDisplay())
	}
}

// TestSettingsEditErrorRendersInDetailPanel: a failed validation shows
// the error as plain text in the detail panel, not as a fake key hint.
func TestSettingsEditErrorRendersInDetailPanel(t *testing.T) {
	m := editingSettingsModel(t, Setting{Key: "context_length", Label: "Context Length", Value: "4096", Type: "number"})
	for i := 0; i < 4; i++ {
		m = settingsKey(m, tea.KeyMsg{Type: tea.KeyBackspace})
	}
	m = typedKeys(m, "abc")
	m = settingsKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.editErr == "" {
		t.Fatal("expected a validation error")
	}

	view := SanitizeANSI(m.View())
	if !strings.Contains(view, "positive integer") {
		t.Fatalf("validation error missing from view:\n%s", view)
	}
	if strings.Contains(view, "!: must be") || strings.Contains(view, "!: ") {
		t.Fatalf("validation error still rendered as a key hint:\n%s", view)
	}
}
