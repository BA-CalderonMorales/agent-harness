package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// View renders the Projects tab with a responsive 2-column layout on wide panes.
func (m ProjectsModel) View() string {
	if m.width == 0 {
		return "Loading..."
	}
	header := RenderHeader(HeaderConfig{
		Title:    "Projects",
		Subtitle: "Group related chats without moving session files",
		Count:    len(m.projects),
		Width:    m.width,
	})
	bodyH := max(4, m.height-4)

	if len(m.projects) == 0 && m.inputMode == projectInputNone {
		empty := RenderEmptyState(ViewPort{Width: m.width, Height: bodyH}, EmptyState{
			Title:       "No Projects",
			Description: "Create a project to organize recent chats (deleting a project keeps all session files).",
			Actions:     []ActionHint{{Key: "n", Desc: "New project"}, {Key: "2", Desc: "Open Chat"}},
		})
		return clipToWidth(header+empty, m.width)
	}

	var body string
	if len(m.projects) == 0 {
		body = RenderEmptyState(ViewPort{Width: m.width, Height: bodyH}, EmptyState{
			Title:       "Create Project",
			Description: "Type a project name below and press Enter to save.",
		})
	} else if m.width >= 88 {
		leftW := m.width * 40 / 100
		rightW := m.width - leftW - 3
		left := m.renderProjectList(leftW, bodyH)
		right := m.renderProjectDetail(rightW, bodyH)
		div := lipgloss.NewStyle().Foreground(ColorBorder).Render("│")
		lLines := strings.Split(left, "\n")
		rLines := strings.Split(right, "\n")
		rows := make([]string, bodyH)
		for i := 0; i < bodyH; i++ {
			l, r := "", ""
			if i < len(lLines) {
				l = lLines[i]
			}
			if i < len(rLines) {
				r = rLines[i]
			}
			l = ansi.Truncate(l, leftW, "…")
			if pad := leftW - lipgloss.Width(l); pad > 0 {
				l += strings.Repeat(" ", pad)
			}
			rows[i] = l + " " + div + " " + ansi.Truncate(r, rightW, "…")
		}
		body = strings.Join(rows, "\n")
	} else {
		if m.paneFocus == 1 && len(m.projects) > 0 {
			body = m.renderProjectDetail(m.width, bodyH)
		} else {
			body = m.renderProjectList(m.width, bodyH)
		}
	}

	footer := m.renderProjectsFooter()
	return clipToWidth(header+body+"\n"+footer, m.width)
}

func (m ProjectsModel) renderProjectList(width, maxRows int) string {
	lines := []string{HeaderSecondary.Render("  Projects")}
	for i, p := range m.projects {
		if len(lines) >= maxRows {
			break
		}
		prefix := IndicatorUnselected
		style := ListItemStyle
		if i == m.projCursor && m.paneFocus == 0 {
			prefix = IndicatorSelected
			style = ListSelectedStyle
		}
		label := fmt.Sprintf("%s%s (%d)", prefix, SanitizeTerminalText(p.Name), len(p.Sessions))
		lines = append(lines, style.Render(ansi.Truncate(label, max(4, width-4), "…")))
	}
	return strings.Join(lines, "\n")
}

func (m ProjectsModel) renderProjectDetail(width, maxRows int) string {
	if len(m.projects) == 0 {
		return ""
	}
	p := m.projects[m.projCursor]
	lines := []string{HeaderSecondary.Render("  " + SanitizeTerminalText(p.Name))}
	if p.Description != "" {
		lines = append(lines, HelpDimStyle.Render("  "+ansi.Truncate(SanitizeTerminalText(p.Description), max(6, width-4), "…")))
	}
	lines = append(lines, "")
	if len(p.Sessions) == 0 {
		lines = append(lines, HelpDimStyle.Render("  No chats filed here yet. Press c to start one or /project add."))
		return strings.Join(lines, "\n")
	}
	for i, s := range p.Sessions {
		if len(lines) >= maxRows {
			break
		}
		prefix := IndicatorUnselected
		style := ListItemStyle
		if i == m.sessCursor && m.paneFocus == 1 {
			prefix = IndicatorSelected
			style = ListSelectedStyle
		}
		title := s.Title
		if title == "" {
			title = s.ID[:min(8, len(s.ID))]
		}
		row := fmt.Sprintf("%s%s · %d turns", prefix, SanitizeTerminalText(title), s.Turns)
		lines = append(lines, style.Render(ansi.Truncate(row, max(4, width-4), "…")))
	}
	return strings.Join(lines, "\n")
}

func (m ProjectsModel) renderProjectsFooter() string {
	if m.inputMode != projectInputNone {
		label := "New project: "
		if m.inputMode == projectInputRename {
			label = "Rename project: "
		} else if m.inputMode == projectInputDescribe {
			label = "Description: "
		}
		return ansi.Truncate("  "+InfoStyle.Render(label)+m.inputBuf+"▏"+HelpDimStyle.Render("  (Enter save · Esc cancel)"), m.width, "…")
	}
	if m.confirmingDelete && len(m.projects) > 0 {
		hints := []ActionHint{
			{Key: "y", Desc: fmt.Sprintf("Delete %q (keeps chats)", m.projects[m.projCursor].Name)},
			{Key: "n/Esc", Desc: "Cancel"},
		}
		return ansi.Truncate(strings.TrimPrefix(RenderCompactFooter(hints), "\n"), m.width, "…")
	}
	hints := []ActionHint{
		{Key: "n", Desc: "New"},
		{Key: "c", Desc: "New chat"},
		{Key: "r", Desc: "Rename"},
		{Key: "e", Desc: "Desc"},
		{Key: "d", Desc: "Delete"},
		{Key: "u", Desc: "Unfile"},
		{Key: "Tab", Desc: "Pane"},
	}
	return ansi.Truncate(strings.TrimPrefix(RenderCompactFooter(hints), "\n"), m.width, "…")
}
