package tui

import (
	"strings"
	"testing"

	"github.com/BA-CalderonMorales/agent-harness/internal/interface/commands"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// TestColonOpensPaletteFromNormalMode guards the k9s-style ':' binding:
// from a normal-mode view the key opens the command palette, and in
// insert mode it types into the composer untouched.
func TestColonOpensPaletteFromNormalMode(t *testing.T) {
	app := NewApp()
	app.width = 80
	app.height = 24

	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(":")})
	a := model.(*App)
	if cmd == nil {
		t.Fatal("expected openCommandPaletteMsg command")
	}
	if msg := cmd(); msg != (openCommandPaletteMsg{}) {
		t.Fatalf("command = %T, want openCommandPaletteMsg", msg)
	}
	model, _ = a.Update(openCommandPaletteMsg{})
	a = model.(*App)
	if !a.commandPalette.IsShowing() {
		t.Fatal("':' in normal mode did not open the command palette")
	}

	// Insert mode: ':' must reach the composer, not open the palette.
	app2 := NewApp()
	app2.width = 80
	app2.height = 24
	app2.mode = ModeInsert
	app2.chatModel.Focus()
	app2.activeView = viewChat
	model, _ = app2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(":")})
	a2 := model.(*App)
	if a2.commandPalette.IsShowing() {
		t.Fatal("':' in insert mode opened the palette")
	}
	if got := a2.chatModel.GetInput(); got != ":" {
		t.Fatalf("composer input = %q, want ':' (the key must type)", got)
	}
}

// TestPaletteCategoryHeadersUnique asserts the list never renders the
// same category header twice in a row - the dedupe the owner's M2
// symptom demanded (repeated headers after searching).
func TestPaletteCategoryHeadersUnique(t *testing.T) {
	reg := commands.NewSlashRegistry()
	for _, name := range []string{
		"help", "status", "clear", "compact", "session", "reset", "quit",
		"model", "current-model", "cost", "export", "diff",
		"branch", "pr", "agents", "skills", "plan", "memory", "init",
		"permissions", "config", "login", "logout", "settings",
		"persona", "audit", "steer", "provider", "models", "workspace",
		"version", "effort", "commit",
	} {
		reg.Register(name, "desc", func(string) (string, error) { return "", nil })
	}

	p := NewCommandPalette()
	p.SetCommands(reg.GetCommandInfos())
	p.Open(120, 40)

	categories := map[string]bool{
		"Session": true, "Model": true, "Output": true, "Git": true,
		"Tools": true, "Settings": true, "System": true,
	}
	prev := ""
	headers := 0
	for _, line := range strings.Split(p.buildContent(), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if trimmed == prev {
			t.Fatalf("repeated adjacent line: %q", trimmed)
		}
		prev = trimmed
		if categories[trimmed] {
			headers++
		}
	}
	if headers == 0 {
		t.Fatal("expected category headers in the list")
	}
}

// TestPaletteFooterFitsPanel asserts the footer hint never exceeds the
// palette panel's inner width at any terminal width, so it cannot clip
// or wrap (owner symptom M4).
func TestPaletteFooterFitsPanel(t *testing.T) {
	for _, termWidth := range []int{30, 40, 50, 60, 80, 120} {
		p := NewCommandPalette()
		p.Open(termWidth, 40)
		inner := p.viewport.Width - 4
		for _, canScroll := range []bool{false, true} {
			hint := paletteFooterHint(p.viewport.Width, canScroll)
			if w := lipglossWidth(hint); w > inner {
				t.Fatalf("term width %d (panel %d): footer width %d > inner %d (%q)",
					termWidth, p.viewport.Width, w, inner, hint)
			}
		}
	}
}

// TestPaletteNarrowFooterKeepsScrollMarker: at a 26-column pane the
// footer budget is 16 cells, so the fallback must keep a compact scroll
// marker while still fitting; when nothing remains below, it must not.
func TestPaletteNarrowFooterKeepsScrollMarker(t *testing.T) {
	for _, termWidth := range []int{26, 30, 40, 60} {
		p := NewCommandPalette()
		p.Open(termWidth, 24)
		inner := p.viewport.Width - 4
		scrolling := paletteFooterHint(p.viewport.Width, true)
		if w := lipglossWidth(scrolling); w > inner || !strings.Contains(scrolling, "↓") {
			t.Fatalf("term width %d: scrolling hint width %d, inner %d, hint %q", termWidth, w, inner, scrolling)
		}
		idle := paletteFooterHint(p.viewport.Width, false)
		if w := lipglossWidth(idle); w > inner || strings.Contains(idle, "↓") {
			t.Fatalf("term width %d: idle hint width %d, inner %d, hint %q", termWidth, w, inner, idle)
		}
	}
}

func lipglossWidth(s string) int {
	// Measure display cells, not bytes: the scroll marker carries "↓".
	return lipgloss.Width(strings.TrimSuffix(s, "\n"))
}

