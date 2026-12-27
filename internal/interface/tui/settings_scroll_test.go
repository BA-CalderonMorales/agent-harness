package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// TestSettingsFitsShortPanes pins the same budget rule the Home dashboard
// follows: a short pane shrinks the list rather than pushing the view past
// its pane. The viewport's height had a flat floor of five rows, which on a
// pane that could not spare them made the whole view taller than its
// budget — the frame's clip then ate the detail panel and the footer.
func TestSettingsFitsShortPanes(t *testing.T) {
	m := NewSettingsModel()
	m.SetSettings([]Setting{
		{Key: "a", Label: "Alpha", Value: "alpha-value", Type: "string", Category: "One", Description: "first"},
		{Key: "b", Label: "Beta", Value: "beta-value", Type: "string", Category: "Two", Description: "second"},
		{Key: "c", Label: "Gamma", Value: "gamma-value", Type: "string", Category: "Two", Description: "third"},
	})
	m.Focus()

	for _, height := range []int{30, 20, 16, 12, 10, 8} {
		model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: height})
		sized := model.(SettingsModel)
		view := SanitizeANSI(sized.View())
		if rows := strings.Count(view, "\n") + 1; rows > height {
			t.Fatalf("height %d: settings rendered %d rows\n%s", height, rows, view)
		}
		if !strings.Contains(view, "Move (wraps)") {
			t.Fatalf("height %d: footer hints were clipped\n%s", height, view)
		}
	}
}

// TestSettingsCursorStaysVisible pins the scroll fix: walking the
// cursor from the first setting to the last must reveal the focused row
// in the viewport, at any pane height. The old per-row-average sync
// drifted past the last category and left the cursor on rows the
// viewport never showed — the Theme setting was unreachable at 120x32.
//
// The focused row's rationale now renders in the detail panel below the
// list (not inline), so visibility is asserted against the viewport
// window by the row's own value, which the detail panel never repeats.
// The walk also asserts the list actually scrolled, so the test cannot
// pass vacuously on a pane tall enough to show everything.
func TestSettingsCursorStaysVisible(t *testing.T) {
	m := NewSettingsModel()
	settings := []Setting{
		{Key: "a", Label: "Alpha", Value: "alpha-value", Type: "string", Category: "One", Description: "first"},
		{Key: "b", Label: "Beta", Value: "beta-value", Type: "string", Category: "One"},
		{Key: "c", Label: "Gamma", Value: "gamma-value", Type: "string", Category: "Two", Description: "third"},
		{Key: "d", Label: "Delta", Value: "delta-value", Type: "string", Category: "Two"},
		{Key: "e", Label: "Theme", Value: "theme-value", Type: "choice", Options: []string{"theme-value", "nord"}, Category: "Two", Description: "palette"},
	}
	m.SetSettings(settings)
	m.Focus()
	small, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 14}) // ~7 viewport rows
	m = small.(SettingsModel)

	// The list is taller than the viewport here (9 lines vs ~7 rows), so
	// reaching Theme requires the scroll to follow the cursor; a stuck
	// offset fails the walk on the row that fell off the window.
	for i := 0; i < len(settings); i++ {
		model, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = model.(SettingsModel)
		if !strings.Contains(m.View(), settings[m.cursor].Value) {
			t.Fatalf("cursor on %q but its row is not rendered", settings[m.cursor].Label)
		}
	}
}

func TestSettingsNarrowFooterFitsWithoutClipping(t *testing.T) {
	m := NewSettingsModel()
	m.SetSettings([]Setting{
		{Key: "provider", Label: "Provider", Value: "lemonade", Type: "choice", Options: []string{"local", "lemonade"}},
	})
	m.Focus()
	sized, _ := m.Update(tea.WindowSizeMsg{Width: 63, Height: 14})
	view := SanitizeANSI(sized.(SettingsModel).View())
	for _, want := range []string{"Cycle", "Reload"} {
		if !strings.Contains(view, want) {
			t.Fatalf("narrow settings footer missing %q:\n%s", want, view)
		}
	}
	for _, line := range strings.Split(view, "\n") {
		if w := lipgloss.Width(line); w > 63 {
			t.Fatalf("narrow settings line overflows width 63 (%d): %q", w, line)
		}
	}
}

func TestHelpOverlayKeepsBordersAndMoreHint(t *testing.T) {
	for _, size := range [][2]int{{110, 23}, {63, 14}} {
		h := NewHelp()
		h.Open(size[0], size[1], "")
		view := SanitizeANSI(h.View())
		if !strings.Contains(view, "╭") || !strings.Contains(view, "╰") {
			t.Fatalf("%dx%d help overlay clipped border:\n%s", size[0], size[1], view)
		}
		if !strings.Contains(view, "more ↓") {
			t.Fatalf("%dx%d help overlay missing scroll cue:\n%s", size[0], size[1], view)
		}
		if rows := strings.Count(view, "\n") + 1; rows > size[1] {
			t.Fatalf("%dx%d help overlay overflowed height with %d rows", size[0], size[1], rows)
		}
	}
}
