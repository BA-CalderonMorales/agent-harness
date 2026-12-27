package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// settingsDetailLines is the fixed height of the focused-row detail
// panel (divider + label + rationale). It is subtracted from the pane
// height alongside the header and footer when budgeting the viewport;
// keep it in sync with View and settings_update.go.
const settingsDetailLines = 3

// View renders the settings.
//
// The list is a column of one-line rows with aligned values, so the eye
// scans labels, not prose. The rationale for the focused row lives in a
// dedicated panel below the list — never crammed under the row, where it
// pushed the list around and read as part of the option.
// syncViewport rebuilds the settings viewport content and persists YOffset so
// navigating back up from the bottom keeps the viewport steady instead of
// snapping back to 0 on every value-receiver View() call.
func (m *SettingsModel) syncViewport() {
	if len(m.settings) == 0 {
		m.pinnedCat = ""
		m.synced = false
		return
	}
	var settingsContent strings.Builder
	currentCat := ""
	cursorLine := make([]int, len(m.settings))
	rowEnd := make([]int, len(m.settings))
	headerLine := make([]int, len(m.settings))
	cursorRowLines := 1
	currentHeader := -1
	line := 0
	for i, setting := range m.settings {
		if setting.Category != "" && setting.Category != currentCat {
			if currentCat != "" {
				settingsContent.WriteString("\n")
				line++
			}
			currentCat = setting.Category
			currentHeader = line
			settingsContent.WriteString(SectionHeaderStyle.Render("  " + currentCat))
			settingsContent.WriteString("\n")
			line++
		}
		cursorLine[i] = line
		row := m.renderSetting(setting, i == m.cursor)
		rowLines := strings.Count(row, "\n") + 1
		if i == m.cursor {
			cursorRowLines = rowLines
		}
		line += rowLines
		rowEnd[i] = line
		headerLine[i] = currentHeader
		if setting.Category == "" {
			headerLine[i] = -1
		}
		settingsContent.WriteString(row)
		settingsContent.WriteString("\n")
	}

	content := settingsContent.String()
	m.viewport.SetContent(content)
	if m.cursor >= 0 && m.cursor < len(cursorLine) {
		totalLines := strings.Count(content, "\n") + 1
		maxOffset := totalLines - m.viewport.Height
		if maxOffset < 0 {
			maxOffset = 0
		}
		offset := m.viewport.YOffset
		rowStart := cursorLine[m.cursor]
		end := rowStart + cursorRowLines
		if rowStart < offset {
			offset = rowStart
		} else if end > offset+m.viewport.Height {
			offset = end - m.viewport.Height
		}
		if offset > maxOffset {
			offset = maxOffset
		}
		if offset < 0 {
			offset = 0
		}
		m.viewport.SetYOffset(offset)
	}
	m.pinnedCat = pinnedSection(m.settings, rowEnd, headerLine, m.viewport.YOffset)
	m.synced = m.width > 0
	m.syncedW = m.width
	m.syncedH = m.height
	m.syncedTheme = currentThemeGeneration()
}

func (m SettingsModel) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	if len(m.settings) == 0 {
		return RenderEmptyState(ViewPort{Width: m.width, Height: m.height}, EmptyState{
			Title:       "No Settings",
			Description: "Settings will appear here when available.",
			Actions: []ActionHint{
				{Key: "r", Desc: "Reload settings"},
			},
		})
	}

	// Rebuild when uninitialized, resized directly in tests, or after a theme switch.
	if !m.synced || m.syncedW != m.width || m.syncedH != m.height || m.syncedTheme != currentThemeGeneration() {
		m.syncViewport()
	}

	var b strings.Builder

	// Header (always visible, not in viewport). Its spacer line holds the
	// pinned section header: when the top visible row's own header has
	// scrolled above the window, the section name stays in view there.
	b.WriteString(strings.TrimSuffix(RenderHeader(HeaderConfig{
		Title:    "Settings",
		Subtitle: "Select a setting to see its effect",
		Count:    -1, // no count: 17 settings is noise, not signal
		Width:    m.width,
	}), "\n"))
	if m.pinnedCat != "" {
		b.WriteString(SectionHeaderStyle.Render("  " + m.pinnedCat))
	}
	b.WriteString("\n")

	// Render viewport (scrollable settings list). bubbles' viewport
	// does not end its output with a newline; without the terminator
	// the detail panel below concatenates onto the last padded row.
	b.WriteString(m.viewport.View())
	b.WriteString("\n")

	// Detail panel: the focused row's name and rationale, in one stable
	// place. Separated by a rule so it reads as context, not as part of
	// the highlighted option.
	b.WriteString(m.renderDetail())
	b.WriteString("\n")

	// Footer explains the action for the selected type.
	narrow := m.width < 76
	action := "Edit text"
	if narrow {
		action = "Edit"
	}
	if m.cursor >= 0 && m.cursor < len(m.settings) {
		switch m.settings[m.cursor].Type {
		case "connection":
			action = "Choose"
		case "bool":
			action = "Toggle"
		case "choice":
			if narrow {
				action = "Next"
			} else {
				action = "Next choice"
			}
		}
	}
	footerActions := []ActionHint{
		{Key: "↑/↓", Desc: "Move (wraps)"},
		{Key: "Enter/Space", Desc: action},
	}
	if narrow {
		footerActions = []ActionHint{
			{Key: "↑/↓", Desc: "Move"},
			{Key: "Enter", Desc: action},
		}
	}
	if m.cursor >= 0 && m.cursor < len(m.settings) && m.settings[m.cursor].Type == "choice" {
		desc := "Cycle choice"
		if narrow {
			desc = "Cycle"
		}
		footerActions = append(footerActions, ActionHint{Key: "←/→", Desc: desc})
	}
	footerActions = append(footerActions, ActionHint{Key: "r", Desc: "Reload"})
	if m.editing {
		footerActions = []ActionHint{
			{Key: "Enter", Desc: "Save"},
			{Key: "Esc", Desc: "Cancel"},
		}
		if m.editErr != "" {
			footerActions = append(footerActions, ActionHint{Key: "!", Desc: m.editErr})
		}
	}
	footer := strings.TrimPrefix(RenderFooter(footerActions), "\n")
	b.WriteString("\n" + ansi.Truncate(footer, max(0, m.width), "…"))

	return b.String()
}

