package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// renderStatusRow applies the footer's width, inset and breathing room in
// one place: both the status message and the telemetry bar read as the
// same band. The inset tracks the composer's, so the footer text lines up
// with the typing surface on every pane width instead of crowding out the
// metrics on a narrow one. No rule here — the composer's full-width rule
// is the only separator above the band.
func (a App) renderStatusRow(content string) string {
	width := frameWidth(a.width)
	inset := chromeInset(a.width)
	contentWidth := width - 2*inset
	if contentWidth < 1 {
		contentWidth = 1
	}
	// Keep the flash on one row: cut with an ellipsis rather than letting
	// a long notice wrap or lose its tail to a hard clip.
	if ansi.StringWidth(content) > contentWidth {
		content = ansi.Truncate(content, contentWidth, "…")
	}
	return StatusBarStyle.
		Width(width).
		Padding(0, inset).
		PaddingTop(1).
		Render(content)
}

func (a App) renderStatusBar() string {
	if a.statusMessage != "" {
		var style lipgloss.Style
		switch a.statusType {
		case "success":
			style = SuccessStyle
		case "error":
			style = ErrorStyle
		case "warning":
			style = WarningStyle
		default:
			style = InfoStyle
		}
		content := style.Render(strings.Join(strings.Fields(a.statusMessage), " "))
		return a.renderStatusRow(content)
	}

	// The footer spans the full terminal width, keeping flush edges with
	// the frame, while its text shares the composer's inset; a spacer row
	// separates the bar from the mode line.
	columnWidth := frameWidth(a.width) - 2*chromeInset(a.width)
	if columnWidth < 1 {
		columnWidth = 1
	}

	// Left: health + workspace-relative path. The badge reflects the
	// provider probe (checking/ready/warning/unavailable/misconfigured),
	// never a model-empty proxy - a first-run user with no key must see
	// the gap, and the (l: login) handle is the fix, not prose.
	state, _ := a.ProviderState()
	health := StatusOnline.Render("[ready]")
	switch state {
	case "listed":
		health = StatusConnecting.Render("[listed]")
	case "context limit", "timed out", "model missing":
		health = StatusOffline.Render("[" + state + "]")
	case "load failed":
		health = StatusOffline.Render("[load failed] /login")
	case "checking":
		health = StatusConnecting.Render("[checking…]")
	case "warning", "unavailable", "misconfigured":
		if config.IsLocalProvider(a.provider) {
			health = StatusConnecting.Render("[check server] (l: setup)")
		} else if state == "warning" {
			health = StatusConnecting.Render("[! warning]")
		} else if state == "unavailable" {
			health = StatusOffline.Render("[! not connected] (l: login)")
		} else {
			health = StatusOffline.Render("[! setup required] (l: login)")
		}
	}
	path := displayWorkspacePath(a.workspacePath)
	if path == "" {
		if cwd, err := os.Getwd(); err == nil {
			path = displayWorkspacePath(cwd)
		}
	}
	if path == "" {
		path = "workspace"
	}

	// Right segments in priority order (drop from the end as width shrinks:
	// hint first, then cost; context usage survives the longest).
	var telemetry []string
	mobileTmux := isMobilePane(frameWidth(a.width)) && inTmux()
	if mobileTmux {
		// The type key is the most actionable hint on a blurred chat
		// composer, so it leads and survives a narrow pane; the segment
		// drop loop removes from the tail.
		if a.activeView == viewChat && a.mode != ModeInsert {
			telemetry = append(telemetry, `"i" type`)
		}
		if a.mouseCapture {
			telemetry = append(telemetry, `"m" copy`)
		} else {
			telemetry = append(telemetry, `"m" gestures`)
		}
	}
	if a.contextLen > 0 {
		used := a.estTokens
		if used > a.contextLen {
			used = a.contextLen
		}
		pctLeft := 100 - used*100/a.contextLen
		if used > 0 && pctLeft == 100 {
			pctLeft = 99
		}
		telemetry = append(telemetry, fmt.Sprintf("ctx %s/%s (%d%% left)",
			formatTokenCount(used), formatTokenCount(a.contextLen), pctLeft))
	}
	if a.costTotal > 0 && !config.IsLocalProvider(a.provider) {
		telemetry = append(telemetry, "$"+fmt.Sprintf("%.2f", a.costTotal))
	}
	if !mobileTmux {
		telemetry = append(telemetry, `"?" help`, `"m" copy`)
	}

	// Drop right segments until the health badge, a minimum path, the gap,
	// and the remaining segments all fit end-to-end inside the column. The
	// path cap is included in the decision so the bar can never overflow.
	const (
		gapMin       = 2
		minPathWidth = 8
		maxPathWidth = 56
	)
	healthW := lipgloss.Width(health)
	right := ""
	rightW := 0
	pathMax := minPathWidth
	for len(telemetry) > 0 {
		candidate := StatusHintStyle.Render(strings.Join(telemetry, " · "))
		cw := lipgloss.Width(candidate)
		budget := columnWidth - gapMin - healthW - 1 - cw
		effective := budget
		if effective > maxPathWidth {
			effective = maxPathWidth
		}
		if effective >= minPathWidth {
			right, rightW, pathMax = candidate, cw, effective
			break
		}
		telemetry = telemetry[:len(telemetry)-1]
	}
	path = fitPath(path, pathMax)

	left := health + " " + HelpDimStyle.Render(path)
	leftW := lipgloss.Width(left)
	gap := columnWidth - leftW - rightW
	if gap < gapMin {
		gap = gapMin
	}
	content := left + strings.Repeat(" ", gap) + right
	return a.renderStatusRow(content)
}

