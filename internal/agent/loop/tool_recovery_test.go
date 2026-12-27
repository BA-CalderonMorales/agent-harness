package loop

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/record"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
)

func TestContextRecoveryDuringWebFetch(t *testing.T) {
	l := NewLoop(&failOnSummaryClient{t: t})
	msgs := []types.Message{userText("Research recent agent updates"), assistantText("Which source?"), userText("Search the web")}
	s := &loopState{messages: msgs, record: record.Fold(msgs), toolUseContext: edgeToolContext(nil)}
	for round := range 3 {
		for j := range 4 {
			id := fmt.Sprintf("fetch-%d-%d", round, j)
			s.add(assistantToolCall(id, "web_fetch", map[string]any{"url": "https://example.org"}), toolResult(id, strings.Repeat("page ", 1600), false))
		}
		out, err := l.compactAfterRefusal(context.Background(), s)
		if err != nil {
			t.Fatal(err)
		}
		if !out.changed() || out.AfterTokens >= out.BeforeTokens {
			t.Fatal("history did not shrink")
		}
		checkWebTurn(t, s.messages)
	}
}

func checkWebTurn(t *testing.T, msgs []types.Message) {
	t.Helper()
	if len(msgs) < 4 || msgs[0].Role != types.RoleSystem || msgs[1].Role != types.RoleUser || firstText(msgs[1:]) != "Search the web" {
		t.Fatal("missing user query before tool exchange")
	}
	pending := map[string]bool{}
	for _, m := range msgs[2:] {
		for _, b := range m.Content {
			switch x := b.(type) {
			case types.ToolUseBlock:
				pending[x.ID] = true
			case types.ToolResultBlock:
				if !pending[x.ToolUseID] {
					t.Fatal("orphan result", x.ToolUseID)
				}
				delete(pending, x.ToolUseID)
			default:
				t.Fatal("unexpected block in tool exchange")
			}
		}
	}
	if len(pending) != 0 {
		t.Fatal("missing results", pending)
	}
}

// Opt in explicitly. Use synthetic pages and a loopback model, never a saved session.
func TestLemonadeCompactedWebTurn(t *testing.T) {
	model := os.Getenv("AH_EVAL_LEMONADE_MODEL")
	if model == "" {
		t.Skip("set AH_EVAL_LEMONADE_MODEL to run the local model check")
	}
	msgs := []types.Message{userText("Find recent agent updates"), assistantText("Which source?"), userText("Which city hosts the event? Answer with just the city.")}
	for i := range 4 {
		id := fmt.Sprintf("page-%d", i)
		msgs = append(msgs, assistantToolCall(id, "web_fetch", map[string]any{"url": "https://example.org"}), toolResult(id, strings.Repeat("background ", 750)+"The event is in Lisbon.", false))
	}
	state := &loopState{messages: msgs, record: record.Fold(msgs), toolUseContext: edgeToolContext(nil)}
	l := NewLoop(&failOnSummaryClient{t: t})
	out, err := l.compactAfterRefusal(context.Background(), state)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client := llm.NewHTTPClientWithBaseURL("lemonade", "", "http://127.0.0.1:13305/v1")
	events, err := client.Stream(ctx, llm.Request{Model: model, Messages: out.Messages, MaxTokens: 512, TemperatureSet: true})
	if err != nil {
		t.Fatal(err)
	}
	var reply strings.Builder
	for event := range events {
		switch e := event.(type) {
		case types.LLMError:
			t.Fatal(e.Error)
		case types.LLMTextDelta:
			reply.WriteString(e.Delta)
		}
	}
	t.Logf("%s · %d → %d estimated tokens · %q", model, out.BeforeTokens, out.AfterTokens, reply.String())
	if !strings.Contains(strings.ToLower(reply.String()), "lisbon") {
		t.Fatal("missing city from tool result")
	}
}

func TestSummaryRecoveryKeepsWebQueryAndParallelResults(t *testing.T) {
	l := NewLoop(&compactionContractClient{compactionSummary: "Source research"})
	msgs := []types.Message{userText("Research recent agent updates"), assistantText(strings.Repeat("initial research ", 2000)), userText("Search the web")}
	batch := assistantToolCall("one", "web_fetch", nil)
	batch.Content = append(batch.Content, types.ToolUseBlock{ID: "two", Name: "web_fetch"})
	msgs = append(msgs, batch, toolResult("one", strings.Repeat("page ", 500), false), toolResult("two", strings.Repeat("page ", 500), false))
	state := &loopState{messages: msgs, toolUseContext: edgeToolContext(nil)}
	l.Config.BlockingTokenLimit = 2400
	if _, err := l.compactAfterRefusal(context.Background(), state); err != nil {
		t.Fatal(err)
	}
	checkWebTurn(t, state.messages)
}
