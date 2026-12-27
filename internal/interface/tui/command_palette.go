package tui

import (
	"sort"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/interface/commands"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ---------------------------------------------------------------------------
// Command Palette — interactive slash command discovery and selection
// Triggered by typing "/" in chat input when empty
// ---------------------------------------------------------------------------

type commandInfo = commands.CommandInfo

type CommandInfo = commands.CommandInfo

// CommandPaletteModel is the interactive command palette
type CommandPaletteModel struct {
	viewport    viewport.Model
	ready       bool
	width       int
	height      int
	commands    []commandInfo
	filtered    []commandInfo
	cursor      int
	searchQuery string
	selected    *commandInfo
	showing     bool
}

// NewCommandPalette creates an empty command palette. The command list is
// populated exclusively by SetCommands (the app feeds it the live
// SlashRegistry metadata at boot); a hardcoded seed would drift from the
// registry and resurrect phantom commands.
func NewCommandPalette() CommandPaletteModel {
	m := CommandPaletteModel{
		commands: make([]commandInfo, 0),
		filtered: make([]commandInfo, 0),
		cursor:   0,
		showing:  false,
	}
	return m
}

// SetCommands updates the list of available commands in the palette dynamically.
func (m *CommandPaletteModel) SetCommands(cmds []CommandInfo) {
	m.commands = append([]CommandInfo(nil), cmds...)
	m.filtered = groupCommandsByCategory(m.commands)
	m.cursor = 0
}

// paletteCategoryOrder lists the palette's sections in reading order:
// everyday commands first, settings and system-level commands last.
var paletteCategoryOrder = []string{"Session", "Model", "Tools", "Git", "Output", "Settings", "System"}

// groupCommandsByCategory clusters commands by category so each header
// renders once and the list reads as sections instead of a repeated
// run of headers. The registry stays alphabetical; the palette is where
// grouping happens, and the order inside a group stays alphabetical.
func groupCommandsByCategory(cmds []commandInfo) []commandInfo {
	out := make([]commandInfo, len(cmds))
	copy(out, cmds)
	rank := func(cat string) int {
		for i, c := range paletteCategoryOrder {
			if c == cat {
				return i
			}
		}
		return len(paletteCategoryOrder)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := rank(out[i].Category), rank(out[j].Category)
		if ri != rj {
			return ri < rj
		}
		return out[i].Category < out[j].Category
	})
	return out
}

// modalSpec is the palette's frame description: View renders it and Open
// sizes the viewport from it, so the body can never overflow the frame.
func (m CommandPaletteModel) modalSpec() modalSpec {
	return modalSpec{
		title:          "Commands",
		hint:           "Type to filter, Enter to select.",
		footer:         "Up/Dn: navigate  Enter/Tab: select  Esc: cancel",
		preferredWidth: modalMaxWidth,
	}
}

// Open shows the command palette
func (m *CommandPaletteModel) Open(width, height int) {
	m.width = width
	m.height = height
	m.showing = true
	m.searchQuery = ""
	m.selected = nil
	m.filtered = groupCommandsByCategory(m.commands)
	m.cursor = 0

	spec := m.modalSpec()
	panelW := panelWidth(spec.preferredWidth, width)
	vpH := modalBodyRows(width, height, spec)
	if vpH < 1 {
		vpH = 1
	}

	if !m.ready {
		m.viewport = newViewport(modalInnerWidth(panelW), vpH)
		m.ready = true
	} else {
		m.viewport.Width = modalInnerWidth(panelW)
		m.viewport.Height = vpH
	}

	m.updateContent()
}

// Close hides the command palette
func (m *CommandPaletteModel) Close() {
	m.showing = false
	m.searchQuery = ""
}

// IsShowing returns whether the palette is visible
func (m CommandPaletteModel) IsShowing() bool {
	return m.showing
}

// SelectedCommand returns the chosen command (nil if none)
func (m CommandPaletteModel) SelectedCommand() *commandInfo {
	return m.selected
}

