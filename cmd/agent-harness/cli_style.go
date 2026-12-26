package main

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
)

// Minimal CLI styles and input hygiene replacing the retired legacy internal/ui package.
var (
	cliSuccessStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#4ade80"))
	cliErrorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#f87171"))
	cliWarningStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#fbbf24"))
	cliInfoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#60a5fa"))
	cliDimStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#666666"))
)

func renderCLIError(message string) string {
	return cliErrorStyle.Render("✗ " + message)
}

const maxUserInputLength = 10000

// validateUserInput trims outer whitespace, strips non-printable control runes
// while preserving newlines and tabs, and caps length by rune count so
// multi-byte UTF-8 and multiline pastes stay intact.
func validateUserInput(input string) (string, bool) {
	normalized := strings.ReplaceAll(input, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	trimmed := strings.TrimSpace(normalized)
	if trimmed == "" {
		return "", false
	}
	var b strings.Builder
	b.Grow(min(len(trimmed), maxUserInputLength))
	count := 0
	for _, r := range trimmed {
		if count >= maxUserInputLength {
			break
		}
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
			count++
		case r >= 32 && r < 127,
			unicode.IsPunct(r) || unicode.IsSymbol(r),
			unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(r)
			count++
		case unicode.IsSpace(r):
			b.WriteRune(' ')
			count++
		}
	}
	cleaned := strings.TrimSpace(b.String())
	return cleaned, cleaned != ""
}
