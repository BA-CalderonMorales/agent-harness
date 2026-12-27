package tui

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// LogsModel renders the diagnostics stream as its own tab: a Splunk-like
// table of leveled entries — time, level, site, message — with a table
// header, a selectable cursor, and a detail modal for the full entry
// (long messages and stacks are truncated in the table, never in the
// modal). Desktop and tablet are the primary surfaces: click opens the
// detail; the cursor + Enter path carries small screens where a thumb
// cannot tap a row.

// logsMaxHeight caps the visible scroll rows; the viewport keeps the
// full history, the pane just shows a window of it.
const logsMaxHeight = 20

// logsHeaderRows are the screen rows above the table body: the app
// frame's top border (1), the tab bar (padding row, label row, border
// row), the page header (title + blank) and the column header row.
// Click math uses it to map a screen row to a table row.
const logsHeaderRows = 1 + 6

// LogEntryMsg delivers a diagnostics entry from the stream (the diag
// sink forwards through the App's drop-safe channel).
type LogEntryMsg struct {
	Entry diag.Entry
}

// levelFilter cycles: everything, warning and up, error and up.
var levelFilters = []struct {
	name   string
	minLvl int
}{{"all", 0}, {"warning+", 1}, {"error+", 2}}

const dayKeyFormat = "2006-01-02"

