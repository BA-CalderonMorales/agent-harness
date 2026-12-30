package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// View renders the sessions list.
func (m SessionsModel) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	if m.loading {
		return RenderLoading(ViewPort{Width: m.width, Height: m.height}, "Loading sessions...")
	}

	if len(m.sessions) == 0 {
		if m.unreadableCount > 0 {
			return RenderEmptyState(ViewPort{Width: m.width, Height: m.height}, EmptyState{
				Title:       "Sessions unavailable",
				Description: unreadableSessionWarning(m.unreadableCount),
				Actions:     []ActionHint{{Key: "r", Desc: "Refresh"}},
			})
		}
		return RenderEmptyState(ViewPort{Width: m.width, Height: m.height}, EmptyState{
			Title:       "No Sessions",
			Description: "Start chatting to create your first session.",
			Actions: []ActionHint{
				{Key: "2", Desc: "Open Chat"},
				{Key: "r", Desc: "Refresh"},
			},
		})
	}

	var b strings.Builder

	// Header (consistent with Settings view)
	b.WriteString(RenderHeader(HeaderConfig{
		Title:    "Sessions",
		Subtitle: "Open a session or start a new chat",
		Count:    len(m.sessions),
		Width:    m.width,
	}))

	// Content area height (subtract header height)
	contentHeight := m.height - 2
	if contentHeight < 6 {
		contentHeight = 6
	}

	// Pinned list header (title + optional notice/warning).
	var headB strings.Builder
	headB.WriteString(ListTitleStyle.Render("  All Sessions"))
	if m.notice != "" {
		noticeStyle := InfoStyle
		if m.noticeType == "error" {
			noticeStyle = ErrorStyle
		}
		headB.WriteString("\n" + noticeStyle.Render("  "+m.notice))
	}
	if m.unreadableCount > 0 {
		headB.WriteString("\n" + WarningStyle.Render("  "+unreadableSessionWarning(m.unreadableCount)))
	}
	headStr := headB.String()

	// List footer
	footerHints := []ActionHint{
		{Key: "↑/↓", Desc: "Navigate"},
		{Key: "Enter", Desc: "Select"},
		{Key: "n", Desc: "New"},
		{Key: "d", Desc: "Delete"},
		{Key: "e", Desc: "Export"},
		{Key: "c", Desc: "Copy"},
		{Key: "r", Desc: "Refresh"},
	}
	if m.confirmingDelete {
		title := "(untitled)"
		if m.deleteTargetIdx >= 0 && m.deleteTargetIdx < len(m.sessions) {
			t := m.sessions[m.deleteTargetIdx].Title
			if t != "" {
				title = t
			}
		}
		footerHints = []ActionHint{
			{Key: "y", Desc: fmt.Sprintf("Delete %q?", title)},
			{Key: "n/Esc", Desc: "Cancel"},
		}
	}

	renderListPane := func(width int) string {
		headRendered := lipgloss.NewStyle().Width(width).Render(headStr)
		headLines := lipgloss.Height(headRendered)
		rawFooter := strings.TrimPrefix(RenderCompactFooterWrapped(footerHints, width), "\n")
		footerRendered := lipgloss.NewStyle().Width(width).Render(rawFooter)
		footerLines := lipgloss.Height(footerRendered)
		// Keep a blank spacer between header and rows when height permits.
		spacer := "\n\n"
		spacerLines := 1
		vpH := contentHeight - headLines - spacerLines - footerLines
		if vpH < 2 {
			spacer = "\n"
			spacerLines = 0
			vpH = contentHeight - headLines - footerLines
		}
		// On very short panes where a wrapped footer squeezes the list below
		// two rows, condense to one essential truncated line so rows stay visible.
		if vpH < 2 && len(m.sessions) >= 2 && contentHeight-headLines-1 >= 2 {
			short := []ActionHint{{Key: "↑/↓", Desc: "Move"}, {Key: "Enter", Desc: "Open"}}
			if m.confirmingDelete {
				short = []ActionHint{{Key: "y", Desc: "Delete"}, {Key: "n", Desc: "Cancel"}}
			}
			footerRendered = ansi.Truncate(strings.TrimPrefix(RenderCompactFooter(short), "\n"), width, "…")
			footerLines = 1
			vpH = contentHeight - headLines - footerLines
		}
		if vpH < 1 {
			vpH = 1
		}
		rows := make([]string, len(m.sessions))
		for i, session := range m.sessions {
			rows[i] = m.renderSessionItem(session, i == m.cursor, width)
		}
		vp := m.viewport
		vp.Width = width
		vp.Height = vpH
		vp.SetContent(strings.Join(rows, "\n"))
		syncSessionsViewport(&vp, m.cursor)
		// Keep the footer pinned below the scrollable viewport so delete
		// confirmation prompts and hints can never be clipped off-screen.
		return headRendered + spacer + vp.View() + "\n" + footerRendered
	}

	// Single-pane full width layout on mobile
	if isMobilePane(m.width) {
		b.WriteString(renderListPane(m.width))
		return b.String()
	}

	// Two-pane layout on desktop
	listW, detailW := sessionsPaneWidths(m.width)
	listContent := renderListPane(listW)

	// Render detail
	detailContent := ""
	if m.cursor >= 0 && m.cursor < len(m.sessions) {
		detailStr := m.renderSessionDetail(m.sessions[m.cursor], detailW)
		detailHeight := max(1, contentHeight-2)
		detailContent = DetailPanelStyle.Width(detailW).Height(detailHeight).Render(detailStr)
	}

	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, listContent, detailContent))

	return b.String()
}