// Update handles key events for the palette.
// Returns (closed, cmd).
func (m *CommandPaletteModel) Update(msg tea.Msg) (closed bool, cmd tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		key := msg.String()
		// Vim nav keys act only while the search box is empty so users can
		// type commands containing j, k, g, G, or q (e.g. config, login, skills).
		empty := m.searchQuery == ""
		switch {
		case key == "esc" || (empty && key == "q"):
			m.Close()
			return true, nil
		case key == "enter":
			if len(m.filtered) > 0 && m.cursor < len(m.filtered) {
				m.selected = &m.filtered[m.cursor]
				m.Close()
				return true, nil
			}
		case key == "up" || key == "ctrl+p" || (empty && key == "k"):
			if m.cursor > 0 {
				m.cursor--
				m.updateContent()
			}
			return false, nil
		case key == "down" || key == "ctrl+n" || (empty && key == "j"):
			if m.cursor < len(m.filtered)-1 {
				m.cursor++
				m.updateContent()
			}
			return false, nil
		case key == "pgup":
			m.cursor -= 10
			if m.cursor < 0 {
				m.cursor = 0
			}
			m.updateContent()
			return false, nil
		case key == "pgdown":
			m.cursor += 10
			if m.cursor >= len(m.filtered) {
				m.cursor = len(m.filtered) - 1
			}
			if m.cursor < 0 {
				m.cursor = 0
			}
			m.updateContent()
			return false, nil
		case key == "home" || (empty && key == "g"):
			m.cursor = 0
			m.updateContent()
			return false, nil
		case key == "end" || (empty && key == "G"):
			m.cursor = len(m.filtered) - 1
			if m.cursor < 0 {
				m.cursor = 0
			}
			m.updateContent()
			return false, nil
		case key == "backspace":
			if len(m.searchQuery) > 0 {
				m.searchQuery = m.searchQuery[:len(m.searchQuery)-1]
				m.applyFilter()
			} else {
				m.Close()
				return true, nil
			}
		case key == "tab":
			if len(m.filtered) > 0 && m.cursor >= 0 && m.cursor < len(m.filtered) {
				m.selected = &m.filtered[m.cursor]
				m.Close()
				return true, nil
			}
		default:
			if len(key) == 1 {
				ch := key[0]
				if ch >= ' ' && ch <= '~' && ch != '/' {
					m.searchQuery += strings.ToLower(string(ch))
					m.applyFilter()
				}
			}
		}

	case tea.MouseMsg:
		m.viewport, cmd = m.viewport.Update(msg)
		return false, cmd
	}

	return false, cmd
}

func (m *CommandPaletteModel) applyFilter() {
	// Fresh backing array: m.filtered must never alias m.commands, or
	// the first keystroke's appends corrupt the source list (searching
	// "persona" duplicated the entry into itself). Grouping also keeps
	// the visible order aligned with the rendered category headers.
	source := m.commands
	if m.searchQuery != "" {
		query := strings.ToLower(m.searchQuery)
		source = make([]commandInfo, 0, len(m.commands))
		for _, cmd := range m.commands {
			if strings.Contains(strings.ToLower(cmd.Command), query) ||
				strings.Contains(strings.ToLower(cmd.Description), query) ||
				strings.Contains(strings.ToLower(cmd.Category), query) {
				source = append(source, cmd)
			}
		}
	}
	m.filtered = groupCommandsByCategory(source)
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.updateContent()
}

func (m *CommandPaletteModel) updateContent() {
	m.fitViewport()
	m.viewport.SetContent(m.buildContent())
	m.syncViewportToCursor()
}

// fitViewport sizes the viewport to the frame's body budget, capped to
// the rows the current list needs so the panel hugs its content like
// the other overlays instead of reserving a screen of blank rows.
func (m *CommandPaletteModel) fitViewport() {
	if m.width <= 0 || m.height <= 0 {
		return
	}
	spec := m.modalSpec()
	// Width first: row wrapping depends on it, and the row count decides
	// the height.
	m.viewport.Width = modalInnerWidth(panelWidth(spec.preferredWidth, m.width))

	want := len(strings.Split(strings.TrimRight(m.buildContent(), "\n"), "\n"))
	if budget := modalBodyRows(m.width, m.height, spec); want > budget {
		want = budget
	}
	if want < 1 {
		want = 1
	}
	m.viewport.Height = want
}

func (m *CommandPaletteModel) syncViewportToCursor() {
	visualLine := 0
	for i := 0; i < m.cursor && i < len(m.filtered); i++ {
		if i == 0 {
			visualLine++
		} else if m.filtered[i].Category != m.filtered[i-1].Category {
			// Blank spacer line + category header row.
			visualLine += 2
		}
		// Rows wrap on narrow panes; count the lines the row actually
		// renders so the cursor never scrolls under the window edge.
		visualLine += strings.Count(m.renderCommandLine(m.filtered[i], false), "\n") + 1
	}
	// Count the selected row's own category header and spacer too: the
	// loop above only sees lines before the row, so a cursor on the first
	// command of a category used to scroll two lines short.
	if m.cursor >= 0 && m.cursor < len(m.filtered) {
		if m.cursor == 0 {
			visualLine++
		} else if m.filtered[m.cursor].Category != m.filtered[m.cursor-1].Category {
			visualLine += 2
		}
	}

	// The frame owns the title and hint, so only the live search line
	// can sit above the first command row.
	headerLines := 0
	if m.searchQuery != "" {
		headerLines = 2
	}
	visualLine += headerLines

	if visualLine < m.viewport.YOffset {
		m.viewport.SetYOffset(visualLine)
	} else if visualLine >= m.viewport.YOffset+m.viewport.Height {
		m.viewport.SetYOffset(visualLine - m.viewport.Height + 1)
	}
}