// distinctDays lists the local calendar days present in the stream,
// newest first — the day filter cycles over exactly these.
func distinctDays(entries []diag.Entry) []string {
	seen := map[string]bool{}
	var keys []string
	for _, e := range entries {
		key := e.Timestamp.Local().Format(dayKeyFormat)
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for i, j := 0, len(keys)-1; i < j; i, j = i+1, j-1 {
		keys[i], keys[j] = keys[j], keys[i]
	}
	return keys
}

func levelRank(level string) int {
	switch level {
	case diag.LevelInfo:
		return 0
	case diag.LevelWarning:
		return 1
	case diag.LevelError, diag.LevelPanic:
		return 2
	}
	return 0
}

type LogsModel struct {
	width        int
	height       int
	viewport     viewport.Model
	focused      bool
	filter       int
	entries      []diag.Entry
	visible      []diag.Entry // filtered rows, index = table row
	cursor       int          // selected row in visible
	detail       *diag.Entry  // non-nil: the detail modal is open
	detailScroll int          // detail modal scroll offset
	dayIdx       int          // 0: all days, else dayKeys[dayIdx-1]
	dayKeys      []string     // distinct local days in entries, newest first
	follow       bool         // live tail armed by G: new entries keep the newest row selected
}

// NewLogsModel creates a new logs view model.
func NewLogsModel() LogsModel {
	return LogsModel{viewport: newViewport(80, 10)}
}

// Focus marks the logs view as the keyboard owner.
func (m *LogsModel) Focus() { m.focused = true }

// Blur releases the keyboard.
func (m *LogsModel) Blur() { m.focused = false }

// AppendEntry adds a diagnostics entry and follows the tail.
func (m *LogsModel) AppendEntry(e diag.Entry) {
	if e.Seq == 0 {
		e.Seq = diag.AllocateSeq()
	}
	// Log lines carry command output and model text; they render in the
	// pane, so they get the same terminal filter.
	e.Message = SanitizeTerminalText(e.Message)
	e.Detail = sanitizeTerminalLines(e.Detail)
	e.Stack = sanitizeTerminalLines(e.Stack)
	m.entries = append(m.entries, e)
	m.refresh()
}

// OpenDetail exposes the detail modal for tests and click handling.
func (m LogsModel) DetailOpen() bool { return m.detail != nil }

// syncHeight sizes the scroll window from the pane height: header (3)
// and footer (2) are reserved, the rest scrolls the stream.
func (m *LogsModel) syncHeight() {
	h := m.height - 5
	if h > logsMaxHeight {
		h = logsMaxHeight
	}
	if h < 3 {
		h = 3
	}
	m.viewport.Height = h
}

// refresh rebuilds the filtered table and keeps the cursor row in view.
func (m *LogsModel) refresh() {
	m.dayKeys = distinctDays(m.entries)
	if m.dayIdx > len(m.dayKeys) {
		// Deleted or aged-out entries can retire a day.
		m.dayIdx = 0
	}
	minRank := levelFilters[m.filter].minLvl
	m.visible = m.visible[:0]
	for _, e := range m.entries {
		if levelRank(e.Level) < minRank {
			continue
		}
		if m.dayIdx > 0 && e.Timestamp.Local().Format(dayKeyFormat) != m.dayKeys[m.dayIdx-1] {
			continue
		}
		m.visible = append(m.visible, e)
	}
	if m.cursor >= len(m.visible) {
		m.cursor = len(m.visible) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.follow && len(m.visible) > 0 {
		m.cursor = len(m.visible) - 1
	}
	var b strings.Builder
	for i, e := range m.visible {
		row := m.tableRow(e)
		if i == m.cursor {
			// The ▸ marker carries the selection on themes where the
			// highlight background blends into the page background —
			// the marker is the load-bearing cue, the style the bonus.
			// Drop horizontal padding so columns stay aligned with the
			// header and unselected rows as the cursor moves.
			b.WriteString(ListSelectedStyle.Padding(0, 0).Render("▸ " + row))
		} else {
			b.WriteString(m.rowStyle(e)("  " + row))
		}
		b.WriteString("\n")
	}
	m.viewport.SetContent(b.String())
	m.scrollToCursor()
}

// scrollToCursor keeps the selected row inside the viewport window.
func (m *LogsModel) scrollToCursor() {
	if len(m.visible) == 0 {
		return
	}
	if m.cursor < m.viewport.YOffset {
		m.viewport.SetYOffset(m.cursor)
	} else if m.cursor >= m.viewport.YOffset+m.viewport.Height {
		m.viewport.SetYOffset(m.cursor - m.viewport.Height + 1)
	}
}

func (m *LogsModel) tableHeader() string {
	if m.width < 80 {
		return HelpDimStyle.Render("  TIME     LEVEL   DETAIL")
	}
	return HelpDimStyle.Render(fmt.Sprintf("  %-8s %-7s %-22s %s", "TIME", "LEVEL", "SITE", "DETAIL"))
}

// tableRow renders one entry as a single line — the table never wraps,
// so a click maps cleanly back to a row.
func (m LogsModel) tableRow(e diag.Entry) string {
	line := fmt.Sprintf("%s %-7s %-22s %s",
		e.Timestamp.Local().Format("15:04:05"),
		strings.ToUpper(e.Level),
		e.Site,
		e.Message,
	)
	if m.width < 80 {
		line = fmt.Sprintf("%s %-7s %s", e.Timestamp.Local().Format("15:04:05"), strings.ToUpper(e.Level), e.Message)
	} else if e.Caller != "" {
		line += "  (" + filepath.Base(e.Caller) + ")"
	}
	if m.width > 0 {
		line = ansi.Truncate(line, max(0, m.width-2), "…")
	}
	return line
}

func (LogsModel) rowStyle(e diag.Entry) func(string) string {
	return func(s string) string {
		switch e.Level {
		case diag.LevelWarning:
			return WarningStyle.Render(s)
		case diag.LevelError, diag.LevelPanic:
			return ErrorStyle.Render(s)
		default:
			return s
		}
	}
}

// ConsumesEsc keeps the global Esc handler from stealing the key while
// the detail modal is open — Esc there means "close the modal".
func (m *LogsModel) ConsumesEsc() bool { return m.detail != nil }

// MoveCursor shifts the selection by lines (the navigate-mode j/k
// entry point) and keeps the row in view.
func (m *LogsModel) MoveCursor(lines int) {
	if len(m.visible) == 0 {
		return
	}
	if lines < 0 {
		// Moving back through the stream disarms the live tail; G arms it again.
		m.follow = false
	}
	m.cursor += lines
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor > len(m.visible)-1 {
		m.cursor = len(m.visible) - 1
	}
	m.refresh()
}

// Count reports how many entries the stream holds.
func (m *LogsModel) Count() int { return len(m.entries) }

// CycleLevel steps the level filter: all, warning+, error+.
func (m *LogsModel) CycleLevel() {
	m.filter = (m.filter + 1) % len(levelFilters)
	m.refresh()
}

// CycleDay steps the day filter: all days, then each day present in
// the stream, newest first, then back to all days.
func (m *LogsModel) CycleDay() {
	m.dayIdx = (m.dayIdx + 1) % (len(m.dayKeys) + 1)
	m.refresh()
}

// DayLabel names the active day filter for the footer.
func (m LogsModel) DayLabel() string {
	if m.dayIdx == 0 {
		return "all days"
	}
	key := m.dayKeys[m.dayIdx-1]
	today := time.Now().Local().Format(dayKeyFormat)
	yesterday := time.Now().Local().AddDate(0, 0, -1).Format(dayKeyFormat)
	switch key {
	case today:
		return "today"
	case yesterday:
		return "yesterday"
	}
	if t, err := time.ParseInLocation(dayKeyFormat, key, time.Local); err == nil {
		return t.Format("Jan 02")
	}
	return key
}

// DeleteSelected removes the entry under the cursor. Returns how many
// entries went away (identity is the write-time Seq) and whether
// anything was selected at all.
func (m *LogsModel) DeleteSelected() (int, bool) {
	if len(m.visible) == 0 {
		return 0, false
	}
	seq := m.visible[m.cursor].Seq
	out := make([]diag.Entry, 0, len(m.entries))
	for _, e := range m.entries {
		if e.Seq != seq {
			out = append(out, e)
		}
	}
	removed := len(m.entries) - len(out)
	m.entries = out
	m.refresh()
	return removed, true
}

// ClearAll empties the stream and returns how many entries it had.
func (m *LogsModel) ClearAll() int {
	n := len(m.entries)
	m.entries = nil
	m.detail = nil
	m.follow = false
	m.refresh()
	return n
}

// CursorTop selects the first entry and disarms live tail follow.
func (m *LogsModel) CursorTop() {
	m.follow = false
	m.cursor = 0
	m.refresh()
}

// CursorBottom selects the last entry and arms live tail follow: the
// selection stays on the newest row as new diagnostics arrive.
func (m *LogsModel) CursorBottom() {
	if len(m.visible) > 0 {
		m.cursor = len(m.visible) - 1
		m.follow = true
	}
	m.refresh()
}

// Update handles resize, cursor keys, the filter cycle, detail open/
// close, and mouse clicks on the table.
func (m LogsModel) Update(msg tea.Msg) (LogsModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.viewport.Width = msg.Width
		m.syncHeight()
		m.refresh()
		return m, nil

	case tea.MouseMsg:
		if !m.focused || m.detail != nil {
			return m, nil
		}
		if tea.MouseEvent(msg).Action == tea.MouseActionPress && tea.MouseEvent(msg).Button == tea.MouseButtonLeft {
			// Screen Y → table row: tab bar (3) + page header (2) +
			// column header (1) sit above the viewport, which scrolls.
			contentRow := msg.Y - logsHeaderRows + m.viewport.YOffset
			if contentRow >= 0 && contentRow < len(m.visible) {
				// Reading an older row is the same as moving up: stop
				// following so the next refresh does not jump the cursor back.
				m.follow = false
				m.cursor = contentRow
				m.detail = &m.visible[m.cursor]
			}
		}
		return m, nil

	case tea.KeyMsg:
		if m.detail != nil {
			// The detail modal scrolls its content (j/k) and folds on
			// Esc — folding on any key made a long stack unreadable.
			switch msg.String() {
			case "esc", "q":
				m.detail = nil
				m.detailScroll = 0
			case "j", "down":
				m.detailScroll++
			case "k", "up":
				if m.detailScroll > 0 {
					m.detailScroll--
				}
			}
			return m, nil
		}
		if !m.focused {
			return m, nil
		}
		switch msg.String() {
		case "up", "k":
			m.MoveCursor(-1)
		case "down", "j":
			m.MoveCursor(1)
		case "g":
			m.CursorTop()
		case "G":
			m.CursorBottom()
		case "enter":
			if len(m.visible) > 0 {
				m.detail = &m.visible[m.cursor]
				m.detailScroll = 0
			}
		case "f":
			m.CycleLevel()
		case "d":
			m.CycleDay()
		}
		return m, nil
	}
	return m, nil
}

// View renders the logs page: table header, stream, footer — or the
// detail modal over it.
func (m LogsModel) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	if m.detail != nil {
		return m.renderDetail()
	}

	filterName := levelFilters[m.filter].name
	hints := []ActionHint{
		{Key: "↑/↓", Desc: "Select"},
		{Key: "Enter", Desc: "Detail"},
		{Key: "f", Desc: "Filter: " + filterName},
		{Key: "d", Desc: "Day: " + m.DayLabel()},
		{Key: "x", Desc: "Delete"},
		{Key: "X", Desc: "Clear"},
		{Key: "g/G", Desc: "Ends"},
	}
	// The old footer appended "3/12: Selected", styled like a key binding
	// even though it is a position readout, not a key. The header count
	// and the highlighted row already carry that information.

	// An untouched stream centers the panel: a table with no rows is
	// furniture. Filters that empty a non-empty stream keep the table
	// and say so inline.
	if len(m.entries) == 0 {
		// The panel lives BELOW the header: place it in the remaining
		// rows, or the overflow shoves the tab bar out of view.
		panel := viewPadded(m.width, m.height-2,
			strings.Join([]string{
				HelpTitleStyle.Render("No diagnostics yet"),
				"",
				HelpDimStyle.Render("Entries appear as the agent works — provider probes, tool calls, errors."),
				"",
				HelpDimStyle.Render(`"f" filter · "d" day · "X" clear`),
			}, "\n"))
		return RenderHeader(HeaderConfig{
			Title:    "Logs",
			Subtitle: "Tool activity and errors",
			Count:    0,
			Width:    m.width,
		}) + "\n" + panel
	}

	// Body: everything above the hint line.
	badge := ""
	if m.follow {
		badge = "following"
	}
	var body strings.Builder
	body.WriteString(RenderHeader(HeaderConfig{
		Title:    "Logs",
		Subtitle: "Tool activity and errors",
		Badge:    badge,
		Count:    len(m.entries),
		Width:    m.width,
	}))
	// RenderHeader already ends with the title's blank row; a second
	// newline here painted two blank rows and shifted the table one row
	// away from the click math (which assumed one).
	body.WriteString(m.tableHeader())
	body.WriteString("\n")
	// The viewport pads its empty content to its own height — phantom
	// rows that would push the note off the pane and pin it to the
	// padding's last row. An empty stream writes the note instead of
	// the viewport.
	if strings.TrimSpace(m.viewport.View()) == "" {
		body.WriteString(HelpDimStyle.Render("  no entries match this day and level"))
	} else {
		body.WriteString(m.viewport.View())
	}

	// The hint line pins to the pane's bottom row — bottom-left, one
	// row above the status bar — instead of floating after the last
	// entry. The gap between the stream and the hints is padding.
	lines := strings.Split(body.String(), "\n")
	pane := m.height
	if pane < 4 {
		pane = 4
	}
	// RenderFooter emits a blank separator line before the hints.
	pad := pane - len(lines) - 2
	if pad < 0 {
		pad = 0
	}
	for i := 0; i < pad; i++ {
		lines = append(lines, "")
	}
	lines = append(lines, fitBlock(m.width, strings.TrimPrefix(RenderFooter(hints), "\n")))
	return strings.Join(lines, "\n")
}

