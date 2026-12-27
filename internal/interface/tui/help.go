package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Help is the '?' overlay: a scrollable, width-adaptive key map. The
// layout targets every device size — wide terminals read one line per
// binding; narrow ones stack the description under the key; short ones
// scroll instead of clipping the bottom sections.

type helpEntry struct {
	section string // non-empty starts a new section
	key     string
	desc    string
}

type Help struct {
	width    int
	height   int
	viewport viewport.Model
}

// NewHelp creates a new help overlay.
func NewHelp() Help {
	return Help{viewport: newViewport(80, 10)}
}

// Open initializes the help overlay.
func (h *Help) Open(width, height int, context string) {
	h.width = width
	h.height = height
	h.viewport.Width = max(1, h.panelWidth()-4)
	h.syncHeight()
	h.refresh()
}

func (h *Help) syncHeight() {
	// PanelStyle adds border (2) + vertical padding (2); title (1) + hint (1)
	// sit around the scroller, leaving 1 row margin top and bottom when tall.
	outerMargin := 4
	if h.height <= 18 {
		outerMargin = 0
	}
	hh := h.height - outerMargin - 6
	if hh < 1 {
		hh = 1
	}
	h.viewport.Height = hh
}

// Update scrolls the overlay while it is open.
func (h Help) Update(msg tea.KeyMsg) Help {
	switch msg.String() {
	case "up", "k":
		h.viewport.ScrollUp(1)
	case "down", "j":
		h.viewport.ScrollDown(1)
	case "g":
		h.viewport.GotoTop()
	case "G":
		h.viewport.GotoBottom()
	}
	return h
}

// helpSections is the single source of the key map: sections and their
// bindings. The first entry of a section also carries the section name;
// renderContent writes the header and then renders that entry's own row.
var helpSections = []helpEntry{
	{section: "Navigation", key: "Tab", desc: "Switch to next tab"},
	{key: "Shift+Tab", desc: "Switch to previous tab (cycles agent mode inside the composer)"},
	{key: "1-5", desc: "Jump to tab (Home, Chat, Sessions, Logs, Settings)"},
	{key: "h", desc: "Go to Home"},
	{key: "c", desc: "Go to Chat"},
	{key: "j/k, ↑/↓", desc: "Scroll view or move the selection"},
	{key: "g/G", desc: "Top / bottom"},
	{key: "Ctrl+u/d", desc: "Half page up / down"},

	{section: "Typing", key: "i", desc: "Type in the composer (insert mode)"},
	{key: "Enter", desc: "Send the message"},
	{key: "Esc", desc: "Back to navigate mode (stops a running turn)"},
	{key: "Ctrl+n", desc: "Leave insert mode and keep the agent running"},
	{key: "Shift+Tab", desc: "Cycle agent mode: manual → auto → plan → chat"},
	{key: "/", desc: "Start a slash command (from navigate mode)"},
	{key: "m", desc: "Toggle mouse capture (native select-and-copy)"},
	{key: "?", desc: "Toggle this help (from navigate mode)"},

	{section: "Chat", key: "Enter", desc: "Expand the latest tool record or reasoning (navigate mode)"},
	{key: "y", desc: "Copy the expanded record — or the latest reply — to the clipboard"},
	{key: "Y", desc: "Copy the whole conversation"},
	{key: "s", desc: "Suggest next steps from the conversation"},
	{key: "t", desc: "Toggle tool-run collapse"},
	{key: "Ctrl+r", desc: "Cycle reasoning effort"},

	{section: "Home", key: "n", desc: "New chat"},
	{key: "e", desc: "Export session"},
	{key: "p", desc: "Choose provider and model"},
	{key: "d", desc: "Delete the selected session (then y confirms, n cancels)"},

	{section: "Sessions", key: "Enter", desc: "Open the selected session"},
	{key: "n", desc: "New chat"},
	{key: "d", desc: "Delete the selected session (asks first)"},
	{key: "e", desc: "Export the selected session"},
	{key: "c", desc: "Copy the selected session's conversation"},
	{key: "r", desc: "Refresh the list"},

	{section: "Logs", key: "Enter", desc: "Open the full entry detail"},
	{key: "f", desc: "Cycle the level filter (all → warning+ → error+)"},
	{key: "d", desc: "Cycle the day filter"},
	{key: "x", desc: "Delete the selected entry"},
	{key: "X", desc: "Clear the diagnostics stream"},
	{key: "G", desc: "Jump to the newest entry and follow new entries"},

	{section: "Settings", key: "Enter/Space", desc: "Edit, toggle, or choose the setting"},
	{key: "←/→", desc: "Cycle a choice value"},
	{key: "r", desc: "Reload settings"},

	{section: "Commands", key: "/help", desc: "Show available commands"},
	{key: "/status", desc: "Show session status"},
	{key: "/clear", desc: "Clear chat history"},
	{key: "/export", desc: "Export session"},
	{key: "/compact", desc: "Compact the session to reduce token usage"},
	{key: "/quit", desc: "Exit application"},

	{section: "General", key: "Ctrl+p / :", desc: "Open the command palette (normal mode for :)"},
	{key: "Ctrl+c", desc: "Clear the draft, then quit"},
}

