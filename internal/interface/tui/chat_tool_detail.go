package tui

import (
	"encoding/json"
	"strings"
)

// toolCallMarkupMarkers are protocol fragments that some models emit
// inside tool arguments when they mix XML-style tool-call syntax into an
// OpenAI-style call (for example Qwen's
// <function=bash><parameter=command>). They are never part of a real
// command or path, so the transcript cuts the display at the first one.
var toolCallMarkupMarkers = []string{
	"<parameter",
	"</parameter",
	"<function=",
	"</function",
	"<tool_call",
	"</tool_call",
}

// stripToolMarkup removes leaked XML-style tool-call markup from text
// shown in the transcript. The underlying ToolDetail is not changed:
// expanded JSON and the logs keep what the model actually sent.
func stripToolMarkup(text string) string {
	cut := -1
	for _, marker := range toolCallMarkupMarkers {
		if i := strings.Index(text, marker); i >= 0 && (cut < 0 || i < cut) {
			cut = i
		}
	}
	if cut < 0 {
		return text
	}
	return strings.TrimRight(strings.TrimSpace(text[:cut]), ":;,|- ")
}

// cleanToolDetail normalizes one tool detail for a one-line display:
// whitespace collapses to single spaces and leaked tool-call markup is
// cut from the visible text.
func cleanToolDetail(detail string) string {
	detail = strings.Join(strings.Fields(detail), " ")
	return stripToolMarkup(detail)
}

// cleanToolInputJSON strips leaked tool-call markup from string values in
// raw tool input before the expanded record pretty-prints it. Inputs
// without a leaked marker pass through byte for byte.
func cleanToolInputJSON(raw string) string {
	if !strings.Contains(raw, "<") {
		return raw
	}
	var input map[string]any
	if err := json.Unmarshal([]byte(raw), &input); err != nil {
		return raw
	}
	changed := false
	for key, value := range input {
		text, ok := value.(string)
		if !ok {
			continue
		}
		if cleaned := stripToolMarkup(text); cleaned != text {
			input[key] = cleaned
			changed = true
		}
	}
	if !changed {
		return raw
	}
	cleaned, err := json.Marshal(input)
	if err != nil {
		return raw
	}
	return string(cleaned)
}