// renderDetail renders the fixed-height detail panel for the focused
// row: a divider, the setting's name plus a short affordance hint, and
// its rationale clipped to one line. Always exactly settingsDetailLines
// rows so the list budget never drifts.
func (m SettingsModel) renderDetail() string {
	width := m.width
	if width < 12 {
		width = 12
	}
	rule := HelpDimStyle.Render(strings.Repeat("─", width))

	if m.cursor < 0 || m.cursor >= len(m.settings) {
		return rule + "\n\n"
	}
	s := m.settings[m.cursor]

	title := HelpKeyStyle.Render("  " + s.Label)
	if hint := settingActionHint(s); hint != "" {
		title += HelpDimStyle.Render("  ·  " + hint)
	}

	desc := s.Description
	if m.editing {
		desc = "Editing — Enter saves, Esc cancels."
	}
	if desc == "" {
		desc = "No description."
	}
	desc = clipLine(desc, width-4)

	return rule + "\n" + title + "\n" + HelpDimStyle.Render("  "+desc)
}

// settingActionHint names the keys that act on the focused row's type.
func settingActionHint(s Setting) string {
	switch s.Type {
	case "connection":
		return "enter to choose"
	case "bool":
		return "space toggles"
	case "choice":
		if n := len(distinctOptions(s.Options)); n > 1 {
			return fmt.Sprintf("←/→ cycles %d", n)
		}
		return ""
	default:
		return "enter to edit"
	}
}

// clipLine word-wraps s to width and keeps the first line, marking a
// truncation with an ellipsis. One line, always — the detail panel's
// height is fixed.
func clipLine(s string, width int) string {
	if width <= 1 {
		return ansi.Truncate(s, max(width, 0), "")
	}
	wrapped := ansi.Wordwrap(s, width, " ")
	if i := strings.IndexByte(wrapped, '\n'); i >= 0 {
		first := wrapped[:i]
		if lipgloss.Width(first) >= width {
			return ansi.Truncate(first, width, "…")
		}
		return first + "…"
	}
	return ansi.Truncate(wrapped, width, "…")
}

// renderSetting renders a single settings row. Rows are one line: the
// label in a fixed column, then the value (checkbox, current value, or
// the editor) with a compact position cue for choices.
func (m SettingsModel) renderSetting(setting Setting, selected bool) string {
	prefix := IndicatorUnselected
	if selected {
		prefix = IndicatorSelected
	}

	// Fixed label column wide enough for the 2-cell cursor prefix, the
	// longest label ("Session Directory" = 17 chars), and a 2-cell gap
	// before values. The field is rendered once for both states, and the
	// selected style is applied once to the whole line (the old code
	// styled the label and the value separately, so the selected style's
	// first padding shifted the selected value two columns right).
	const labelCol = 21
	labelField := lipgloss.NewStyle().Width(labelCol).Render(prefix + setting.Label)

	// Editing: the value is replaced by the input line.
	if selected && m.editing {
		return ListSelectedStyle.Render(labelField) + "\n" +
			fmt.Sprintf("    %s %s",
				HelpDimStyle.Render("→"),
				PromptStyle.Render(m.editBuf+"█"))
	}

	// For boolean settings, show checkbox
	if setting.Type == "bool" {
		checkbox := "[ ]"
		if setting.BoolValue {
			checkbox = "[x]"
		}
		if selected {
			return ListSelectedStyle.Render(labelField + "  " + checkbox)
		}
		return ListItemStyle.Render(labelField) + DataValue.Render(checkbox)
	}

	value := setting.Value
	if value == "" {
		value = "(empty)"
	}

	// Choice rows carry a compact position cue (‹2/9›) instead of
	// dumping every option inline — the options are discoverable by
	// cycling, and the cue keeps the value column aligned.
	pos := choicePosition(setting)
	cue := ""
	if pos != "" {
		cue = HelpDimStyle.Render("  " + pos)
	}

	// A value wider than the pane's value column is cut with an ellipsis
	// here instead of being hard-clipped mid-character by the frame.
	// Fixed row overhead: 2-cell style pad + 21-cell label field + 2 gap.
	if m.width > 0 {
		budget := m.width - 25
		if pos != "" {
			budget -= lipgloss.Width(pos) + 2
		}
		if budget < 1 {
			budget = 1
		}
		if lipgloss.Width(value) > budget {
			value = ansi.Truncate(value, budget, "…")
		}
	}

	if selected {
		return ListSelectedStyle.Render(labelField+"  "+value) + cue
	}
	return ListItemStyle.Render(labelField) + DataValue.Render(value) + cue
}

// choicePosition reports where the current value sits among a choice
// row's distinct options, e.g. "‹2/9›". Empty for non-choice rows or
// rows with no options to cycle.
func choicePosition(s Setting) string {
	if s.Type != "choice" {
		return ""
	}
	options := distinctOptions(s.Options)
	if len(options) == 0 {
		return ""
	}
	for i, o := range options {
		if o == s.Value {
			return fmt.Sprintf("‹%d/%d›", i+1, len(options))
		}
	}
	return fmt.Sprintf("‹?/%d›", len(options))
}