// paletteTestRegistry mirrors the real registry's alphabetical order so
// the palette must group categories itself rather than rely on input order.
func paletteTestRegistry() *commands.SlashRegistry {
	reg := commands.NewSlashRegistry()
	for _, name := range []string{
		"help", "status", "clear", "compact", "session", "reset", "quit",
		"model", "current-model", "cost", "export", "diff",
		"branch", "pr", "agents", "skills", "plan", "memory", "init",
		"permissions", "config", "login", "logout", "settings",
		"persona", "audit", "steer", "provider", "models", "workspace",
		"version", "effort", "commit",
	} {
		reg.Register(name, "desc", func(string) (string, error) { return "", nil })
	}
	return reg
}

// TestPaletteGroupsCategoriesIntoOneContiguousRunEach: alphabetical
// registry order used to interleave categories, so the palette printed
// the same header (System, Session, ...) over and over. Every category
// now renders as one section, once.
func TestPaletteGroupsCategoriesIntoOneContiguousRunEach(t *testing.T) {
	p := NewCommandPalette()
	p.SetCommands(paletteTestRegistry().GetCommandInfos())
	p.Open(120, 40)
	content := p.buildContent()
	if strings.Contains(content, "\n\n\n") {
		t.Fatalf("palette renders double blank rows:\n%s", content)
	}

	cats := map[string]bool{"Session": true, "Model": true, "Tools": true, "Git": true, "Output": true, "Settings": true, "System": true}
	seen := map[string]bool{}
	prev := ""
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if !cats[trimmed] {
			continue
		}
		if seen[trimmed] && trimmed != prev {
			t.Fatalf("category %q reappeared after %q:\n%s", trimmed, prev, content)
		}
		seen[trimmed] = true
		prev = trimmed
	}
	for cat := range cats {
		if !seen[cat] {
			t.Fatalf("category %q missing from palette:\n%s", cat, content)
		}
	}
}

// TestPaletteViewportKeepsSelectedCategoryFirstRowVisible: selecting the
// first command of a category must count that category's spacer and
// header, or the viewport stops two lines above the selected row.
func TestPaletteViewportKeepsSelectedCategoryFirstRowVisible(t *testing.T) {
	p := NewCommandPalette()
	p.SetCommands(paletteTestRegistry().GetCommandInfos())
	p.Open(120, 24)
	for i := 0; i < 13; i++ {
		p.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	selected := p.filtered[p.cursor].Command
	content := strings.Split(SanitizeANSI(p.buildContent()), "\n")
	selectedIdx := -1
	for i, line := range content {
		if strings.Contains(line, selected) {
			selectedIdx = i
			break
		}
	}
	if selectedIdx < 0 {
		t.Fatalf("selected command %q missing from palette content", selected)
	}
	top := p.viewport.YOffset
	if selectedIdx < top || selectedIdx >= top+p.viewport.Height {
		t.Fatalf("selected %q at content line %d, viewport shows %d..%d", selected, selectedIdx, top, top+p.viewport.Height-1)
	}
}

// TestPaletteSelectedRowKeepsCommandColumn: the highlight style used to
// carry its own horizontal padding, indenting the selected row two
// columns right of every other row.
func TestPaletteSelectedRowKeepsCommandColumn(t *testing.T) {
	p := NewCommandPalette()
	p.SetCommands(paletteTestRegistry().GetCommandInfos())
	p.Open(120, 40)

	selected := strings.Split(stripANSI(p.renderCommandLine(p.filtered[0], true)), "\n")[0]
	want := strings.Index(selected, "/")
	for i := 1; i < len(p.filtered); i++ {
		row := strings.Split(stripANSI(p.renderCommandLine(p.filtered[i], false)), "\n")[0]
		if got := strings.Index(row, "/"); got != want {
			t.Fatalf("command column drifts: selected col %d, row %q col %d", want, row, got)
		}
	}
}

// TestPaletteNarrowPaneWrapsInsteadOfClipping: on a 40-column pane the
// padded single-line row no longer fits, so the description wraps under
// the command instead of losing its tail to the frame.
func TestPaletteNarrowPaneWrapsInsteadOfClipping(t *testing.T) {
	reg := commands.NewSlashRegistry()
	reg.Register("branch", "Manage git branches from the current workspace", func(string) (string, error) { return "", nil })
	p := NewCommandPalette()
	p.SetCommands(reg.GetCommandInfos())
	p.Open(40, 24)
	content := SanitizeANSI(p.buildContent())
	if !strings.Contains(content, "workspace") {
		t.Fatalf("description lost its tail on a narrow pane:\n%s", content)
	}
	for _, line := range strings.Split(content, "\n") {
		if w := lipgloss.Width(line); w > p.viewport.Width {
			t.Fatalf("palette row overflows viewport %d (%d): %q", p.viewport.Width, w, line)
		}
	}
	if strings.Contains(paletteFooterHint(p.viewport.Width, false), "auto-complete") {
		t.Fatal("palette footer still claims Tab auto-completes")
	}
}
