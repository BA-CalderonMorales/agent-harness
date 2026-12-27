package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/cursor"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestTabLabelsStayPutWithActivity(t *testing.T) {
	a := NewApp()
	for _, width := range []int{30, 55, 120} {
		a.width = width
		baseline := ansi.Strip(a.renderTabBar())
		for i := viewID(0); i < viewCount; i++ {
			a.activeView = i
			a.tabActivity[i] = true
			got := ansi.Strip(a.renderTabBar())
			for j, label := range viewLabels {
				if width == 30 {
					label = shortTabLabels[j]
				}
				if strings.Index(got, label) != strings.Index(baseline, label) || !strings.Contains(got, label) {
					t.Fatalf("label %q moved at width %d\n%s\n%s", label, width, baseline, got)
				}
			}
		}
	}
}

func TestWideHomeReflowsOnResize(t *testing.T) {
	m := NewHomeModel()
	m.Init()
	m.SetProjectInfo(ProjectInfo{Name: "demo", Type: "Go", GitBranch: strings.Repeat("界", 100), LastCommitMsg: "latest"})
	m.SetSessions([]SessionInfo{{ID: "a", Title: "First session"}})
	for _, width := range []int{115, 80, 96} {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 21})
		view := ansi.Strip(m.View())
		together := false
		for _, row := range strings.Split(view, "\n") {
			if strings.Contains(row, "Quick Actions") && strings.Contains(row, "Project") {
				together = true
			}
		}
		if together != (width >= 96) || (together && !strings.Contains(view, "First session")) {
			t.Fatalf("unexpected home layout at %d\n%s", width, view)
		}
	}
}

func TestStatusKeepsOneTextRow(t *testing.T) {
	a := NewApp()
	a.width = 80
	a.ShowStatus("Failed\n  retry later", "error")
	row := ansi.Strip(a.renderStatusBar())
	if strings.Count(row, "\n") != 1 || !strings.Contains(row, "Failed retry later") {
		t.Fatal(row)
	}
}

func TestComposerDoesNotStartBlinkTimer(t *testing.T) {
	m := NewChatModel()
	m.Blur()
	m.Focus()
	if m.Init() != nil || m.textarea.Cursor.Mode() != cursor.CursorStatic || m.textarea.Cursor.BlinkCmd() != nil {
		t.Fatal("composer schedules idle redraws")
	}
}

func TestLocalOnboarding(t *testing.T) {
	a := NewApp()
	a.SetRuntimeContext("ollama", "", "")
	a.Update(tea.WindowSizeMsg{Width: 117, Height: 28})
	a.providerReadiness = 3
	a.homeModel.SetSetupRequired(true)
	view := ansi.Strip(a.View())
	if !strings.Contains(view, "ollama serve") || strings.Contains(view, "l: login") {
		t.Fatal(view)
	}
	_, cmd, handled := a.handleKeys(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	if !handled || cmd == nil || cmd().(UserCommandMsg).Command != "/login" {
		t.Fatal("Home did not open setup")
	}
}
