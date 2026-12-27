package tui

import (
	"github.com/charmbracelet/lipgloss"
)

// ---------------------------------------------------------------------------
// Chat conversation
// ---------------------------------------------------------------------------
var (
	UserPromptStyle         lipgloss.Style
	AssistantStyle          lipgloss.Style
	MessageStyle            lipgloss.Style
	MarkdownBoldStyle       lipgloss.Style
	MarkdownItalicStyle     lipgloss.Style
	CodeInlineStyle         lipgloss.Style
	CodeBlockStyle          lipgloss.Style
	MessageBubbleUser       lipgloss.Style
	MessageBubbleAssistant  lipgloss.Style
	ToolCallStyle           lipgloss.Style
	ToolCommandPreviewStyle lipgloss.Style
	ToolRunningStyle        lipgloss.Style
	ToolThinkingStyle       lipgloss.Style
	ToolDoneStyle           lipgloss.Style
	ToolErrorStyle          lipgloss.Style
	ToolTimeStyle           lipgloss.Style
	SpinnerStyle            lipgloss.Style
	TimestampStyle          lipgloss.Style
	SystemMessageStyle      lipgloss.Style
	SeparatorStyle          lipgloss.Style
	ScrollHintStyle         lipgloss.Style
)

func applyChatStyles() {
	UserPromptStyle = lipgloss.NewStyle().
		Foreground(ColorSecondary).
		Bold(true)

	AssistantStyle = lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true)

	MessageStyle = lipgloss.NewStyle().
		Foreground(ColorText)

	MarkdownBoldStyle = lipgloss.NewStyle().
		Foreground(ColorText).
		Bold(true)

	MarkdownItalicStyle = lipgloss.NewStyle().
		Foreground(ColorTextDim).
		Italic(true)

	CodeInlineStyle = lipgloss.NewStyle().
		Foreground(ColorAccent)

	CodeBlockStyle = lipgloss.NewStyle().
		Foreground(ColorText)

	// Message bubbles keep the speaker gutter (left border) and no
	// background fill: the transcript renders on the user's own
	// terminal background, where paint slabs clash and hurt contrast.
	MessageBubbleUser = lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(ColorSecondary).
		PaddingLeft(1)

	// MessageBubbleAssistant keeps the bare quote block: the user's
	// raised surface panel vs the agent's open block is the speaker
	// hierarchy at a glance.

	MessageBubbleAssistant = lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(ColorPrimary).
		PaddingLeft(1)

	ToolCallStyle = lipgloss.NewStyle().
		Foreground(ColorAccent)

	// ToolCommandPreviewStyle - grey preview of actual command being executed
	// Used for human-readable command preview (like Kimi does)
	ToolCommandPreviewStyle = lipgloss.NewStyle().
		Foreground(ColorTextDim).
		Italic(true)

	ToolRunningStyle = lipgloss.NewStyle().
		Foreground(ColorInfo)

	ToolThinkingStyle = lipgloss.NewStyle().
		Foreground(ColorWarning)

	ToolDoneStyle = lipgloss.NewStyle().
		Foreground(ColorSuccess)

	ToolErrorStyle = lipgloss.NewStyle().
		Foreground(ColorError)

	// ToolTimeStyle - the dim timestamp and duration column of the
	// structured tool line (Splunk-shaped records).
	ToolTimeStyle = lipgloss.NewStyle().
		Foreground(ColorMuted)

	SpinnerStyle = lipgloss.NewStyle().
		Foreground(ColorInfo)

	TimestampStyle = lipgloss.NewStyle().
		Foreground(ColorMuted)

	// SystemMessageStyle - command results and system notes render as quiet
	// in-flow messages, not alert banners: dim foreground, no italic, no
	// separators.
	SystemMessageStyle = lipgloss.NewStyle().
		Foreground(ColorMuted)

	SeparatorStyle = lipgloss.NewStyle().
		Foreground(ColorBorder)

	ScrollHintStyle = lipgloss.NewStyle().
		Foreground(ColorAccent).
		Bold(true)
}

// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Help overlay
// ---------------------------------------------------------------------------
var (
	HelpTitleStyle lipgloss.Style
	HelpKeyStyle   lipgloss.Style
	HelpDescStyle  lipgloss.Style
	HelpDimStyle   lipgloss.Style
	HelpSectionSep lipgloss.Style
	CategoryStyle  lipgloss.Style
)

func applyHelpStyles() {
	HelpTitleStyle = lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true).
		Padding(0, 1)

	HelpKeyStyle = lipgloss.NewStyle().
		Foreground(ColorAccent).
		Bold(true)

	HelpDescStyle = lipgloss.NewStyle().
		Foreground(ColorText)

	HelpDimStyle = lipgloss.NewStyle().
		Foreground(ColorTextDim)

	HelpSectionSep = lipgloss.NewStyle().
		Foreground(ColorBorder)

	// CategoryStyle names a group of rows. Callers own the blank line
	// between groups: baking MarginTop into the style made every header
	// paint its own leading blank row on top of the caller's spacer
	// (two blank rows per group in the palette and in help).
	CategoryStyle = lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true)
}

// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Input area - Golazo-inspired styling
// ---------------------------------------------------------------------------
var (
	InputStyle          lipgloss.Style
	InputContainerStyle lipgloss.Style
	InputEditorStyle    lipgloss.Style
	InputMetaStyle      lipgloss.Style
	ModePromptStyle     lipgloss.Style
	PromptStyle         lipgloss.Style
	InputHintStyle      lipgloss.Style
)

func applyInputStyles() {
	InputStyle = lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderTop(true).
		BorderForeground(ColorBorder).
		Padding(0, 1)

	// InputContainerStyle - the composer. No background paint: a strong
	// full-width top rule and the mode line below bound the typing area,
	// and the terminal's own background carries it — the leanest surface
	// there is. The rule keeps the theme accent at every mode; the mode
	// line below is the typing affordance (see chat_view).
	InputContainerStyle = lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderTop(true).
		BorderForeground(ColorBorder).
		Padding(0, 0)

	// InputEditorStyle - the typing surface, transparent like the rest.
	InputEditorStyle = lipgloss.NewStyle()

	InputMetaStyle = lipgloss.NewStyle().
		Foreground(ColorMuted)

	ModePromptStyle = lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true)

	PromptStyle = lipgloss.NewStyle().
		Foreground(ColorPrimary)

	InputHintStyle = lipgloss.NewStyle().
		Foreground(ColorMuted)
}
