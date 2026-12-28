package tui

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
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

const (
	// toolOutputMaxBytes bounds the tool-result tail kept on a chat
	// message. The expanded record only shows the last few lines; a
	// marathon session must not hold whole command outputs per call.
	toolOutputMaxBytes = 4096
	// toolRecordOutputLines is how many result lines an expanded record
	// shows before summarizing the rest with an ellipsis row.
	toolRecordOutputLines = 8
)

// toolOutputTail returns a bounded, sanitized tail of a completed tool
// result for the expanded record. The tail is where failures and final
// summaries land; a truncated tail starts on a line boundary.
func toolOutputTail(output string) string {
	output = strings.TrimSpace(SanitizeTerminalText(output))
	if output == "" {
		return ""
	}
	if len(output) <= toolOutputMaxBytes {
		return output
	}
	tail := output[len(output)-toolOutputMaxBytes:]
	for len(tail) > 0 && !utf8.RuneStart(tail[0]) {
		tail = tail[1:]
	}
	if idx := strings.IndexByte(tail, '\n'); idx >= 0 && idx+1 < len(tail) {
		tail = tail[idx+1:]
	}
	return tail
}

// toolInputRepeatsDetail reports whether the raw input JSON adds nothing
// beyond the detail line already shown — for example bash's
// {"command":"..."} when the command is on the line above. The expanded
// record then shows the call once instead of twice.
func toolInputRepeatsDetail(msg ChatMessage, detail string) bool {
	if detail == "" || msg.ToolInputJSON == "" {
		return false
	}
	var input map[string]any
	if err := json.Unmarshal([]byte(msg.ToolInputJSON), &input); err != nil {
		return false
	}
	if len(input) != 1 {
		return false
	}
	for _, value := range input {
		text, ok := value.(string)
		if !ok {
			return false
		}
		text = cleanToolDetail(text)
		return text != "" && strings.Contains(detail, text)
	}
	return false
}

// renderToolOutputBlock renders the bounded tail of a tool result for
// the expanded record: a dim label, up to toolRecordOutputLines lines,
// and a leading ellipsis row when earlier lines were cut.
func renderToolOutputBlock(msg ChatMessage) string {
	output := strings.TrimSpace(msg.ToolOutput)
	if output == "" {
		return ""
	}
	lines := strings.Split(output, "\n")
	cut := false
	if len(lines) > toolRecordOutputLines {
		lines = lines[len(lines)-toolRecordOutputLines:]
		cut = true
	}
	var b strings.Builder
	b.WriteString("\n" + ToolTimeStyle.Render("  │  output:"))
	if cut {
		b.WriteString("\n" + ToolTimeStyle.Render("  │  …"))
	}
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			b.WriteString("\n" + ToolTimeStyle.Render("  │"))
			continue
		}
		b.WriteString("\n" + ToolTimeStyle.Render("  │  ") + line)
	}
	return b.String()
}