// buildContent renders the scrollable body only: the frame owns the
// title and key hints, so they never scroll out of reach.
func (m CommandPaletteModel) buildContent() string {
	var b strings.Builder

	if m.searchQuery != "" {
		b.WriteString("Search: " + InfoStyle.Render(m.searchQuery) + "\n\n")
	}

	if len(m.filtered) == 0 {
		b.WriteString(HelpDimStyle.Render("No commands match your search."))
		return b.String()
	}

	currentCategory := ""
	for i, cmd := range m.filtered {
		if cmd.Category != currentCategory {
			currentCategory = cmd.Category
			if i > 0 {
				b.WriteString("\n")
			}
			b.WriteString(CategoryStyle.Render(currentCategory) + "\n")
		}
		b.WriteString(m.renderCommandLine(cmd, i == m.cursor) + "\n")
	}

	// Drop the trailing newline: a phantom final line made ScrollPercent
	// never reach 1, so the footer kept saying "(more ↓)" at the end.
	return strings.TrimRight(b.String(), "\n")
}

func (m CommandPaletteModel) renderCommandLine(cmd commandInfo, isSelected bool) string {
	// Equal-width markers and one shared gutter: a selected row must not
	// shift the columns of the command names and descriptions below it.
	// The highlight style is applied with no horizontal padding so its
	// padding cannot indent the selected row by two columns.
	const gutter = "  "
	indicator := IndicatorUnselected
	if isSelected {
		indicator = IndicatorSelected
	}

	cmdText := cmd.Command
	if cmd.Args != "" {
		cmdText += " " + HelpDimStyle.Render(cmd.Args)
	}
	desc := HelpDimStyle.Render(cmd.Description)

	availableWidth := m.viewport.Width
	if availableWidth < 1 {
		availableWidth = 1
	}
	cmdWidth := lipgloss.Width(cmdText)
	descWidth := lipgloss.Width(cmd.Description)

	// Single-line rows align descriptions in a column. Measure the padded
	// row, not just its text: the old check ignored the 25-column command
	// field, so descriptions were clipped off the right edge on narrow
	// panes. When the padded row cannot fit, stack the description under
	// the command and word-wrap it to the remaining width.
	maxCmdWidth := 25
	padWidth := max(0, maxCmdWidth-cmdWidth)
	paddedWidth := lipgloss.Width(gutter) + lipgloss.Width(indicator) + cmdWidth + padWidth + 2 + descWidth
	var line string
	if paddedWidth > availableWidth || availableWidth <= 20 {
		descW := max(8, availableWidth-lipgloss.Width(gutter)-6)
		descLines := strings.Split(fitBlock(descW, cmd.Description), "\n")
		line = gutter + indicator + cmdText + "\n" +
			gutter + "    " + HelpDimStyle.Render(strings.Join(descLines, "\n"+gutter+"    "))
	} else {
		padding := strings.Repeat(" ", padWidth)
		line = gutter + indicator + cmdText + padding + "  " + desc
	}
	if isSelected {
		return ListSelectedStyle.Padding(0, 0).Render(line)
	}
	return line
}

// paletteFooterHint returns a footer hint that fits the palette panel's
// inner width. The panel is viewport.Width wide minus its border and
// padding; the longest variant that still fits wins, so the footer never
// clips or wraps at narrow terminal widths.
func paletteFooterHint(panelWidth int, canScroll bool) string {
	inner := panelWidth - 4 // border (2) + padding (2)
	if inner < 10 {
		inner = 10
	}
	// Append a grammatical "more" marker instead of a bare " scroll"
	// suffix ("Esc: cancel scroll" read like a broken key name).
	suffixes := []string{""}
	if canScroll {
		// The bare arrow is the tightest scroll-aware marker: it still
		// fits beside "Esc/Enter" in a 26-column pane's 16-cell budget.
		suffixes = []string{"  (more ↓)", " (more↓)", " ↓"}
	}
	// Richest first: the loop returns the first variant that fits, so a
	// shortest-first list always returned the tersest hint no matter how
	// much room the panel had.
	candidates := []string{
		"Up/Dn: navigate  Enter/Tab: select  Esc: cancel",
		"Up/Dn:nav Enter/Tab:select Esc:cancel",
		"Up/Dn:nav Enter:select",
		"Esc/Enter",
	}
	for _, base := range candidates {
		for _, suffix := range suffixes {
			if lipgloss.Width(base+suffix) <= inner {
				return HelpDimStyle.Render(base + suffix)
			}
		}
	}
	return HelpDimStyle.Render(candidates[len(candidates)-1])
}

// View renders the command palette through the shared modal frame.
func (m CommandPaletteModel) View(width, height int) string {
	if !m.ready || !m.showing {
		return ""
	}

	spec := m.modalSpec()
	spec.footer = paletteFooterHint(modalInnerWidth(panelWidth(spec.preferredWidth, width)), m.viewport.ScrollPercent() < 1.0)
	spec.items = []modalItem{modalTextItem(m.viewport.View())}
	spec.cursor = -1
	return renderModal(width, height, spec)
}
