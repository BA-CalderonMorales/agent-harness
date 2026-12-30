package tools

import "testing"

func TestSanitizeLLMToolArg(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "strips parameter and param leaks",
			in:   "weather Omaha Nebraska current forecast </parameter> <param=max_results> 5",
			want: "weather Omaha Nebraska current forecast",
		},
		{
			name: "case insensitive tag stripping",
			in:   "OpenAI subagent ordeal <PARAM=max_results> 5",
			want: "OpenAI subagent ordeal",
		},
		{
			name: "strips function and tool_call leaks across newlines",
			in:   "https://wttr.in/Omaha\n</function></tool_call>",
			want: "https://wttr.in/Omaha",
		},
		{
			name: "normalizes tabs and newlines",
			in:   "  git status\t&&\ngit log  ",
			want: "git status && git log",
		},
		{
			name: "preserves ordinary angle brackets",
			in:   "normal <tag> query",
			want: "normal <tag> query",
		},
		{
			name: "preserves multibyte utf8 prefix safely",
			in:   "café weather </parameter>",
			want: "café weather",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SanitizeLLMToolArg(tc.in); got != tc.want {
				t.Fatalf("SanitizeLLMToolArg(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