func (m SessionsModel) renderSessionItem(session SessionInfo, selected bool, width int) string {
	prefix := IndicatorUnselected
	style := ListItemStyle

	if selected {
		prefix = IndicatorSelected
		style = ListSelectedStyle
	}

	// Build label: title (or id) plus how long ago it moved — the
	// field that actually tells two sessions apart.
	label := session.Title
	if label == "" {
		r := []rune(session.ID)
		if len(r) > 8 {
			r = r[:8]
		}
		label = fmt.Sprintf("Session %s", string(r))
	}
	if session.ProjectName != "" {
		label = fmt.Sprintf("[%s] %s", SanitizeTerminalText(session.ProjectName), label)
	}
	age := RelativeTime(session.UpdatedAt)

	// Status indicator. The active session gets the active marker, not
	// "[running]" — an idle open session is not executing anything.
	status := StatusNeutral
	if session.IsActive {
		status = StatusActive
	}
	statusStr := RenderStatusBadge(status)

	// Row budget. The list styles pad two cells per side and the prefix
	// leads the row; neither is optional, so they come out of the pane
	// first. The age and the status badge are: a pane too narrow to afford
	// them drops them from the tail inwards rather than rendering past the
	// edge, where the frame clip would cut a field in half. The label takes
	// whatever is left, and nothing at all when nothing is left.
	chrome := 4 + lipgloss.Width(prefix)
	ageCell := 1 + lipgloss.Width(age)
	statusCell := 0
	if statusStr != "" {
		statusCell = 1 + lipgloss.Width(statusStr)
	}

	// Drop optional metadata from the tail inwards until the fixed parts
	// fit. A hard-coded label floor cannot do this: any floor above the
	// real remainder renders the row wider than its pane.
	avail := width - chrome - ageCell - statusCell
	if avail < 0 {
		statusStr = ""
		avail = width - chrome - ageCell
	}
	if avail < 0 {
		ageCell = 0
		avail = width - chrome
	}

	switch {
	case avail <= 0:
		label = ""
	case lipgloss.Width(label) > avail:
		label = ansi.Truncate(label, avail, "…")
	}

	row := prefix + label
	if ageCell > 0 {
		row += " " + HelpDimStyle.Render(age)
	}
	if statusStr != "" {
		row += " " + statusStr
	}

	return style.Render(row)
}

func (m SessionsModel) renderSessionDetail(session SessionInfo, width int) string {
	var b strings.Builder
	valW := max(8, width-22)

	b.WriteString(HeaderSecondary.Render("Session Details"))
	b.WriteString("\n\n")

	// Put the decision to resume ahead of internal identifiers. Keep
	// prompt contents private even when displaying a session list.
	title, model := session.Title, session.Model
	if title == "" {
		title = "(untitled)"
	}
	if model == "" {
		model = "(default)"
	}
	field := func(label, value string) {
		b.WriteString(RenderField(label, ansi.Truncate(value, valW, "…")))
		b.WriteByte('\n')
	}
	field("Title", title)
	field("Model", model)
	field("Activity", fmt.Sprintf("%d message%s · %d turn%s", session.MessageCount, plural(session.MessageCount), session.Turns, plural(session.Turns)))
	if !session.UpdatedAt.IsZero() {
		field("Updated", session.UpdatedAt.Local().Format("Jan 2, 2006 · 15:04"))
	}
	if !session.CreatedAt.IsZero() {
		field("Started", session.CreatedAt.Local().Format("Jan 2, 2006 · 15:04"))
	}
	field("ID", session.ID)
	return b.String()
}

// sessionsPaneWidths gives the list pane room for the timestamp, short ID,
// relative age, and active marker on desktop widths without squeezing the
// detail pane past a full UUID.
func sessionsPaneWidths(totalWidth int) (listWidth, detailWidth int) {
	if totalWidth < 96 {
		return TwoPaneWidths(totalWidth)
	}
	listWidth = min(44, totalWidth-58)
	detailWidth = totalWidth - listWidth - 2
	return listWidth, detailWidth
}
