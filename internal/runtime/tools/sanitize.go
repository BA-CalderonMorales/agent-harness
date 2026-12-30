package tools

import "strings"

var leakedXMLMarkers = []string{
	"</parameter",
	"<parameter",
	"<param=",
	"</param",
	"</function",
	"<function=",
	"</tool_call",
	"<tool_call",
}

// SanitizeLLMToolArg strips leaked local-model XML parameter/tool-call tags
// and control whitespace from routing or target tool arguments (paths, URLs,
// queries, patterns, shell commands). Do not apply to file contents or edit
// replacement strings where XML tags may be legitimate source text.
func SanitizeLLMToolArg(raw string) string {
	low := lowerASCII(raw)
	cut := len(raw)
	for _, m := range leakedXMLMarkers {
		if idx := strings.Index(low, m); idx >= 0 && idx < cut {
			cut = idx
		}
	}
	clean := raw[:cut]
	clean = strings.ReplaceAll(clean, "\r", " ")
	clean = strings.ReplaceAll(clean, "\n", " ")
	clean = strings.ReplaceAll(clean, "\t", " ")
	return strings.TrimSpace(clean)
}

func lowerASCII(s string) string {
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
	}
	return string(b)
}
