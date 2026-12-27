package tui

import (
	"strings"
	"testing"
	"time"
)

// These tests pin the display cleanup for leaked XML-style tool-call
// markup. A small local model can mix <function=...><parameter=...>
// tags into a normal tool call; the transcript must show the real target,
// not protocol fragments.

func TestCleanToolDetailStripsLeakedToolMarkup(t *testing.T) {
	leaked := `Listing /home/bmoe/Projects/agent-harness <parameter> <function=bash> <parameter=command> find /home/bmoe/Projects/agent-harness -type f -name "*.go" | head -50 recursively`
	if got := cleanToolDetail(leaked); got != "Listing /home/bmoe/Projects/agent-harness" {
		t.Fatalf("cleanToolDetail(leaked) = %q, want the real directory", got)
	}
	cases := []struct{ in, want string }{
		{"printf first\n\tprintf second", "printf first printf second"},
		{"go test ./... 2>&1 | tail -40", "go test ./... 2>&1 | tail -40"},
		{"<parameter=path>foo</parameter>", ""},
		{"Listing /tmp: <function=read>", "Listing /tmp"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := cleanToolDetail(tc.in); got != tc.want {
			t.Errorf("cleanToolDetail(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestToolRowCleansLeakedMarkup(t *testing.T) {
	m := NewChatModel()
	started := time.Date(2026, 12, 27, 16, 26, 14, 0, time.UTC)
	leaked := `Listing /home/bmoe/Projects/agent-harness <parameter> <function=bash> <parameter=command> find . -name "*.go"`
	row := ansiStrip(m.formatToolContentAt(140, "List Files", leaked, ToolStatusSuccess, started, 0))
	for _, bad := range []string{"<parameter", "<function="} {
		if strings.Contains(row, bad) {
			t.Fatalf("tool row leaked %q: %q", bad, row)
		}
	}
	if !strings.Contains(row, "Listing /home/bmoe/Projects/agent-harness") {
		t.Fatalf("tool row lost the real target: %q", row)
	}
}

func TestGroupedToolRowsCleanMarkupAndNewlines(t *testing.T) {
	m := NewChatModel()
	msg := ChatMessage{
		Role: "tool", ToolName: "ls_recursive", ToolStatus: ToolStatusSuccess,
		ToolDetail: "Listing /tmp\n<parameter=command>rm -rf /tmp/x",
	}
	rows := m.toolGroupRowsAt(msg, 80)
	if len(rows) != 1 {
		t.Fatalf("toolGroupRowsAt returned %d rows, want 1", len(rows))
	}
	if strings.ContainsAny(rows[0], "\n<") {
		t.Fatalf("grouped sub-row kept raw markup or a newline: %q", rows[0])
	}
	if !strings.Contains(rows[0], "Listing /tmp") {
		t.Fatalf("grouped sub-row lost the real target: %q", rows[0])
	}
}

func TestExpandedRecordCleansLeakedMarkup(t *testing.T) {
	m := NewChatModel()
	msg := ChatMessage{
		ID: "call-1", Role: "tool", ToolName: "ls_recursive", ToolDisplayName: "List Files",
		ToolStatus: ToolStatusError, ToolElapsed: time.Second,
		ToolDetail:    `Listing /tmp <parameter> <function=bash> find .`,
		ToolInputJSON: `{"path":"/tmp <parameter=command>rm -rf /tmp/x","depth":2}`,
	}
	record := ansiStrip(m.renderToolExpansion(msg))
	if strings.Contains(record, "<parameter") {
		t.Fatalf("expanded record kept leaked markup:\n%s", record)
	}
	if !strings.Contains(record, "Listing /tmp") || !strings.Contains(record, `"/tmp"`) {
		t.Fatalf("expanded record lost the real target:\n%s", record)
	}
}