// renderDetail shows the full entry: every field, the message wrapped to
// the modal width, and the stack when present — scrolled with j/k when
// the content outgrows the modal, with the exit hint pinned bottom-right.
func (m LogsModel) renderDetail() string {
	e := *m.detail
	wrapW := max(1, m.detailWidth()-6)
	var lines []string
	lines = append(lines, HelpTitleStyle.Render("Log detail"), "")
	lines = append(lines, strings.Split(wrapText(fmt.Sprintf("Level:   %s", strings.ToUpper(e.Level)), wrapW), "\n")...)
	lines = append(lines, strings.Split(wrapText(fmt.Sprintf("Time:    %s", e.Timestamp.Local().Format("15:04:05")), wrapW), "\n")...)
	lines = append(lines, strings.Split(wrapText(fmt.Sprintf("Site:    %s", e.Site), wrapW), "\n")...)
	if e.Caller != "" {
		lines = append(lines, strings.Split(wrapText(fmt.Sprintf("Source:  %s", e.Caller), wrapW), "\n")...)
	}
	lines = append(lines, "")
	lines = append(lines, strings.Split(wrapText(e.Message, wrapW), "\n")...)
	if e.Detail != "" {
		lines = append(lines, "")
		lines = append(lines, strings.Split(wrapText(e.Detail, wrapW), "\n")...)
	}
	if e.Stack != "" {
		lines = append(lines, "")
		lines = append(lines, strings.Split(HelpDimStyle.Render(wrapText(e.Stack, wrapW)), "\n")...)
	}

	// The exit hint owns the modal's bottom row, right-aligned — pinned
	// to the frame, never floating after the content. The content
	// window gets every row above it.
	// Pick the richest exit hint that fits the modal's inner width so it
	// stays on one row on narrow panes.
	inner := m.detailWidth() - 4
	hintText := `"Esc" to close · "j"/"k" to scroll`
	for _, candidate := range []string{hintText, `"Esc" close · "j"/"k" scroll`, `"Esc" close`} {
		if lipgloss.Width(candidate) <= inner {
			hintText = candidate
			break
		}
	}
	hint := HelpDimStyle.Render(hintText)
	hintPad := m.detailWidth() - 8 - lipgloss.Width(hint)
	if hintPad < 0 {
		hintPad = 0
	}
	hintRow := strings.Repeat(" ", hintPad) + hint

	// Keep a breathing margin on tall panes; use the full pane height on
	// short ones so metadata and the message body remain visible on open.
	outerMax := m.height - 4
	if m.height <= 18 {
		outerMax = m.height
	}
	// PanelStyle adds 2 border rows and 2 vertical padding rows; hintRow takes 1.
	contentRows := outerMax - 5
	if contentRows < 1 {
		contentRows = 1
	}
	// Hug the entry: reserve only the rows the content needs (up to the
	// pane limit) so a short record does not sit in a mostly empty panel.
	visibleRows := min(contentRows, len(lines))
	if visibleRows < 1 {
		visibleRows = 1
	}
	bodyRows := visibleRows + 3
	maxScroll := len(lines) - visibleRows
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.detailScroll > maxScroll {
		m.detailScroll = maxScroll
	}
	end := m.detailScroll + visibleRows
	if end > len(lines) {
		end = len(lines)
	}
	window := lines[m.detailScroll:end]

	var body []string
	body = append(body, window...)
	for len(body) < visibleRows {
		body = append(body, "")
	}
	body = append(body, hintRow)

	panel := PanelStyle.
		Width(m.detailWidth()).
		Height(bodyRows).
		Render(strings.Join(body, "\n"))
	return placeOverlay(m.width, m.height, panel)
}

// detailWidth caps the modal on huge screens and fits small ones.
func (m LogsModel) detailWidth() int {
	w := m.width - 8
	if w > 80 {
		w = 80
	}
	if w < 24 {
		w = 24
	}
	return w
}
