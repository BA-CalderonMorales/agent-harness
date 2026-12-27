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

// TestHomeNarrowPutsActionsBeforeProject: on an 80-column pane Quick
// Actions leads the scrollable body so both actions sit above the
// Project card and the fold.
func TestHomeNarrowPutsActionsBeforeProject(t *testing.T) {
	m := NewHomeModel()
	m.Init()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	view := SanitizeANSI(m.View())
	actions := strings.Index(view, "Quick Actions")
	project := strings.Index(view, "Project")
	if actions < 0 || project < 0 || actions > project {
		t.Fatalf("Quick Actions at %d, Project at %d; actions must lead on a narrow pane:\n%s", actions, project, view)
	}
}

// TestHomeTrailingProjectCardReachableWithoutSessions: with no sessions
// after Quick Actions, moving to the last action must still reveal the
// Project card below it instead of stranding its tail off-screen.
func TestHomeTrailingProjectCardReachableWithoutSessions(t *testing.T) {
	m := NewHomeModel()
	m.Init()
	m.SetProjectInfo(ProjectInfo{
		Name:          "agent-harness",
		Type:          "Go",
		GitBranch:     "feat/tui-ux-pass",
		GitCommit:     "abcdef123456",
		HasChanges:    true,
		LastCommitMsg: "feat(tui): ship the pass",
	})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 17})
	if view := SanitizeANSI(m.View()); !strings.Contains(view, "Quick Actions") {
		t.Fatalf("actions not visible before scrolling:\n%s", view)
	}
	m.GotoBottom()
	view := SanitizeANSI(m.View())
	if !strings.Contains(view, "Export session") || !strings.Contains(view, "Last commit") {
		t.Fatalf("project card tail unreachable from the last action:\n%s", view)
	}
}

// TestHeaderDropsSubtitleBeforeClipping: a header wider than its row
// drops the subtitle first so the title stays whole, and only an
// oversized title is cut, with an ellipsis.
func TestHeaderDropsSubtitleBeforeClipping(t *testing.T) {
	full := SanitizeANSI(RenderHeader(HeaderConfig{
		Title: "Agent-Harness", Subtitle: "Your workspace. Your projects. Your agent control panel.", Width: 40,
	}))
	if strings.Contains(full, "Your workspace") {
		t.Fatalf("subtitle survived a 40-column header: %q", full)
	}
	if !strings.Contains(full, "Agent-Harness") {
		t.Fatalf("title missing from narrow header: %q", full)
	}
	long := SanitizeANSI(RenderHeader(HeaderConfig{Title: strings.Repeat("x", 50), Width: 20}))
	line := strings.Split(long, "\n")[0]
	if ansi.StringWidth(line) > 20 || !strings.HasSuffix(line, "…") {
		t.Fatalf("oversized title not ellipsized to fit: %q", line)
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
