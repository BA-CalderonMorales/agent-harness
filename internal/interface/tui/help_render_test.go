package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestHelpRendersFirstEntryOfEverySection pins the fix for the section
// header's old `continue`: every section dropped its first binding from
// the rendered key map (Tab, i, Enter, n, Enter/Space, /help, Ctrl+p).
func TestHelpRendersFirstEntryOfEverySection(t *testing.T) {
	h := NewHelp()
	h.Open(120, 40, "")
	lines := strings.Split(SanitizeANSI(h.renderContent()), "\n")

	sections := map[string]string{} // section name -> first key
	for _, e := range helpSections {
		if e.section != "" {
			sections[e.section] = e.key
		}
	}
	found := 0
	for i, line := range lines {
		key, ok := sections[strings.TrimSpace(line)]
		if !ok {
			continue
		}
		found++
		if i+1 >= len(lines) {
			t.Fatalf("section %q rendered no bindings", strings.TrimSpace(line))
		}
		if !strings.Contains(lines[i+1], key) {
			t.Fatalf("section %q dropped its first binding %q; next row = %q",
				strings.TrimSpace(line), key, lines[i+1])
		}
	}
	if found != len(sections) {
		t.Fatalf("rendered %d of %d section headers", found, len(sections))
	}
}

// TestHelpHasNoDoubleBlankRows: removing CategoryStyle's MarginTop
// leaves exactly one blank row between sections, not two.
func TestHelpHasNoDoubleBlankRows(t *testing.T) {
	h := NewHelp()
	h.Open(120, 40, "")
	if content := h.renderContent(); strings.Contains(content, "\n\n\n") {
		t.Fatalf("help still renders double blank rows:\n%s", content)
	}
}

// TestHelpTitleFitsNarrowPanel: at 40 columns the title drops the product
// prefix instead of wrapping raggedly, and the overlay stays inside the pane.
func TestHelpTitleFitsNarrowPanel(t *testing.T) {
	h := NewHelp()
	h.Open(40, 24, "")
	view := SanitizeANSI(h.View())
	if !strings.Contains(view, "Keyboard Shortcuts") {
		t.Fatalf("narrow help lost its title:\n%s", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if w := ansi.StringWidth(line); w > 40 {
			t.Fatalf("help row overflows 40 columns (%d): %q", w, line)
		}
	}
	if rows := strings.Count(view, "\n") + 1; rows > 24 {
		t.Fatalf("help overlay overflowed height 24 with %d rows", rows)
	}
}
