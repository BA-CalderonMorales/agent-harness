package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Tool run collapsing: a long-horizon agent turn fires dozens of
// near-identical tool calls, and the flat renderer's wall of
// "✓ bash ..." lines is the #4 reading-pain. Consecutive finalized tool
// messages of the same tool within one turn collapse into a single count
// line ("✓ bash (3) · read (5) — 12s"). Safety guards (non-negotiable):
// an error (or any non-final status) never folds, a running tool renders
// on its own line, and runs never merge across turn boundaries.

// toolRunIsCollapsible reports whether a tool message can participate in
// a collapsed run: only finalized success/complete states. Errors,
// pending/approval states, and running tools force their line visible.
func toolRunIsCollapsible(msg ChatMessage) bool {
	if msg.Role != "tool" {
		return false
	}
	return msg.ToolStatus == ToolStatusSuccess || msg.ToolStatus == ToolStatusComplete
}

// ToggleToolsCollapsed flips the tool-run collapse rendering ('t' key in
// normal mode). Collapsed by default: the wall is the pain, not the
// collapse.
func (m *ChatModel) ToggleToolsCollapsed() {
	m.toolsCollapsed = !m.toolsCollapsed
	m.refreshViewportWithFollow(false)
}

// ToolsCollapsed reports the current collapse state (for tests).
func (m ChatModel) ToolsCollapsed() bool {
	return m.toolsCollapsed
}

// renderToolRunAt renders a collapsed run as a codex-style group: one
// header line per display name present in the run ("✓ Shell"), with
// each call indented beneath it as a sub-list row ("$ git status" or
// the call's detail). Timestamps stay on the header; each sub-row
// carries its status glyph; the run's duration is right-aligned on the
// header (goal 0.3.28 Task 4.1/4.5/4.6).
// collapsedRunPreviewRows is how many successful calls a collapsed group
// lists below its header. Longer runs end with a "… N more calls" row;
// clicking the run or pressing 't' unfolds every call. Error and running
// calls are never hidden by the preview.
const collapsedRunPreviewRows = 3

// toolRunHeaderGlyph picks a group header glyph from member status: one
// error marks the group failed, one running call marks it active, else
// the group is done. A pending call renders the empty circle.
func toolRunHeaderGlyph(msgs []ChatMessage) (string, lipgloss.Style) {
	glyph, style := "✓", ToolDoneStyle
	for _, msg := range msgs {
		switch msg.ToolStatus {
		case ToolStatusError:
			return "✗", ToolErrorStyle
		case ToolStatusRunning:
			glyph, style = "→", ToolRunningStyle
		case ToolStatusPending:
			glyph, style = "○", ToolCallStyle
		}
	}
	return glyph, style
}

// toolRunPreviewAt renders one group's sub-rows in a collapsed run: up
// to collapsedRunPreviewRows successful calls, every error or running
// call, and a count of hidden calls. With folding off it returns every
// call's rows.
func (m ChatModel) toolRunPreviewAt(msgs []ChatMessage, width int) ([]string, int) {
	var rows []string
	hidden := 0
	shownSuccess := 0
	for _, msg := range msgs {
		glyph, style := toolRunRowGlyph(msg.ToolStatus)
		if m.toolsCollapsed && toolRunIsCollapsible(msg) {
			if shownSuccess >= collapsedRunPreviewRows {
				hidden++
				continue
			}
			shownSuccess++
		}
		for _, line := range m.toolGroupRowsAt(msg, width) {
			rows = append(rows, style.Render(glyph)+" "+line)
		}
	}
	return rows, hidden
}

// toolRunRowGlyph maps one call's status to its sub-row glyph and style.
func toolRunRowGlyph(status ToolStatus) (string, lipgloss.Style) {
	switch status {
	case ToolStatusRunning:
		return "→", ToolRunningStyle
	case ToolStatusError:
		return "✗", ToolErrorStyle
	case ToolStatusPending:
		return "○", ToolCallStyle
	default:
		return "✓", ToolDoneStyle
	}
}

