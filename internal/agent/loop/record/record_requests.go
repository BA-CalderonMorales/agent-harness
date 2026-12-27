package record

import (
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/record"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

const (
	// MaxCarriedRequests is how many of the removed user requests ride along
	// with the record, newest first kept.
	MaxCarriedRequests = 4

	// MaxCarriedRequestRunes clips each carried request to one short line.
	MaxCarriedRequestRunes = 120

	CarriedRequestsTitle = "\nEarlier user requests:"
)

// EarlierUserRequests lists the user's own words in the removed history,
// oldest first, newest few only. The record keeps the goal and a few
// constraint sentences, but a later instruction such as a changed technology
// choice is neither, so without this a compaction would silently drop it.
//
// The message that is the record's goal is skipped; any other user message is
// a request, including the first one left after an earlier compaction. A
// record message from an earlier compaction contributes the requests it
// carried, so they survive every later compaction too. Tool results are
// user-role messages as well; only text blocks count.
func EarlierUserRequests(removed []types.Message, goal string) []string {
	var out []string
	for _, m := range removed {
		switch m.Role {
		case types.RoleSystem:
			out = append(out, carriedIn(m)...)
			continue
		case types.RoleUser:
		default:
			continue
		}
		var text strings.Builder
		for _, b := range m.Content {
			if tb, ok := b.(types.TextBlock); ok {
				text.WriteString(tb.Text)
				text.WriteByte(' ')
			}
		}
		line := strings.Join(strings.Fields(text.String()), " ")
		if line == "" || isGoal(line, goal) {
			continue
		}
		out = append(out, clipRequest(line))
	}
	if len(out) > MaxCarriedRequests {
		out = out[len(out)-MaxCarriedRequests:]
	}
	return out
}

// isGoal reports whether a whitespace-collapsed message is the one the record
// took its goal from. The record clips a long goal and ends it with "…".
func isGoal(line, goal string) bool {
	if goal == "" {
		return false
	}
	if line == goal {
		return true
	}
	head, cut := strings.CutSuffix(goal, "…")
	return cut && strings.HasPrefix(line, strings.TrimRight(head, " "))
}

// carriedIn returns the requests an earlier record message carried.
func carriedIn(m types.Message) []string {
	var out []string
	for _, b := range m.Content {
		tb, ok := b.(types.TextBlock)
		if !ok || !strings.HasPrefix(tb.Text, SummaryLead) {
			continue
		}
		_, section, found := strings.Cut(tb.Text, CarriedRequestsTitle)
		if !found {
			continue
		}
		for _, line := range strings.Split(section, "\n") {
			if req, ok := strings.CutPrefix(line, "- "); ok && req != "" {
				out = append(out, req)
			}
		}
	}
	return out
}

func clipRequest(line string) string {
	if r := []rune(line); len(r) > MaxCarriedRequestRunes {
		return string(r[:MaxCarriedRequestRunes-1]) + "…"
	}
	return line
}

func requestsSection(reqs []string) string {
	if len(reqs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(CarriedRequestsTitle)
	for _, r := range reqs {
		b.WriteString("\n- ")
		b.WriteString(r)
	}
	return b.String()
}

const (
	// MinSummaryTokens is where shrinking the render stops and the
	// recent suffix starts losing messages instead.
	MinSummaryTokens = 24

	// SummaryLead opens the replacement system message for record compaction.
	SummaryLead = "Earlier turns were removed to fit the context window; this record replaces them.\n"
)

// EstimateText is the repo's four-characters-per-token estimate for a string.
func EstimateText(s string) int {
	return (len(s) + 3) / 4
}

// Body renders the record and the carried requests into one body of at
// most tokens estimated tokens. The oldest carried requests give way first
// when the record needs the room; the record is never starved below the
// minimum render for them.
func Body(rec record.Record, reqs []string, tokens int) string {
	for n := len(reqs); n >= 0; n-- {
		section := requestsSection(reqs[len(reqs)-n:])
		room := tokens - EstimateText(section)
		if n > 0 && room < MinSummaryTokens {
			continue
		}
		return record.Render(rec, room) + section
	}
	return ""
}
