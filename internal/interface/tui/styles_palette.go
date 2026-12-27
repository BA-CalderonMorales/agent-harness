package tui

import (
	"github.com/charmbracelet/lipgloss"
	"time"
)

// Design system for agent-harness TUI
// Visual language: soft, luminous tones with text-based indicators (no emojis)

// ---------------------------------------------------------------------------
// Color palette — soft, luminous tones (matching lumina-bot aesthetic).
// The defaults below are the default theme; applyTheme swaps them and
// rebuilds every derived style.
// ---------------------------------------------------------------------------
var (
	ColorPrimary   = lipgloss.Color("#B388FF")
	ColorSecondary = lipgloss.Color("#80CBC4")
	ColorAccent    = lipgloss.Color("#FFD54F")
	ColorSuccess   = lipgloss.Color("#69F0AE")
	ColorError     = lipgloss.Color("#FF5252")
	ColorWarning   = lipgloss.Color("#FFB74D")
	ColorInfo      = lipgloss.Color("#64B5F6")
	ColorText      = lipgloss.Color("#E0E0E0")
	ColorTextDim   = lipgloss.Color("#9E9E9E")
	ColorSurface   = lipgloss.Color("#1E1E2E")
	ColorBorder    = lipgloss.Color("#3A3A4A")
	// ColorMuted carries the instruction layer (mode line, hints,
	// descriptions): it must hold 4.5:1 against the surface. The old
	// #5A5A6A managed 2.43:1 — instruction text below the accessibility
	// floor. Keep in sync with themes["default"].
	ColorMuted     = lipgloss.Color("#878799")
	ColorHighlight = lipgloss.Color("#2A2A3E")
)

// buildStyles re-derives every style var from the color vars. Called
// once at init and again on every theme switch — styles capture colors
// at construction, so a palette change must rebuild them.
func buildStyles() {
	applyChatStyles()
	applyCodeStyles()
	applyContentStyles()
	applyDataStyles()
	applyHelpStyles()
	applyInputStyles()
	applyListStyles()
	applyPanelStyles()
	applyStatusStyles()
	applyTabStyles()
}

func init() {
	buildStyles()
}

// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Status bar
// ---------------------------------------------------------------------------
var (
	StatusBarStyle   lipgloss.Style
	StatusOnline     lipgloss.Style
	StatusOffline    lipgloss.Style
	StatusLabel      lipgloss.Style
	StatusHintStyle  lipgloss.Style
	StatusConnecting lipgloss.Style
)

func applyStatusStyles() {
	// The footer is the quiet tail of the bottom band: the composer's
	// full-width rule already marks where the content ends, so the
	// footer carries no rule of its own. The horizontal inset is applied
	// at render time so it matches the composer.
	StatusBarStyle = lipgloss.NewStyle().
		Foreground(ColorTextDim).
		Padding(0, 0)

	StatusOnline = lipgloss.NewStyle().
		Foreground(ColorSuccess).
		Bold(true)

	StatusOffline = lipgloss.NewStyle().
		Foreground(ColorError).
		Bold(true)

	StatusLabel = lipgloss.NewStyle().
		Foreground(ColorTextDim)

	StatusHintStyle = lipgloss.NewStyle().
		Foreground(ColorMuted)

	StatusConnecting = lipgloss.NewStyle().
		Foreground(ColorWarning).
		Bold(true)
}

// ---------------------------------------------------------------------------

// Data display styles
var (
	DataLabel     lipgloss.Style
	DataValue     lipgloss.Style
	DataMono      lipgloss.Style
	BadgeEnabled  lipgloss.Style
	BadgeDisabled lipgloss.Style
	BadgeRunning  lipgloss.Style
	BadgeWarning  lipgloss.Style
	ErrorStyle    lipgloss.Style
	SuccessStyle  lipgloss.Style
	WarningStyle  lipgloss.Style
	InfoStyle     lipgloss.Style
)

func applyDataStyles() {
	DataLabel = lipgloss.NewStyle().
		Foreground(ColorTextDim).
		Width(12)

	DataValue = lipgloss.NewStyle().
		Foreground(ColorText)

	DataMono = lipgloss.NewStyle().
		Foreground(ColorAccent)

	// Badges / indicators (text-based, no emojis)
	BadgeEnabled = lipgloss.NewStyle().
		Foreground(ColorSuccess).
		Bold(true)

	BadgeDisabled = lipgloss.NewStyle().
		Foreground(ColorTextDim)

	BadgeRunning = lipgloss.NewStyle().
		Foreground(ColorInfo).
		Bold(true)

	BadgeWarning = lipgloss.NewStyle().
		Foreground(ColorWarning).
		Bold(true)

	ErrorStyle = lipgloss.NewStyle().
		Foreground(ColorError).
		Bold(true)

	SuccessStyle = lipgloss.NewStyle().
		Foreground(ColorSuccess)

	WarningStyle = lipgloss.NewStyle().
		Foreground(ColorWarning)

	InfoStyle = lipgloss.NewStyle().
		Foreground(ColorInfo)
}

// ---------------------------------------------------------------------------
// Text indicators (replacing emoji for minimalism)
// ---------------------------------------------------------------------------
const (
	IndicatorSelected   = "> "
	IndicatorUnselected = "  "
	IndicatorActive     = "(*)"
	IndicatorRunning    = "[running]"
	IndicatorComplete   = "[done]"
	IndicatorError      = "[error]"
	IndicatorWarning    = "[warn]"
	IndicatorDisabled   = "[off]"
	IndicatorEnabled    = "[on]"
	IndicatorNew        = "[new]"
)

// ---------------------------------------------------------------------------
// Loading spinner
// ---------------------------------------------------------------------------

// spinnerDots are the braille frames used by SpinnerRender for loading
// messages.
var spinnerDots = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// SpinnerRender returns a loading message with a spinner.
func SpinnerRender(msg string) string {
	idx := int(time.Now().UnixMilli()/80) % len(spinnerDots)
	return InfoStyle.Render(spinnerDots[idx]) + " " + HelpDimStyle.Render(msg)
}

// ---------------------------------------------------------------------------
