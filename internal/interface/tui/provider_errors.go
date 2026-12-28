package tui

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// ProviderErrorCategory is the normalized shape of a provider failure.
// Every provider surfaces the same five failure modes in its own
// dialect — the classifier maps the dialect to the category, and the
// feedback names the fix in the user's context (local server vs
// hosted API).
type ProviderErrorCategory int

const (
	ProviderErrUnknown ProviderErrorCategory = iota
	ProviderErrLoad
	ProviderErrTimeout
	ProviderErrConnection
	ProviderErrRateLimit
	ProviderErrCredits
	ProviderErrAuth
	ProviderErrModelNotFound
	ProviderErrToolLoop
	ProviderErrAgentLimit
	ProviderErrContext
)

// String names the category for diagnostics entries.
func (c ProviderErrorCategory) String() string {
	switch c {
	case ProviderErrContext:
		return "context"
	case ProviderErrLoad:
		return "model-load"
	case ProviderErrToolLoop:
		return "tool-loop"
	case ProviderErrAgentLimit:
		return "agent-limit"
	case ProviderErrTimeout:
		return "timeout"
	case ProviderErrConnection:
		return "connection"
	case ProviderErrRateLimit:
		return "rate-limit"
	case ProviderErrCredits:
		return "credits"
	case ProviderErrAuth:
		return "auth"
	case ProviderErrModelNotFound:
		return "model-not-found"
	}
	return "unknown"
}

// ClassifyProviderError maps a raw provider error string to its
// category. Matching is dialect-tolerant: providers phrase the same
// failure differently ("connection refused", "network unreachable",
// "dial tcp"), so the patterns stay loose.
func ClassifyProviderError(errStr string) ProviderErrorCategory {
	s := strings.ToLower(stripOriginalProviderError(errStr))
	// Only interpret a status in HTTP context. Token counts can contain
	// the same digits (for example, "4014 new prompt tokens"). A status
	// marker may sit inside a loop recovery wrapper, so scan for a
	// delimited marker anywhere instead of only at the start.
	status := func(n int) bool {
		code := strconv.Itoa(n)
		if s == code || strings.HasPrefix(s, code+":") || strings.HasPrefix(s, code+" "+strings.ToLower(http.StatusText(n))) {
			return true
		}
		for _, prefix := range []string{"http ", "http status ", "llm api error ", "status code "} {
			marker := prefix + code
			for start := 0; start < len(s); {
				i := strings.Index(s[start:], marker)
				if i < 0 {
					break
				}
				i += start
				tail := s[i+len(marker):]
				beforeOK := i == 0 || !isASCIIAlphaNum(s[i-1])
				if beforeOK && (tail == "" || tail[0] == ':' || tail[0] == ' ') {
					return true
				}
				start = i + 1
			}
		}
		return false
	}
	switch {
	case strings.Contains(s, "no user query found"), strings.Contains(s, "context window"), strings.Contains(s, "exceed the context length"), strings.Contains(s, "context_length_exceeded"), strings.Contains(s, "prompt too long"):
		return ProviderErrContext
	case strings.Contains(s, "failed to load model"), strings.Contains(s, "fastflowlm failed to start"):
		return ProviderErrLoad
	case strings.HasPrefix(s, "tool repetition limit:"):
		return ProviderErrToolLoop
	case strings.Contains(s, "agent turn ended: blocking_limit"), strings.Contains(s, "agent turn ended: max_turns"):
		return ProviderErrAgentLimit
	case strings.Contains(s, "timeout"), strings.Contains(s, "timed out"), strings.Contains(s, "deadline"):
		return ProviderErrTimeout
	case strings.Contains(s, "connection"), strings.Contains(s, "network"), strings.Contains(s, "dial "), strings.Contains(s, "unreachable"):
		return ProviderErrConnection
	case isCreditsError(s):
		return ProviderErrCredits
	case strings.Contains(s, "rate limit"), strings.Contains(s, "quota"), strings.Contains(s, "too many requests"), status(429):
		return ProviderErrRateLimit
	case strings.Contains(s, "authentication"), strings.Contains(s, "api key"), strings.Contains(s, "unauthorized"), status(401):
		return ProviderErrAuth
	case strings.Contains(s, "model") && strings.Contains(s, "not found"), strings.Contains(s, "does not exist"), status(404):
		return ProviderErrModelNotFound
	}
	return ProviderErrUnknown
}

// stripOriginalProviderError drops the trailing "(original: ...)" refusals
// the loop appends when recovery fails, so the terminal retry error decides
// the category instead of the refusal that started recovery.
func stripOriginalProviderError(s string) string {
	for {
		i := strings.LastIndex(s, " (original: ")
		if i < 0 {
			return s
		}
		s = s[:i]
	}
}

func isASCIIAlphaNum(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9'
}

