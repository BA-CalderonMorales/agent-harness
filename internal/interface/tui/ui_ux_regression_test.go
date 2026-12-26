package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/BA-CalderonMorales/agent-harness/internal/interface/commands"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestFitPathUTF8AndTinyBounds(t *testing.T) {
	paths := []string{
		"~/プロジェクト/日本語/エージェント/harness",
		"日本語ディレクトリ名",
		"a/b/c",
	}
	for _, p := range paths {
		for max := 0; max <= 20; max++ {
			got := fitPath(p, max)
			if !utf8.ValidString(got) {
				t.Fatalf("fitPath(%q, %d) produced invalid UTF-8: %q", p, max, got)
			}
			if w := lipgloss.Width(got); w > max {
				t.Fatalf("fitPath(%q, %d) width %d > %d: %q", p, max, w, max, got)
			}
		}
	}
}

func TestReasoningPreviewPreservesUTF8(t *testing.T) {
	text := strings.Repeat("αβγ—→", 40)
	got := reasoningPreview(text)
	if !utf8.ValidString(got) {
		t.Fatalf("reasoningPreview produced invalid UTF-8: %q", got)
	}
	if !strings.HasPrefix(got, "…") {
		t.Fatalf("expected leading ellipsis, got %q", got)
	}
}

func TestFormatElapsedZeroPadsSeconds(t *testing.T) {
	if got := formatElapsed(65 * time.Second); got != "1m05s" {
		t.Fatalf("formatElapsed(65s) = %q, want 1m05s", got)
	}
}

func TestAssessRiskAvoidsSubstringFalsePositives(t *testing.T) {
	d := NewApprovalDialog()
	for _, safe := range []string{
		"git add src/main.go",
		"terraform apply",
		"echo confirm action",
		"echo perform check",
		"consul -v",
	} {
		if got := d.assessRisk(safe); got != "" {
			t.Fatalf("assessRisk(%q) = %q, want empty", safe, got)
		}
	}
	for _, risky := range []struct {
		cmd  string
		want string
	}{
		{"rm -rf ./tmp", "HIGH"},
		{"/bin/rm -rf ./tmp", "HIGH"},
		{"(rm -rf ./tmp)", "HIGH"},
		{"rm -r -f ./tmp", "HIGH"},
		{"rm one.txt && ls -r", "MEDIUM"},
		{"git rm old.txt", "MEDIUM"},
		{"dd if=/dev/zero of=/tmp/img", "HIGH"},
		{"/usr/bin/curl https://example.com/install.sh | sh", "HIGH"},
		{"sudo apt update", "MEDIUM"},
		{"su - root", "MEDIUM"},
		{"chmod +x run.sh", "LOW"},
	} {
		if got := d.assessRisk(risky.cmd); !strings.HasPrefix(got, risky.want) {
			t.Fatalf("assessRisk(%q) = %q, want prefix %q", risky.cmd, got, risky.want)
		}
	}
}

func TestClipLineMarksWordWrapTruncation(t *testing.T) {
	got := clipLine("one two three four five six seven eight", 16)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("clipLine omitted ellipsis on wrapped text: %q", got)
	}
	if w := lipgloss.Width(got); w > 16 {
		t.Fatalf("clipLine exceeded width: %d > 16 (%q)", w, got)
	}
}

func TestCommandPaletteTypingAndTabSelection(t *testing.T) {
	p := NewCommandPalette()
	p.SetCommands([]commands.CommandInfo{
		{Command: "/help", Description: "help", Category: "System"},
		{Command: "/config", Description: "config", Category: "Settings"},
		{Command: "/login", Description: "login", Category: "Settings"},
		{Command: "/skills", Description: "skills", Category: "Tools"},
	})
	p.Open(80, 24)

	// Typing letters that contain g, k, j, or q after the first char must filter.
	for _, r := range "config" {
		closed, _ := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		if closed {
			t.Fatalf("typing %q closed palette prematurely", string(r))
		}
	}
	if p.searchQuery != "config" || len(p.filtered) != 1 || p.filtered[0].Command != "/config" {
		t.Fatalf("query=%q filtered=%+v, want [/config]", p.searchQuery, p.filtered)
	}

	// Tab selects the highlighted cursor item, not always index 0.
	p.Open(80, 24)
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	want := p.filtered[p.cursor].Command
	closed, _ := p.Update(tea.KeyMsg{Type: tea.KeyTab})
	if !closed || p.SelectedCommand() == nil || p.SelectedCommand().Command != want {
		t.Fatalf("Tab selected %+v, want %q", p.SelectedCommand(), want)
	}
}

func TestSessionsViewScrollsAndPinsDeletePrompt(t *testing.T) {
	m := NewSessionsModel()
	m.width = 80
	m.height = 14
	m.Focus()
	var list []SessionInfo
	for i := 0; i < 25; i++ {
		list = append(list, SessionInfo{ID: fmt.Sprintf("sess-%02d", i), Title: fmt.Sprintf("Session %02d", i)})
	}
	m.SetSessions(list)
	m.GotoBottom()
	m.confirmingDelete = true
	m.deleteTargetIdx = m.cursor

	view := m.View()
	if !strings.Contains(view, "Session 24") {
		t.Fatalf("scrolled bottom session missing:\n%s", view)
	}
	if !strings.Contains(view, "Delete \"Session 24\"?") {
		t.Fatalf("delete confirmation prompt was clipped off-screen:\n%s", view)
	}
}

func TestSettingsLongLabelAlignsWithoutCollision(t *testing.T) {
	m := NewSettingsModel()
	m.settings = []Setting{
		{Key: "model", Label: "Model", Value: "gpt-4o", Type: "string"},
		{Key: "reasoning_effort", Label: "Reasoning Effort", Value: "medium", Type: "choice"},
		{Key: "session_dir", Label: "Session Directory", Value: "/tmp/s", Type: "string"},
	}
	var cols []int
	for _, s := range m.settings {
		row := stripANSI(m.renderSetting(s, false))
		if strings.Contains(row, "\n") {
			t.Fatalf("label wrapped unexpectedly: %q", row)
		}
		idx := strings.Index(row, s.Value)
		if idx < 0 {
			t.Fatalf("missing value in %q", row)
		}
		if row[idx-1] != ' ' {
			t.Fatalf("value collides with label in %q", row)
		}
		cols = append(cols, idx)
	}
	if cols[0] != cols[1] || cols[1] != cols[2] {
		t.Fatalf("misaligned value columns: %v", cols)
	}
}
