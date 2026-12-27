package web

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConfiguredSearXNGSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "latest OpenAI news" || r.URL.Query().Get("format") != "json" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{map[string]string{"title": "Source", "url": "https://example.org/story", "content": "Readable summary"}}})
	}))
	defer server.Close()
	t.Setenv(allowPrivateFetchEnv, "1")
	t.Setenv(searchEndpointEnv, server.URL+"/search")
	if !WebSearchTool.Capabilities.IsEnabled() {
		t.Fatal("configured search should be enabled")
	}
	got, err := searchWeb(context.Background(), "latest OpenAI news")
	if err != nil || !strings.Contains(got, "https://example.org/story") || !strings.Contains(got, "Readable summary") {
		t.Fatalf("result=%q err=%v", got, err)
	}
}

func TestSearchDisabledWithoutEndpoint(t *testing.T) {
	t.Setenv(searchEndpointEnv, "")
	if WebSearchTool.Capabilities.IsEnabled() {
		t.Fatal("search should be disabled without endpoint")
	}
	_, err := searchWeb(context.Background(), "test")
	if err == nil || !strings.Contains(err.Error(), "Configure AGENT_HARNESS_SEARCH_ENDPOINT") {
		t.Fatalf("error=%v", err)
	}
}

func TestSearchRejectsEmptyAndBadResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "not-json") }))
	defer server.Close()
	t.Setenv(allowPrivateFetchEnv, "1")
	t.Setenv(searchEndpointEnv, server.URL)
	if _, err := searchWeb(context.Background(), "test"); err == nil || !strings.Contains(err.Error(), "invalid SearXNG JSON") {
		t.Fatalf("error=%v", err)
	}
}

func TestUnavailableSearchCannotReportPlaceholderSuccess(t *testing.T) {
	t.Setenv(searchEndpointEnv, "")
	if WebSearchTool.Capabilities.IsEnabled() {
		t.Fatal("unconfigured search must not be advertised")
	}
	result, err := WebSearchTool.Call(map[string]any{"query": "Omaha weather today"}, tools.Context{AbortController: context.Background()}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "Configure AGENT_HARNESS_SEARCH_ENDPOINT") || result.Data != nil {
		t.Fatalf("unconfigured search claimed a result: %+v %v", result, err)
	}
}