// isCreditsError distinguishes a credit/budget rejection (HTTP 402 or
// OpenRouter's limit_source metadata) from a request-rate limit (429).
// Both can include the word "quota", so credits are checked first.
func isCreditsError(s string) bool {
	for _, phrase := range []string{
		"llm api error 402",
		"insufficient credits",
		"credit balance",
		"add credits",
		"exceeds your available credits",
		"limit_source=openrouter_credits",
		"limit_source=openrouter_in_flight_budget",
		"in_flight_budget_exhausted",
		"weight_exceeds_budget",
	} {
		if strings.Contains(s, phrase) {
			return true
		}
	}
	return false
}

// ProviderErrorFeedback renders the actionable guidance for a category:
// what happened, and the fix in the user's context. Local providers
// never involve API keys — their hints point at the model server.
func ProviderErrorFeedback(category ProviderErrorCategory, errStr string, isLocal bool) string {
	switch category {
	case ProviderErrContext:
		if strings.Contains(strings.ToLower(errStr), "no user query found") {
			return "[!] The model could not find your question after context recovery.\n[>] Resend the question in this chat. See Logs for details."
		}
		return "[!] The conversation exceeded the model’s context window.\n[>] Try a smaller request or start a new chat with the essential details."
	case ProviderErrLoad:
		return "[!] " + errStr + "\n" + LoadRecovery(errStr) + "\nUse /login to change provider or model."
	case ProviderErrToolLoop:
		return "[!] Turn stopped: the model asked for the same tool call again. The repeat did not run.\n\n[>] Your conversation is kept. Send \"continue\" to resume from here."
	case ProviderErrAgentLimit:
		return "[!] The agent reached a work limit. Your conversation is preserved.\n\n[>] Review the limit notice above, then send a follow-up to continue. Use /limit only when the notice identifies a tool-call budget."
	case ProviderErrTimeout:
		if isLocal {
			return "[!] Local model timed out. Check the server logs for model loading progress before retrying."
		}
		return "[!] Model timed out. The model may be overloaded or unresponsive.\n\n" +
			"[>] Try switching models: type /model <name> or press Tab to go to Settings\n" +
			"[>] Popular alternatives: claude-3-5-sonnet, gpt-4o, deepseek-chat"
	case ProviderErrConnection:
		if isLocal {
			return "[!] Connection error. The local model server is not responding.\n\n" +
				"[>] Start it (e.g. llama-server or ollama) and verify the endpoint:\n" +
				"[>] Tab → Settings → Endpoint URL"
		}
		return "[!] Connection error. Check your internet connection and API key.\n\n" +
			"[>] Verify settings: /config or Tab → Settings\n" +
			"[>] Check API key: /config"
	case ProviderErrRateLimit:
		// Keep the provider's own sentence and metadata: "Rate limit
		// exceeded" is the same text for a free-tier daily cap, a busy
		// upstream provider, and a per-minute burst limit. The generic
		// heading alone left the user unable to tell which one it was.
		detail := strings.TrimSpace(errStr)
		if detail == "" {
			detail = "Rate limit or quota exceeded."
		}
		return "[!] " + detail + "\n\n" +
			"[>] Retry after the reset window, or switch models: /model <name>\n" +
			"[>] If the detail names an upstream provider, that endpoint is at capacity; it is not your account\n" +
			"[>] Check your account dashboard for the exact cap"
	case ProviderErrCredits:
		detail := strings.TrimSpace(errStr)
		if detail == "" {
			detail = "The provider rejected this request for credits or budget."
		}
		return "[!] " + detail + "\n\n" +
			"[>] This is a credit or budget rejection, not a request-rate limit\n" +
			"[>] Add credits or switch to another model/provider; free variants still require a positive balance\n" +
			"[>] An in-flight budget rejection clears after running requests settle; honor the Retry-After window"
	case ProviderErrAuth:
		if isLocal {
			return "[!] Local provider does not use API keys.\n\n" +
				"[>] Verify the endpoint and model in: Tab → Settings"
		}
		return "[!] Authentication failed. Your API key may be invalid.\n\n" +
			"[>] Update API key: Tab → Settings → Provider\n" +
			"[>] Check /config for current settings"
	case ProviderErrModelNotFound:
		return "[!] Model not found or unavailable.\n\n" +
			"[>] List available models: /model (with no args)\n" +
			"[>] Check supported models: /models or see docs/guides/supported_models.md"
	}
	return fmt.Sprintf("[!] Error: %s\n\n"+
		"[>] If the model isn't responding, try: /model <name>\n"+
		"[>] Or switch models via: Tab → Settings", errStr)
}

func LoadRecovery(detail string) string {
	if strings.Contains(strings.ToLower(detail), "fastflowlm") {
		return "Open lemonade logs. Other FLM models use the same backend."
	}
	return "The server could not load the model. Check its runtime logs."
}
