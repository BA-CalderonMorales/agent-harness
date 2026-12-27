package tui

import (
	"github.com/charmbracelet/lipgloss"
)

// ---------------------------------------------------------------------------
// Content area
// ---------------------------------------------------------------------------
var (
	ContentStyle     lipgloss.Style
	PanelStyle       lipgloss.Style
	DetailPanelStyle lipgloss.Style
)

func applyContentStyles() {
	ContentStyle = lipgloss.NewStyle().
		Padding(1, 2)

	PanelStyle = lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Padding(1, 2)

	DetailPanelStyle = lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Padding(0, 1)
}

// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Design System - Panel styles
// ---------------------------------------------------------------------------
var (
	PanelPrimary    lipgloss.Style
	PanelSecondary  lipgloss.Style
	PanelHighlight  lipgloss.Style
	HeaderPrimary   lipgloss.Style
	HeaderSecondary lipgloss.Style
	HeaderTertiary  lipgloss.Style
	// FrameStyle bounds the whole interface: a one-cell rule on every
	// side in the composer rule's color, so the transcript bubbles read
	// as inset from the terminal edge. No padding of its own — the
	// views carry the inset via resize's frame reserve.
	FrameStyle lipgloss.Style
)

func applyPanelStyles() {
	FrameStyle = lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(ColorBorder)
	PanelPrimary = lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Padding(1, 2)

	PanelSecondary = lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(ColorMuted).
		Padding(0, 1)

	PanelHighlight = lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(ColorPrimary).
		Background(ColorHighlight).
		Padding(1, 2)

	// Header styles
	HeaderPrimary = lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true).
		MarginBottom(1)

	HeaderSecondary = lipgloss.NewStyle().
		Foreground(ColorSecondary).
		Bold(true)

	HeaderTertiary = lipgloss.NewStyle().
		Foreground(ColorAccent).
		Bold(true)
}

// ---------------------------------------------------------------------------
// List / table styles
// ---------------------------------------------------------------------------
var (
	ListTitleStyle     lipgloss.Style
	ListItemStyle      lipgloss.Style
	ListSelectedStyle  lipgloss.Style
	ListDimStyle       lipgloss.Style
	ListHeaderStyle    lipgloss.Style
	ListSeparatorStyle lipgloss.Style
)

func applyListStyles() {
	ListTitleStyle = lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true).
		Padding(0, 0, 1, 0)

	ListItemStyle = lipgloss.NewStyle().
		Foreground(ColorText).
		Padding(0, 2)

	ListSelectedStyle = lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true).
		Padding(0, 2).
		Background(ColorHighlight)

	ListDimStyle = lipgloss.NewStyle().
		Foreground(ColorTextDim).
		Padding(0, 2)

	ListHeaderStyle = lipgloss.NewStyle().
		Foreground(ColorAccent).
		Bold(true).
		Underline(true)

	ListSeparatorStyle = lipgloss.NewStyle().
		Foreground(ColorBorder)
}

// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Tab bar - Golazo-inspired centered design
// ---------------------------------------------------------------------------
var (
	TabNormal          lipgloss.Style
	SectionHeaderStyle lipgloss.Style
	TabActive          lipgloss.Style
	TabBarStyle        lipgloss.Style
	TitleStyle         lipgloss.Style
	SubtitleStyle      lipgloss.Style
)

func applyTabStyles() {
	// TabNormal is the style for inactive tabs
	TabNormal = lipgloss.NewStyle().
		Padding(0, 2).
		Foreground(ColorTextDim).
		Bold(false)

	// SectionHeaderStyle renders section category headers in views.
	// Deliberately quiet: a dim label beats a loud banner when the eye
	// is scanning settings rows, not navigating pages.
	SectionHeaderStyle = lipgloss.NewStyle().
		Foreground(ColorMuted)

	// TabActive is the style for the active tab with visual indicator
	TabActive = lipgloss.NewStyle().
		Padding(0, 2).
		Foreground(ColorPrimary).
		Bold(true).
		Underline(true)

	// TabBarStyle closes the header with a theme rule: the header and
	// footer bands carry the palette, while the transcript stays quiet
	// and the composer keeps the accent at the interaction point.
	TabBarStyle = lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderBottom(true).
		BorderForeground(ColorPrimary).
		PaddingBottom(0)

	// TitleStyle for view headers (golazo-inspired)
	TitleStyle = lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true).
		Padding(0, 1)

	// SubtitleStyle for view subtitles
	SubtitleStyle = lipgloss.NewStyle().
		Foreground(ColorTextDim).
		Padding(0, 1)
}

// ---------------------------------------------------------------------------
// Logo / branding
// ---------------------------------------------------------------------------
var LogoStyle = lipgloss.NewStyle().
	Foreground(ColorPrimary).
	Bold(true).
	Padding(0, 1)

	// ---------------------------------------------------------------------------
