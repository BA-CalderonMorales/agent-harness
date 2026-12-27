package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func newEmptyChatTestModel() ChatModel {
	m := NewChatModel()
	m.width = 120
	m.viewport.Width = 120
	m.viewport.Height = 20
	m.height = 40
	return m
}

// emptyStateLines renders the panel and strips the centering padding.
func emptyStateLines(t *testing.T, m ChatModel) []string {
	t.Helper()
	view := m.View()
	var lines []string
	for _, line := range strings.Split(view, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	return lines
}

// TestChatEmptyStatePanel pins the panel a fresh pane renders: what to
// ask first (the persona hint), what the agent does, which keys move
// you — quoted keys, bullet lines, capped height.
func TestChatEmptyStatePanel(t *testing.T) {
	m := newEmptyChatTestModel()
	got := strings.Join(emptyStateLines(t, m), "\n")
	for _, want := range []string{
		"Start a conversation",
		"Describe a feature to build or a bug to fix.",
		`Enter to send · Esc to navigate`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("empty-state panel missing %q:\n%s", want, got)
		}
	}
	lines := strings.Count(got, "\n") + 1
	if lines > 8 {
		t.Fatalf("empty-state panel grew to %d lines (cap 8)", lines)
	}
}

// TestChatEmptyStateTitleFitsTinyPane: HelpTitleStyle pads the title by
// one cell per side, so the wrapped title must reserve that padding and
// stay inside a 12- or 13-column pane.
func TestChatEmptyStateTitleFitsTinyPane(t *testing.T) {
	for _, width := range []int{12, 13, 24} {
		out := SanitizeANSI(chatEmptyState("", width, 24, false))
		for _, line := range strings.Split(out, "\n") {
			if got := lipgloss.Width(line); got > width {
				t.Fatalf("width %d: row is %d cells: %q", width, got, line)
			}
		}
	}
}

// TestChatEmptyStateNavigateModeTeachesTypeKey: a fresh chat arrives in
// navigate mode with the composer blurred, so the empty state must name
// the key that starts typing along with commands and shortcuts.
func TestChatEmptyStateNavigateModeTeachesTypeKey(t *testing.T) {
	m := newEmptyChatTestModel()
	m.Blur()
	got := strings.Join(emptyStateLines(t, m), "\n")
	for _, want := range []string{`"i" to type`, `"/" commands`, `"?" shortcuts`} {
		if !strings.Contains(got, want) {
			t.Fatalf("navigate-mode empty state missing %q:\n%s", want, got)
		}
	}
}

// TestChatEmptyStateCentersTitleOnNarrowPane: centering the block as a
// whole left the title near flush left on a 40-column pane because the
// wrapped persona hint filled the pane. Each line is centered on its own now.
func TestChatEmptyStateCentersTitleOnNarrowPane(t *testing.T) {
	m := newEmptyChatTestModel()
	m.width = 40
	m.viewport.Width = 40
	m.Blur()
	for _, line := range strings.Split(SanitizeANSI(m.View()), "\n") {
		idx := strings.Index(line, "Start a conversation")
		if idx < 0 {
			continue
		}
		before := line[:idx]
		if strings.Trim(before, "│ ") != "" {
			continue
		}
		lead := strings.Count(before, " ") - 1 // minus the frame's left border cell
		if lead < 4 {
			t.Fatalf("title not centered on a 40-column pane (leading spaces %d): %q", lead, line)
		}
		return
	}
	t.Fatal("empty-state title missing on a 40-column pane")
}

// TestChatEmptyStateFollowsPersona pins the persona seed: the panel's
// first ask mirrors the active persona's hint.
func TestChatEmptyStateFollowsPersona(t *testing.T) {
	m := newEmptyChatTestModel()
	m.persona = "developer"

	got := strings.Join(emptyStateLines(t, m), "\n")
	if !strings.Contains(got, "Describe a feature to build or a bug to fix") {
		t.Fatalf("panel did not carry the developer hint:\n%s", got)
	}
}

// TestChatEmptyViewRendersPanel ties the panel into the real View: an
// empty transcript shows it, and the old internal chunk counter stays
// out of the assistant header.
func TestChatEmptyViewRendersPanel(t *testing.T) {
	m := newEmptyChatTestModel()
	view := m.View()
	if !strings.Contains(view, "Start a conversation") {
		t.Fatalf("empty chat View did not render the panel:\n%s", view)
	}
	if strings.Contains(view, "chunks") {
		t.Fatalf("internal chunk counter leaked into the view:\n%s", view)
	}
}

// TestChatEmptyStateSurvivesSystemNotice pins the New-Chat flow: the
// "Started new chat" notice renders above the panel, and the panel's
// centering shrinks by the notice's rows — placed at full height the
// combined block overflows and MaxHeight clips the text out of view.
func TestChatEmptyStateSurvivesSystemNotice(t *testing.T) {
	m := newEmptyChatTestModel()
	m.AddMessage("system", "Started new chat 27059f53")
	m.refreshViewport()

	lines := emptyStateLines(t, m)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "Started new chat 27059f53") {
		t.Fatalf("notice missing:\n%s", joined)
	}
	if !strings.Contains(joined, "Start a conversation") {
		t.Fatalf("panel clipped by the notice:\n%s", joined)
	}
	if !strings.Contains(joined, `Enter to send · Esc to navigate`) {
		t.Fatalf("panel key line clipped:\n%s", joined)
	}
}