// fitPath renders a path within a width budget, keeping the first segment
// (e.g. ~) and the trailing segments and ellipsizing the middle:
// ~/…/working/agent-harness.
func fitPath(path string, max int) string {
	if max <= 0 {
		return ""
	}
	if lipgloss.Width(path) <= max {
		return path
	}
	if max == 1 {
		return "…"
	}
	parts := strings.Split(filepath.ToSlash(path), "/")
	if len(parts) == 1 {
		return ansi.Truncate(path, max, "…")
	}
	head := parts[0]

	// Longest surviving tail (up to three segments).
	tail := ""
	for i := 1; i <= 3 && len(parts)-i >= 1; i++ {
		candidate := strings.Join(parts[len(parts)-i:], "/")
		short := head + "/…/" + candidate
		if lipgloss.Width(short) <= max {
			tail = candidate
		} else {
			break
		}
	}
	if tail != "" {
		return head + "/…/" + tail
	}

	// Even the last segment alone is too long: truncate rune-safely.
	last := parts[len(parts)-1]
	if lipgloss.Width(head)+3 >= max {
		return ansi.Truncate(head, max, "…")
	}
	avail := max - lipgloss.Width(head) - 3
	if avail < 1 {
		return ansi.Truncate(head+"/…", max, "…")
	}
	return head + "/…/" + ansi.Truncate(last, avail, "…")
}

// formatTokenCount renders a token count compactly (12k, 8182, 1.2m).
func formatTokenCount(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fm", float64(n)/1_000_000)
	case n >= 1000:
		return fmt.Sprintf("%dk", n/1000)
	default:
		return fmt.Sprintf("%d", n)
	}
}

func displayWorkspacePath(path string) string {
	if path == "" {
		return ""
	}

	clean := filepath.Clean(path)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rel, err := filepath.Rel(home, clean); err == nil {
			if rel == "." {
				return "~"
			}
			if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return filepath.Join("~", rel)
			}
		}
	}

	slashPath := filepath.ToSlash(clean)
	parts := strings.Split(slashPath, "/")
	if len(parts) >= 5 && parts[1] == "mnt" && strings.EqualFold(parts[3], "Users") {
		if len(parts) == 5 {
			return "~"
		}
		return "~/" + strings.Join(parts[5:], "/")
	}

	return clean
}

// ---------------------------------------------------------------------------
// View switching helpers
// ---------------------------------------------------------------------------
