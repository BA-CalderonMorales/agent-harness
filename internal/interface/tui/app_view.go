package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
)

// View renders the TUI. A panic anywhere in the render tree must never
// kill the program (bubbletea's own recovery exits): auto mode can be
// mid-task, and a dead TUI strands the work. The recover paints a
// visible failure frame with the log location instead of returning an
// empty screen; the next Update usually renders clean.
func (a App) View() (view string) {
	defer func() {
		if r := recover(); r != nil {
			diag.Panic("tui.view", r)
			view = a.renderViewFailure(r)
		}
	}()
	return a.view()
}

// renderViewFailure is the last-resort frame: the render tree is broken,
// but the session, the draft, and the running work are still there. Name
// the failure, point at the log, and say how to get out — a blank screen
// is indistinguishable from a dead app.
func (a App) renderViewFailure(recovered any) string {
	width := max(a.width, 20)
	height := max(a.height, 7)

	detail := SanitizeTerminalText(fmt.Sprintf("%v", recovered))
	detail = clipLine(detail, width-4)
	logDir := diag.Dir()
	if logDir == "" {
		logDir = "unavailable"
	}

	content := strings.Join([]string{
		HelpTitleStyle.Render("Render error"),
		"",
		HelpDimStyle.Render(detail),
		"",
		HelpDimStyle.Render("Your session is safe. Stack and context:"),
		HelpDimStyle.Render(logDir),
		"",
		HelpDimStyle.Render("Any key redraws · q quits"),
	}, "\n")
	return viewPadded(width, height, content)
}

func (a App) view() string {
	if a.width == 0 {
		return "  Initializing..."
	}

	if a.showHelp {
		return a.helpModel.View()
	}

	// Render blocking overlays first (if visible): a pending question
	// means the agent is waiting, and an approval is equally modal.
	if a.questionDialog.IsVisible() {
		return a.questionDialog.View()
	}
	if a.approvalDialog.IsVisible() {
		return a.approvalDialog.View()
	}

	// Check full-screen overlays before rendering the underlying tab, tab bar,
	// and status bar so modal interactions skip redundant layout work.
	if a.loginDialog.IsShowing() {
		return a.loginDialog.View()
	}
	if a.providerPicker.IsShowing() {
		return a.providerPicker.View()
	}
	if a.commandPalette.IsShowing() {
		return a.commandPalette.View(a.width, a.height)
	}
	if a.modelPicker.IsShowing() {
		return a.modelPicker.View(a.width, a.height)
	}
	if a.exportPicker.visible {
		return a.exportPicker.View(a.width, a.height)
	}
	if a.nextSteps.IsShowing() {
		return a.nextSteps.View()
	}

	tabBar := a.renderTabBar()
	content := a.renderActiveView()
	statusBar := a.renderStatusBar()

	// Terminal-native: no painted surface anywhere. Structure comes
	// from rules, spacing, and color — the terminal's own background is
	// the app's background, which is the leanest, easiest-on-the-eyes
	// surface there is. The frame borrows the composer rule's border
	// color so the whole interface reads as one bounded surface, with
	// the transcript bubbles clearly inset from the terminal edge.
	inner := lipgloss.JoinVertical(lipgloss.Left, tabBar, content, statusBar)

	// Frame invariant: no inner row may exceed the frame's inner width.
	// A wider row wraps at the terminal — the continuation lands outside
	// the border and the frame grows a row, shifting the bottom chrome.
	// That is the mobile border-flicker bug: any sub-view that renders
	// one row too wide (a long session line, a wide log hint) pushed the
	// borders around when switching tabs. Clipping here guarantees the
	// chrome is byte-stable across tabs; sub-views still own graceful
	// wrapping, the clip is the last-resort net.
	inner = clipToWidth(inner, frameWidth(a.width))

	return FrameStyle.
		Width(frameWidth(a.width)).
		Height(frameHeight(a.height)).
		BorderForeground(ColorBorder).
		Render(inner)
}

// clipToWidth hard-truncates every line of a rendered block to max
// width, ANSI-sequence aware. It is the frame's last-resort net: sub-
// views should wrap their own content, but a single overflowing row
// must never be able to shift the chrome again.
func clipToWidth(block string, max int) string {
	if max <= 0 {
		return block
	}
	lines := strings.Split(block, "\n")
	for i, line := range lines {
		if ansi.StringWidth(line) > max {
			lines[i] = ansi.Truncate(line, max, "")
		}
	}
	return strings.Join(lines, "\n")
}

// Frame geometry: the app frame draws a one-cell border on every side,
// so the inner chrome renders two rows and two columns smaller than the
// terminal. Every view and the resize reserve must agree with these.
const (
	FrameRows = 2 // top + bottom border rows
	FrameCols = 2 // left + right border columns
	// ChromeRows is the fixed vertical chrome inside the frame: the tab
	// bar (padding + content + rule) and the footer (blank row + the
	// status line). The footer text sits on the frame's bottom rule, so
	// the band spends no row on a border or padding of its own.
	ChromeRows = 5
)

func frameWidth(termWidth int) int {
	w := termWidth - FrameCols
	if w < 1 {
		return 1
	}
	return w
}

func frameHeight(termHeight int) int {
	h := termHeight - FrameRows
	if h < 1 {
		return 1
	}
	return h
}

