package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	tea "github.com/charmbracelet/bubbletea"
)

func appendFollowEntry(m *LogsModel, msg string) {
	m.AppendEntry(diag.Entry{
		Level:     diag.LevelInfo,
		Site:      "follow.test",
		Message:   msg,
		Timestamp: time.Now(),
	})
}

// TestLogsFollowTail: G jumps to the newest row and follows new entries;
// moving back through the stream disarms follow; G arms it again.
func TestLogsFollowTail(t *testing.T) {
	m := NewLogsModel()
	m.width = 100
	m.height = 30
	appendFollowEntry(&m, "one")
	appendFollowEntry(&m, "two")
	appendFollowEntry(&m, "three")

	m.CursorBottom()
	if !m.follow {
		t.Fatal("G did not arm follow mode")
	}
	if m.cursor != 2 {
		t.Fatalf("cursor after G = %d, want 2", m.cursor)
	}

	appendFollowEntry(&m, "four")
	if m.cursor != 3 {
		t.Fatalf("cursor after append in follow mode = %d, want 3", m.cursor)
	}
	view := SanitizeANSI(m.View())
	if !strings.Contains(view, "[following]") {
		t.Fatalf("following badge missing:\n%s", view)
	}

	m.MoveCursor(-1)
	if m.follow {
		t.Fatal("moving up did not disarm follow mode")
	}
	if m.cursor != 2 {
		t.Fatalf("cursor after moving up = %d, want 2", m.cursor)
	}
	appendFollowEntry(&m, "five")
	if m.cursor != 2 {
		t.Fatalf("cursor moved on append while follow was off: %d", m.cursor)
	}

	m.CursorBottom()
	appendFollowEntry(&m, "six")
	if m.cursor != 5 || !m.follow {
		t.Fatalf("re-armed follow gave cursor=%d follow=%v, want 5/true", m.cursor, m.follow)
	}

	if got := m.ClearAll(); got != 6 {
		t.Fatalf("ClearAll = %d, want 6", got)
	}
	if m.follow {
		t.Fatal("ClearAll left follow mode armed")
	}
}

// TestLogsMouseClickDisarmsFollow: clicking an older row is a history
// read. Follow must stop so the next refresh does not pull the cursor
// back to the tail and undo the click.
func TestLogsMouseClickDisarmsFollow(t *testing.T) {
	m := NewLogsModel()
	m.Focus()
	m.width = 100
	m.height = 30
	for _, msg := range []string{"one", "two", "three", "four"} {
		appendFollowEntry(&m, msg)
	}
	m.CursorBottom()
	if !m.follow {
		t.Fatal("setup: G did not arm follow mode")
	}

	m, _ = m.Update(tea.MouseMsg{
		X:      5,
		Y:      logsHeaderRows,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	if m.follow {
		t.Fatal("mouse click did not disarm follow mode")
	}
	if m.detail == nil || m.cursor != 0 {
		t.Fatalf("click selection: detail=%v cursor=%d, want detail open on row 0", m.detail != nil, m.cursor)
	}

	appendFollowEntry(&m, "five")
	if m.cursor != 0 {
		t.Fatalf("cursor moved after append following a click: %d, want 0", m.cursor)
	}
}
