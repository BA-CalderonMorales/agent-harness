package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

func TestRequireServeToken(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := requireServeToken(next, "secret-token")

	cases := []struct {
		name   string
		header string
		query  string
		want   int
	}{
		{name: "missing", want: http.StatusUnauthorized},
		{name: "wrong header", header: "nope", want: http.StatusUnauthorized},
		{name: "header", header: "secret-token", want: http.StatusOK},
		{name: "query", query: "?token=secret-token", want: http.StatusOK},
		{name: "wrong query", query: "?token=wrong", want: http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/state"+tc.query, nil)
			if tc.header != "" {
				req.Header.Set("X-AH-Token", tc.header)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestServeSecurityHeaders(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	serveSecurityHeaders(next).ServeHTTP(rec, req)

	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"X-Frame-Options":        "DENY",
	}
	for name, value := range want {
		if got := rec.Header().Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("Content-Security-Policy = %q", csp)
	}
}

func TestIsLoopbackEndpoint(t *testing.T) {
	cases := map[string]bool{
		"http://127.0.0.1:8080/v1":    true,
		"http://localhost:11434/v1":   true,
		"http://[::1]:8080/v1":        true,
		"http://192.168.1.20:8080/v1": false,
		"https://api.openai.com/v1":   false,
		"":                            false,
		"://bad":                      false,
	}
	for raw, want := range cases {
		if got := isLoopbackEndpoint(raw); got != want {
			t.Errorf("isLoopbackEndpoint(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestValidateMobileSetting(t *testing.T) {
	cases := []struct {
		key, value string
		ok         bool
	}{
		{"permissions", "workspace-write", true},
		{"permissions", "root", false},
		{"execution_mode", "interactive", true},
		{"execution_mode", "always", false},
		{"reasoning_effort", "high", true},
		{"reasoning_effort", "max", false},
		{"temperature", "0.7", true},
		{"temperature", "2.5", false},
		{"max_tokens", "4096", true},
		{"max_tokens", "0", false},
		{"perm_execute", "true", true},
		{"perm_execute", "yes", false},
		{"endpoint_url", "http://192.168.1.20:8080/v1", true},
		{"endpoint_url", "  ", false},
		{"model", "demo-1.0", true},
		{"model", "", false},
	}
	for _, tc := range cases {
		err := validateMobileSetting(tc.key, tc.value)
		if tc.ok && err != nil {
			t.Errorf("validateMobileSetting(%q, %q) = %v, want nil", tc.key, tc.value, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("validateMobileSetting(%q, %q) = nil, want error", tc.key, tc.value)
		}
	}
}

func TestCopyStateLockedKeepsEmptySlicesAsArrays(t *testing.T) {
	hub := &serveHub{}
	st := hub.copyStateLocked()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"sessions":[]`, `"settings":[]`, `"transcript":[]`} {
		if !strings.Contains(string(raw), field) {
			t.Errorf("state JSON missing %s: %s", field, raw)
		}
	}
}

func TestTranscriptFromMessagesRestoresConversation(t *testing.T) {
	messages := []types.Message{
		{Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: "hello"}}},
		{Role: types.RoleAssistant, Content: []types.ContentBlock{
			types.TextBlock{Text: "checking"},
			types.ToolUseBlock{ID: "call_1", Name: "write", Input: map[string]any{"file_path": "hello.txt"}},
		}},
		{Role: types.RoleSystem, Content: []types.ContentBlock{types.TextBlock{Text: "note"}}},
	}
	items := transcriptFromMessages(messages)
	if len(items) != 4 {
		t.Fatalf("items = %d, want 4: %+v", len(items), items)
	}
	wantRoles := []string{"user", "assistant", "tool", "system"}
	for i, want := range wantRoles {
		if items[i].Role != want {
			t.Errorf("items[%d].Role = %q, want %q", i, items[i].Role, want)
		}
	}
	if items[2].Tool != "write" || !strings.Contains(items[2].Text, "hello.txt") {
		t.Errorf("tool item = %+v", items[2])
	}
}