// panelWidth keeps the modal readable on huge screens and usable on
// small ones: capped at 76 columns, never wider than the terminal
// minus its frame.
func (h Help) panelWidth() int {
	w := h.width - 4
	if w > 76 {
		w = 76
	}
	if w < 20 {
		w = 20
	}
	return w
}

// View renders the help overlay, centered.
func (h Help) View() string {
	if h.width == 0 {
		return ""
	}

	hint := h.footerHint()
	hintPad := h.panelWidth() - 4 - lipgloss.Width(hint)
	if hintPad < 0 {
		hintPad = 0
	}
	hintRow := strings.Repeat(" ", hintPad) + hint

	outerMargin := 4
	if h.height <= 18 {
		outerMargin = 0
	}
	panelH := max(3, h.height-outerMargin-2)
	panel := PanelStyle.
		Width(h.panelWidth()).
		Height(panelH).
		Render(h.title() + h.viewport.View() + "\n" + hintRow)

	return placeOverlay(h.width, h.height, panel)
}

func (h Help) title() string {
	title := "Agent Harness — Keyboard Shortcuts"
	// Narrow panels drop the product prefix instead of wrapping the
	// title onto a second, ragged line that pushes the key map down.
	if lipgloss.Width(title)+2 > h.panelWidth()-4 {
		title = "Keyboard Shortcuts"
	}
	return HelpTitleStyle.Render(title) + "\n"
}

// footerHint picks the richest scroll/close hint that fits the panel's
// inner width, so the footer stays on one row on narrow panes.
func (h Help) footerHint() string {
	more := !h.viewport.AtBottom() && h.viewport.TotalLineCount() > h.viewport.Height
	inner := h.panelWidth() - 4
	candidates := []string{
		`"Esc" to close · "j"/"k" to scroll`,
		`"Esc" to close · "j"/"k" scroll`,
		`"Esc" close · "j"/"k" scroll`,
		`"Esc" close`,
	}
	if more {
		candidates = []string{
			`"Esc" to close · "j"/"k" scroll (more ↓)`,
			`"Esc" close · "j"/"k" scroll (more ↓)`,
			`"Esc" close · "j"/"k" (more ↓)`,
			`"Esc" close (more ↓)`,
		}
	}
	for _, c := range candidates {
		if lipgloss.Width(c) <= inner {
			return HelpDimStyle.Render(c)
		}
	}
	if more {
		return HelpDimStyle.Render(`"Esc" (more ↓)`)
	}
	return HelpDimStyle.Render(`"Esc"`)
}

// refresh rebuilds the scroller content for the current width.
func (h *Help) refresh() {
	h.viewport.SetContent(h.renderContent())
	h.viewport.GotoTop()
}

// renderContent lays out the key map for the current width: one line per
// binding when the terminal is wide enough for key and description to
// sit together, stacked key-over-description below that.
func (h *Help) renderContent() string {
	var b strings.Builder
	currentSection := ""

	// Wide layout aligns descriptions in one column; the column width is
	// the widest key in the map, measured by display width (the old
	// %-12s padded by bytes including ANSI codes, so it never aligned).
	keyCol := 0
	if h.panelWidth() >= 60 {
		for _, e := range helpSections {
			if w := lipgloss.Width(e.key); w > keyCol {
				keyCol = w
			}
		}
	}

	for _, e := range helpSections {
		if e.section != "" {
			if currentSection != "" {
				b.WriteString("\n")
			}
			b.WriteString(CategoryStyle.Render("  " + e.section))
			b.WriteString("\n")
			currentSection = e.section
		}
		// The section's first entry carries both the section name and a
		// binding: write its header, then fall through and render the row
		// (the old continue dropped Tab, Enter, /clear, ?, i, etc.).
		if e.key == "" {
			continue
		}
		if h.panelWidth() < 60 {
			// Narrow: description stacks under its key so nothing wraps
			// mid-sentence.
			b.WriteString("  " + HelpKeyStyle.Render(e.key))
			b.WriteString("\n")
			wrapped := strings.ReplaceAll(wrapText(e.desc, max(1, h.panelWidth()-10)), "\n", "\n      ")
			b.WriteString("      " + HelpDimStyle.Render(wrapped))
			b.WriteString("\n")
			continue
		}
		descW := max(1, h.panelWidth()-keyCol-8)
		indent := strings.Repeat(" ", keyCol+4)
		wrapped := strings.ReplaceAll(wrapText(e.desc, descW), "\n", "\n"+indent)
		b.WriteString("  " + HelpKeyStyle.Render(e.key) + strings.Repeat(" ", keyCol-lipgloss.Width(e.key)+2))
		b.WriteString(HelpDimStyle.Render(wrapped))
		b.WriteString("\n")
	}
	return b.String()
}
