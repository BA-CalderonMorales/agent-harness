package tui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestEmptySessionShortcutLeadsToChat(t *testing.T) {
	a := NewApp()
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	press := func(r rune) { a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}) }
	press('3')
	screen := ansi.Strip(a.View())
	if !strings.Contains(screen, "2: Open Chat") || strings.Contains(screen, "Tab: Switch to chat") {
		t.Fatal(screen)
	}
	press('2')
	if a.activeView != viewChat {
		t.Fatal("shortcut landed outside chat")
	}
}
func TestNarrowLogShowsMessage(t *testing.T) {
	m := LogsModel{width: 51}
	row := m.tableRow(diag.Entry{Site: "provider.listed", Level: diag.LevelInfo, Message: strings.Repeat("模型", 20)})
	if !strings.Contains(row, "模型") || !utf8.ValidString(row) || ansi.StringWidth(row) > m.width-2 {
		t.Fatal(row)
	}
}
func TestActionHintsFollowFocusedRow(t *testing.T) {
	home := NewHomeModel()
	home.Init()
	if strings.Contains(FormatKeyHints(home.footerHints()), "Delete session") {
		t.Fatal("delete offered on an action")
	}
	m := NewSettingsModel()
	m.SetSettings([]Setting{{Label: "Endpoint", Type: "string"}, {Label: "Provider", Type: "choice", Options: []string{"a", "b"}}})
	m.width, m.height = 120, 24
	if strings.Contains(m.View(), "Cycle choice") {
		t.Fatal("offered to cycle text")
	}
	m.cursor = 1
	if !strings.Contains(m.View(), "Cycle choice") {
		t.Fatal("missing choice shortcut")
	}
}

func TestSettingsConnectionRequiresConfirmation(t *testing.T) {
	m := NewSettingsModel()
	m.SetSettings([]Setting{{Key: "provider", Label: "Provider", Value: "lemonade", Type: "connection"}})
	m.Focus()
	for _, key := range []tea.KeyType{tea.KeyLeft, tea.KeyRight, tea.KeyEnter} {
		updated, cmd := m.Update(tea.KeyMsg{Type: key})
		m = updated.(SettingsModel)
		if m.editing || m.settings[0].Value != "lemonade" {
			t.Fatal("changed active connection while browsing")
		}
		if key == tea.KeyEnter && (cmd == nil || cmd() != (UserCommandMsg{Command: "/login"})) {
			t.Fatal("Enter did not open connection wizard")
		}
	}
}
