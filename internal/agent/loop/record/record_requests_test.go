package record

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/record"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

func request(text string) types.Message {
	return types.Message{Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: text}}}
}

func TestEarlierUserRequestsGoal(t *testing.T) {
	prefix := strings.Repeat("界", record.MaxGoal-2)
	for _, tc := range []struct{ name, goal, change string }{
		{"literal", "Plan…", "Plan B instead"},
		{"only ellipsis", "…", "Use SQLite"},
		{"normalized", " Plan  A…\n", "Plan A with fewer steps"},
		{"exact limit", prefix + "a…", "Use SQLite"},
		{"clipped at space", prefix + " more", "Use SQLite"},
		{"clipped inside word", prefix + "abc", "Use SQLite"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msgs := []types.Message{request(tc.goal), request(tc.change)}
			if got := EarlierUserRequests(msgs, record.Fold(msgs).Goal); !slices.Equal(got, []string{tc.change}) {
				t.Fatalf("got %q, want only %q", got, tc.change)
			}
		})
	}
}

func TestEarlierUserRequestsSharedClippedPrefix(t *testing.T) {
	prefix := strings.Repeat("x", record.MaxGoal)
	first := request(prefix + " use JSON")
	goal := record.Fold([]types.Message{first}).Goal
	summary := types.Message{Role: types.RoleSystem, Content: []types.ContentBlock{types.TextBlock{Text: SummaryLead + "Goal: " + goal}}}
	for _, start := range []types.Message{first, summary} {
		got := EarlierUserRequests([]types.Message{start, request(prefix + " use SQLite")}, goal)
		if len(got) != 1 || !strings.HasSuffix(got[0], "use SQLite") || utf8.RuneCountInString(got[0]) > MaxCarriedRequestRunes {
			t.Fatalf("lost the edited ending: %q", got)
		}
	}
}

func TestEarlierUserRequestsUnicodeAndToolResults(t *testing.T) {
	full := strings.Repeat("界", MaxCarriedRequestRunes)
	mixed := request("keep")
	mixed.Content = append(mixed.Content, types.ToolResultBlock{Content: "ignore"}, types.TextBlock{Text: "this"})
	got := EarlierUserRequests([]types.Message{mixed, request(full), request(full + "a")}, "")
	want := []string{"keep this", full, strings.Repeat("界", MaxCarriedRequestRunes-1) + "…"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBodyDropsOldestAtMinimumBudget(t *testing.T) {
	rec := record.Fold([]types.Message{request("Build")})
	requests := []string{"older instruction", "newer instruction"}
	budget := MinSummaryTokens + EstimateText(requestsSection(requests))
	for i := range 2 {
		got := Body(rec, requests, budget-i)
		if !strings.HasSuffix(got, requestsSection(requests[i:])) || !strings.Contains(got, "Goal: Build") || EstimateText(got) > budget-i {
			t.Fatalf("budget %d: got %q", budget-i, got)
		}
	}
}