// renderToolRunAt renders the collapsed run for a width budget —
// nested runs live inside the response bubble.
func (m ChatModel) renderToolRunAt(run []ChatMessage, width int) string {
	// Group consecutive sub-list rows under one header per display
	// name, preserving call order: Grep → "Grep" header + its calls,
	// then Read → "Read File" header + its calls.
	type group struct {
		name  string
		start time.Time
		msgs  []ChatMessage
	}
	compactWeb := m.toolsCollapsed && len(run) > 1
	var groups []*group
	var current *group
	for _, msg := range run {
		compactWeb = compactWeb && msg.ToolName == "web_fetch" && toolRunIsCollapsible(msg)
		// Normalize through the display-name mapping so every entry
		// path (registry UserFacingName like "ls", ToolExecutingMsg,
		// session reload) classifies under the same group header —
		// directory reads stay distinct from shell execution.
		name := getToolDisplayName(msg.ToolName)
		if current == nil || current.name != name {
			current = &group{name: name, start: msg.ToolStartedAt}
			if current.start.IsZero() {
				current.start = msg.Timestamp
			}
			groups = append(groups, current)
		}
		current.msgs = append(current.msgs, msg)
	}

	first := run[0]
	// Span: first start to last settle. Messages carry per-call elapsed
	// times when the live path filled them; tests (and legacy data) only
	// set timestamps, so fall back to the timestamp span.
	start := first.ToolStartedAt
	if start.IsZero() {
		start = first.Timestamp
	}
	end := run[len(run)-1].Timestamp
	if last := run[len(run)-1]; !last.ToolStartedAt.IsZero() && last.ToolElapsed > 0 {
		end = last.ToolStartedAt.Add(last.ToolElapsed)
	}
	span := end.Sub(start)

	var b strings.Builder
	for gi, g := range groups {
		if gi > 0 {
			b.WriteString("\n")
		}
		dur := ""
		if gi == len(groups)-1 {
			dur = ToolTimeStyle.Render(formatElapsed(span))
		}
		if compactWeb && len(groups) == 1 {
			summary := fmt.Sprintf("%s %d pages fetched · %s", ToolDoneStyle.Render("✓"), len(run), dur)
			// Esc cancels an active turn before it can open the details; only
			// advertise the shortcut once the turn is idle.
			if !m.turnInFlight() {
				summary += " · Esc then t for details"
			}
			return ansi.Truncate(summary, width, "…")
		}
		glyph, style := toolRunHeaderGlyph(g.msgs)
		left := fmt.Sprintf("%s %s %s",
			ToolTimeStyle.Render(g.start.Format("15:04:05")),
			style.Render(glyph),
			g.name,
		)
		if len(g.msgs) > 1 && width >= 36 {
			left += ToolTimeStyle.Render(fmt.Sprintf(" · %d calls", len(g.msgs)))
		}
		// The caret is the affordance, not the record: muted, like the
		// single-row path. The short tag is not here — it rides on the
		// expanded record (renderToolExpansion), where the join key into
		// Logs actually means something.
		left = ToolTimeStyle.Render(expandCaret(false)) + " " + left
		if dur != "" {
			pad := width - lipgloss.Width(left) - lipgloss.Width(dur) - 2
			if pad < 2 {
				pad = 2
			}
			b.WriteString(left + strings.Repeat(" ", pad) + dur)
		} else {
			b.WriteString(left)
		}
		// Indented preview of the calls beneath the header. Rows stay
		// compact, and a long burst ends with a count instead of filling
		// the pane; unfolding (click or 't') shows every call.
		rows, hidden := m.toolRunPreviewAt(g.msgs, width)
		for _, row := range rows {
			b.WriteString("\n")
			b.WriteString(" " + indentBlock(row))
		}
		if hidden > 0 {
			hint := fmt.Sprintf("… %d more call%s", hidden, plural(hidden))
			b.WriteString("\n  " + HelpDimStyle.Render(ansi.Truncate(hint, max(1, width-4), "…")))
		}
	}
	return b.String()
}

// toolGroupRows renders the sub-list rows for one tool call within a
// group: codex-style summary rows — shell-like tools show `$ <command>`,
// todo shows its checklist, everything else shows the detail target.
// Rows truncate to the run's width budget (width minus the group
// indent): a sub-row wider than its line wraps inside the bubble and
// shifts every row below it (goal 0.3.29 Task 3b).
func (m ChatModel) toolGroupRowsAt(msg ChatMessage, width int) []string {
	if rows := m.todoChecklistRows(msg); rows != nil {
		return rows
	}
	detail := cleanToolDetail(msg.ToolDetail)
	if detail == "" {
		detail = msg.ToolName
	}
	// Reserve for the indent, status glyph and spaces the group
	// renderer prepends.
	prefix := ""
	if msg.ToolName == "bash" || msg.ToolName == "BashTool" {
		prefix = "$ "
	}
	budget := max(0, width-6)
	return []string{ansi.Truncate(prefix+detail, budget, "…")}
}

// todoChecklistRows renders a todo-list tool call as a visible
// checklist (goal 0.3.28 Task 4.4): each todo becomes an indented
// checkbox row — ✓ done, → in-progress, ○ pending. Returns nil when
// the message is not a todo call or its input carries no todos.
func (m ChatModel) todoChecklistRows(msg ChatMessage) []string {
	if msg.ToolName != "todo_write" && msg.ToolName != "todo" && msg.ToolName != "TodoTool" {
		return nil
	}
	if msg.ToolInputJSON == "" {
		return nil
	}
	var input struct {
		Todos []struct {
			Text   string `json:"text"`
			Status string `json:"status"`
		} `json:"todos"`
	}
	if err := json.Unmarshal([]byte(msg.ToolInputJSON), &input); err != nil {
		return nil
	}
	if len(input.Todos) == 0 {
		return nil
	}
	rows := make([]string, 0, len(input.Todos))
	for _, td := range input.Todos {
		if td.Text == "" {
			continue
		}
		switch td.Status {
		case "completed", "done":
			rows = append(rows, ToolDoneStyle.Render("✓")+" "+td.Text)
		case "in_progress", "active":
			rows = append(rows, ToolRunningStyle.Render("→")+" "+td.Text)
		case "cancelled":
			// A step the agent decided not to take stays visible: a plan
			// that silently drops an item is a plan the reader cannot
			// trust.
			rows = append(rows, HelpDimStyle.Render("✗")+" "+HelpDimStyle.Render(td.Text))
		default:
			rows = append(rows, HelpDimStyle.Render("○")+" "+td.Text)
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return rows
}