// ---------------------------------------------------------------------------
// Tab bar rendering - Golazo-inspired centered design
// ---------------------------------------------------------------------------

// tabBarTier is one degradation step of the tab bar: a phone pane
// cannot show five padded labels, so the bar sheds padding, then
// spelling, then breadth — and never wraps. Tier 0 is the desktop
// design, byte-identical to the pane that has always worked.
type tabBarTier struct {
	pad        int
	short      bool
	activeOnly bool
}

var tabBarTiers = []tabBarTier{
	{pad: 2}, {pad: 1}, {pad: 1, short: true}, {pad: 0, short: true}, {activeOnly: true},
}

// shortTabLabels are the narrow-pane spellings; distinct pairs, no
// iconography, still legible at a glance.
var shortTabLabels = [viewCount]string{"Ho", "Ch", "Pr", "Se", "Lo", "St"}

func (a App) renderTabLine(tier tabBarTier) string {
	var tabs []string

	for i := viewID(0); i < viewCount; i++ {
		if tier.activeOnly && i != a.activeView {
			continue
		}
		style := TabNormal
		indicator := IndicatorUnselected
		if i == a.activeView {
			style = TabActive
			indicator = IndicatorSelected
		} else if a.tabActivity[i] {
			// Share the leading cell so unread activity cannot change tiers.
			indicator = InfoStyle.Render("* ")
		}
		label := indicator + viewLabels[i]
		if tier.short {
			label = indicator + shortTabLabels[i]
		}
		// Every label has the same two-cell marker slot. Count its
		// extra cell against the gap between tabs.
		left := tier.pad
		if len(tabs) > 0 && left > 0 {
			left--
		}
		style = style.Padding(0, tier.pad, 0, left)
		tabs = append(tabs, style.Render(label))
	}

	return lipgloss.JoinHorizontal(lipgloss.Center, tabs...)
}

func (a App) renderTabBar() string {
	// The bar must never wrap: walk the tiers until the line fits the
	// pane. Tier 0 fits on every desktop pane, so desktop renders the
	// design it has always had.
	line := ""
	for _, tier := range tabBarTiers {
		line = a.renderTabLine(tier)
		if lipgloss.Width(line) <= frameWidth(a.width) {
			break
		}
	}

	// Center the tabs in the available width
	centeredTabs := lipgloss.PlaceHorizontal(frameWidth(a.width), lipgloss.Center, line)

	// Apply tab bar styling with top padding for breathing room
	return TabBarStyle.Width(frameWidth(a.width)).PaddingTop(1).Render(centeredTabs)
}

// ---------------------------------------------------------------------------
// Active view content
// ---------------------------------------------------------------------------

// gutterFor is the horizontal breathing room around a tab's content:
// a phone pane should not press text against the device's edges.
// Desktop panes get none — their layout is frozen.
func gutterFor(width int) int {
	if !isMobilePane(width) {
		return 0
	}
	if width >= 50 {
		return 2
	}
	return 1
}

func (a App) renderActiveView() string {
	// The beat track reads live state, so it is resolved per frame: the
	// app knows about the approval dialog, the chat model knows about
	// the running tool and the turn's tool calls.
	a.chatModel.SetLoopBeat(a.currentLoopBeat())
	a.chatModel.SyncPlaceholder()

	// Reserve space for the fixed chrome, plus the app frame's top and
	// bottom border rows. The reserve must match the chrome's real
	// height — one row short and the pane scrolls a row of the tab bar
	// off the top.
	contentHeight := a.height - ChromeRows - FrameRows
	if contentHeight < 1 {
		contentHeight = 1
	}

	// The gutter insets the content on phone panes; sub-models already
	// rendered to the inset width (resize shrank it), so the padding
	// and the content agree. Desktop: gutter 0, byte-identical output.
	gutter := gutterFor(a.width)
	var styled lipgloss.Style
	if gutter > 0 {
		styled = lipgloss.NewStyle().Padding(0, gutter)
	} else {
		styled = lipgloss.NewStyle()
	}

	// Height pads the pane to its budget; MaxHeight clips anything
	// that exceeds it — a clipped row is graceful, an overflowing
	// frame leaves ghost duplicates of the bottom chrome behind.
	switch a.activeView {
	case viewHome:
		return styled.Height(contentHeight).MaxHeight(contentHeight).Render(a.homeModel.View())
	case viewChat:
		return styled.Height(contentHeight).MaxHeight(contentHeight).Render(a.chatModel.View())
	case viewProjects:
		return styled.Height(contentHeight).MaxHeight(contentHeight).Render(a.projectsModel.View())
	case viewSessions:
		return styled.Height(contentHeight).MaxHeight(contentHeight).Render(a.sessionsModel.View())
	case viewLogs:
		return styled.Height(contentHeight).MaxHeight(contentHeight).Render(a.logsModel.View())
	case viewSettings:
		return styled.Height(contentHeight).MaxHeight(contentHeight).Render(a.settingsModel.View())
	}
	return ""
}

// ---------------------------------------------------------------------------
// Status bar rendering
// ---------------------------------------------------------------------------

// renderStatusBar renders the bottom bar: workspace path on the left,
// context usage / cost / keybind hints on the right, centered like the
// composer column above it.
