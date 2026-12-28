package tui

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// TestClassifyProviderError pins the taxonomy: every provider dialect
// for the same failure maps to one category.
func TestClassifyProviderError(t *testing.T) {
	cases := []struct {
		err  string
		want ProviderErrorCategory
	}{
		{"Get \"http://127.0.0.1:8080/v1/models\": dial tcp 127.0.0.1:8080: connect: connection refused", ProviderErrConnection},
		{"context deadline exceeded after 30s", ProviderErrTimeout},
		{"request timed out", ProviderErrTimeout},
		{"429 too many requests", ProviderErrRateLimit},
		{"rate limit exceeded for org", ProviderErrRateLimit},
		{"LLM API error 402: Insufficient credits", ProviderErrCredits},
		{"LLM API error 402: This request would exceed your available credits", ProviderErrCredits},
		{"LLM API error 429: Rate limit exceeded (type=rate_limit_exceeded; provider=some-upstream)", ProviderErrRateLimit},
		{"401 unauthorized: invalid api key", ProviderErrAuth},
		{"model gpt-x does not exist", ProviderErrModelNotFound},
		{"404 not found", ProviderErrModelNotFound},
		{"something entirely novel", ProviderErrUnknown},
		{"tool repetition limit: ls_recursive requested the same input 3 times", ProviderErrToolLoop},
		{"agent turn ended: blocking_limit", ProviderErrAgentLimit},
		{"agent turn ended: max_turns", ProviderErrAgentLimit},
	}
	for _, tc := range cases {
		if got := ClassifyProviderError(tc.err); got != tc.want {
			t.Errorf("ClassifyProviderError(%q) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

func TestAgentLoopFailureDoesNotSuggestChangingProviders(t *testing.T) {
	for _, text := range []string{
		"tool repetition limit: ls_recursive requested the same input 3 times; the repeated call was not executed",
		"agent turn ended: blocking_limit",
	} {
		feedback := ProviderErrorFeedback(ClassifyProviderError(text), text, true)
		if strings.Contains(feedback, "/model") || strings.Contains(feedback, "Settings") || strings.Contains(feedback, "isn't responding") {
			t.Fatalf("agent limit incorrectly blamed the provider: %s", feedback)
		}
		if !strings.Contains(feedback, "continue") {
			t.Fatalf("missing continuation guidance: %s", feedback)
		}
	}
}

// TestToolLoopStopShowsOneCalmNotice pins the end-of-turn UX for the
// repetition guard: the inline loop note and the terminal error used to
// print the same stop twice in technical wording. The transcript now
// carries one plain notice, and the answer header reads "stopped".
func TestToolLoopStopShowsOneCalmNotice(t *testing.T) {
	m := NewChatModel()
	m.width = 120
	m.height = 40
	m.viewport.Width = 120
	m.provider = "lemonade"
	model, _ := m.Update(AgentStartMsg{Timestamp: time.Now()})
	m = model.(ChatModel)
	model, _ = m.Update(AgentConnectingMsg{Endpoint: "lemonade"})
	m = model.(ChatModel)
	model, _ = m.Update(AgentChunkMsg{Text: "Let me look for patterns."})
	m = model.(ChatModel)
	model, _ = m.Update(AgentToolStartMsg{ToolID: "t1", ToolName: "bash", DisplayName: "Shell", Input: map[string]any{"command": "grep -r Update ."}})
	m = model.(ChatModel)
	model, _ = m.Update(AgentToolDoneMsg{ToolID: "t1", Success: false, Output: "The repetition guard stopped this batch."})
	m = model.(ChatModel)
	model, _ = m.Update(AgentSystemNoteMsg{Text: "[Tool loop detected: bash was called 2 times with identical input. The repeated call was not executed.]"})
	m = model.(ChatModel)
	m.elapsed = 2 * time.Second
	model, _ = m.Update(AgentErrorMsg{Error: errors.New("tool repetition limit: bash requested the same input 2 times; the repeated call was not executed")})
	m = model.(ChatModel)

	notices := 0
	var notice string
	for _, msg := range m.messages {
		if strings.Contains(msg.Content, "[Tool loop detected") || strings.Contains(msg.Content, "tool repetition limit") {
			t.Fatalf("raw loop jargon left in transcript: %q", msg.Content)
		}
		if msg.Role == "system" && strings.Contains(msg.Content, "Turn stopped") {
			notices++
			notice = msg.Content
		}
	}
	if notices != 1 {
		t.Fatalf("turn-stop notices = %d, want 1", notices)
	}
	if !strings.Contains(notice, "continue") {
		t.Fatalf("stop notice has no resume step: %q", notice)
	}
	stopped := false
	for _, msg := range m.messages {
		if msg.Role == "assistant" && msg.Stopped {
			stopped = true
			if header := m.renderAssistantHeader(msg); !strings.Contains(header, "stopped") {
				t.Fatalf("stopped turn header = %q, want a stopped marker", header)
			}
			break
		}
	}
	if !stopped {
		t.Fatal("assistant message did not record that the turn stopped")
	}
}

// TestProviderErrorFeedbackLocalHosted pins the context split: the same
// connection failure points local users at their server and hosted
// users at their key.
func TestProviderErrorFeedbackLocalHosted(t *testing.T) {
	local := ProviderErrorFeedback(ProviderErrConnection, "dial tcp", true)
	hosted := ProviderErrorFeedback(ProviderErrConnection, "dial tcp", false)
	if !strings.Contains(local, "local model server") {
		t.Errorf("local feedback lost the server hint: %q", local)
	}
	if !strings.Contains(hosted, "API key") {
		t.Errorf("hosted feedback lost the key hint: %q", hosted)
	}
	if local == hosted {
		t.Error("local and hosted feedback must differ")
	}
}

// TestRateLimitFeedbackKeepsTheProviderDetail pins the diagnosis
// contract from the OpenRouter report: the pane must show whether the
// 429 came from the platform free-tier cap, an upstream provider, or a
// credit/budget rejection. The old feedback replaced all of that with
// one generic sentence.
func TestRateLimitFeedbackKeepsTheProviderDetail(t *testing.T) {
	detail := "LLM API error 429: Rate limit exceeded (type=rate_limit_exceeded; provider=some-upstream; remaining=0; reset=42)"
	feedback := ProviderErrorFeedback(ProviderErrRateLimit, detail, false)
	if !strings.Contains(feedback, "some-upstream") || !strings.Contains(feedback, "remaining=0") {
		t.Fatalf("rate-limit feedback dropped the provider detail: %q", feedback)
	}
	if !strings.Contains(feedback, "upstream provider") {
		t.Fatalf("rate-limit feedback does not explain upstream capacity: %q", feedback)
	}

	credits := ProviderErrorFeedback(ProviderErrCredits, "LLM API error 402: Insufficient credits", false)
	if !strings.Contains(credits, "not a request-rate limit") {
		t.Fatalf("credits feedback mislabels a 402 as a rate limit: %q", credits)
	}
	if !strings.Contains(credits, "Insufficient credits") {
		t.Fatalf("credits feedback dropped the provider sentence: %q", credits)
	}
}

// TestOpenRouterRateLimitPaneShowsTheCause is the user-facing check for
// the OpenRouter report: the transcript must carry the provider's own
// limit detail and the free-tier numbers, not just "rate limit".
func TestOpenRouterRateLimitPaneShowsTheCause(t *testing.T) {
	m := NewChatModel()
	m.provider = "openrouter"
	serviceErr := errors.New("LLM API error 429: Rate limit exceeded (type=rate_limit_exceeded; remaining=0; reset=42)")

	model, _ := m.Update(AgentErrorMsg{Error: serviceErr})
	m = model.(ChatModel)
	if len(m.messages) == 0 {
		t.Fatal("provider error added no transcript message")
	}
	pane := m.messages[len(m.messages)-1].Content
	for _, want := range []string{"remaining=0", "reset=42", "20 requests/min", "50/day", "openrouter.ai/settings/credits"} {
		if !strings.Contains(pane, want) {
			t.Fatalf("rate-limit pane = %q, missing %q", pane, want)
		}
	}
}

// TestCreditsFailureIsNotLabeledRateLimit keeps a 402 from sending the
// user hunting for a request-rate window that does not exist.
func TestCreditsFailureIsNotLabeledRateLimit(t *testing.T) {
	m := NewChatModel()
	m.provider = "openrouter"
	serviceErr := errors.New("LLM API error 402: Insufficient credits")

	model, _ := m.Update(AgentErrorMsg{Error: serviceErr})
	m = model.(ChatModel)
	pane := m.messages[len(m.messages)-1].Content
	if strings.Contains(pane, "Rate limit or quota exceeded") {
		t.Fatalf("402 was labeled a rate limit: %q", pane)
	}
	if !strings.Contains(pane, "credit or budget rejection") {
		t.Fatalf("402 pane does not name the credits cause: %q", pane)
	}
}

// TestProviderErrorFeedbackNamesTheFix pins the actionability bar: the
// guidance names the command that fixes it, not just the feeling.
func TestProviderErrorFeedbackNamesTheFix(t *testing.T) {
	for _, category := range []ProviderErrorCategory{
		ProviderErrTimeout, ProviderErrRateLimit, ProviderErrCredits, ProviderErrAuth, ProviderErrModelNotFound,
	} {
		feedback := ProviderErrorFeedback(category, "x", false)
		if !strings.Contains(feedback, "[>]") {
			t.Errorf("%v feedback has no actionable hint: %q", category, feedback)
		}
	}
}

func TestTokenCountsAreNotHTTPStatuses(t *testing.T) {
	for _, msg := range []string{"4014 new prompt tokens", "1429 tokens", "4040 characters", "401 new tokens"} {
		if got := ClassifyProviderError(msg); got != ProviderErrUnknown {
			t.Errorf("%q: %v", msg, got)
		}
	}
	msg := "recovery failed: No user query found in messages (original: 4014 new prompt tokens)"
	feedback := ProviderErrorFeedback(ClassifyProviderError(msg), msg, true)
	if !strings.Contains(feedback, "Resend") || strings.Contains(feedback, "API key") {
		t.Fatal(feedback)
	}
}

// TestWrappedRecoveryStatusIsClassified: the loop prefixes retry failures
// with "recovery failed after N attempts:", so HTTP-status markers must be
// recognized inside the wrapper, not only at the start of the string.
func TestWrappedRecoveryStatusIsClassified(t *testing.T) {
	cases := []struct {
		err  string
		want ProviderErrorCategory
	}{
		{"recovery failed after 1 attempts: LLM API error 401: access rejected (original: max_output_tokens exceeded)", ProviderErrAuth},
		{"recovery failed after 1 attempts: LLM API error 404: missing (original: max_output_tokens exceeded)", ProviderErrModelNotFound},
		{"recovery failed after 1 attempts: LLM API error 429: slow down (original: max_output_tokens exceeded)", ProviderErrRateLimit},
		{"recovery failed after 1 attempts: 4014 new prompt tokens", ProviderErrUnknown},
	}
	for _, tc := range cases {
		if got := ClassifyProviderError(tc.err); got != tc.want {
			t.Errorf("ClassifyProviderError(%q) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

// TestRecoveryClassificationUsesTerminalFailure: the retry error decides the
// category; an "(original: ...)" context refusal must not mask a connection
// failure, while a terminal context failure still gets context guidance.
func TestRecoveryClassificationUsesTerminalFailure(t *testing.T) {
	conn := "recovery failed after 2 attempts: dial tcp 127.0.0.1:8080: connect: connection refused (original: LLM API error 400: context_length_exceeded)"
	if got := ClassifyProviderError(conn); got != ProviderErrConnection {
		t.Fatalf("connection retry failure with context refusal = %v, want connection", got)
	}
	feedback := ProviderErrorFeedback(ProviderErrConnection, conn, true)
	if !strings.Contains(feedback, "local model server") || strings.Contains(feedback, "exceeded the model") {
		t.Fatalf("connection retry failure used context guidance: %q", feedback)
	}
	terminalContext := "recovery failed after 1 attempts: LLM API error 400: context_length_exceeded (original: LLM API error 400: context_length_exceeded)"
	if got := ClassifyProviderError(terminalContext); got != ProviderErrContext {
		t.Fatalf("terminal context retry failure = %v, want context", got)
	}
	if got := ClassifyProviderError("LLM API error 400: context_length_exceeded"); got != ProviderErrContext {
		t.Fatalf("plain context error = %v, want context", got)
	}
}
