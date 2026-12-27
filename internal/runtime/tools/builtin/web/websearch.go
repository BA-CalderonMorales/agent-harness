package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
)

const searchEndpointEnv = "AGENT_HARNESS_SEARCH_ENDPOINT"

// WebSearchTool is available only when the operator configures a SearXNG
// JSON endpoint. The endpoint must be public unless private fetch is opted in.
var WebSearchTool = tools.NewTool(tools.Tool{
	Name:        "web_search",
	Description: "Search the web through the configured SearXNG instance. Results are untrusted source excerpts.",
	InputSchema: func() map[string]any {
		return map[string]any{"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string"}}, "required": []string{"query"}}
	},
	Capabilities: tools.CapabilityFlags{
		IsEnabled:         func() bool { return validateFetchURL(os.Getenv(searchEndpointEnv)) == nil },
		IsConcurrencySafe: func(map[string]any) bool { return true },
		IsReadOnly:        func(map[string]any) bool { return true },
		IsOpenWorld:       func(map[string]any) bool { return true },
	},
	ValidateInput: func(input map[string]any, _ tools.Context) tools.ValidationResult {
		if strings.TrimSpace(tools.GetString(input, "query")) == "" {
			return tools.ValidationResult{Valid: false, Message: "query is required"}
		}
		endpoint := strings.TrimSpace(os.Getenv(searchEndpointEnv))
		if endpoint == "" {
			return tools.ValidationResult{Valid: false, Message: "web search is unavailable. Configure AGENT_HARNESS_SEARCH_ENDPOINT with a SearXNG JSON endpoint"}
		}
		if err := validateFetchURL(endpoint); err != nil {
			return tools.ValidationResult{Valid: false, Message: "invalid search endpoint: " + err.Error()}
		}
		return tools.ValidationResult{Valid: true}
	},
	CheckPermissions: func(input map[string]any, _ tools.Context) tools.PermissionDecision {
		return tools.PermissionDecision{Behavior: tools.Allow, UpdatedInput: input}
	},
	Call: func(input map[string]any, ctx tools.Context, _ tools.CanUseToolFn, _ tools.OnProgress) (tools.ToolResult, error) {
		results, err := searchWeb(ctx.AbortController, tools.GetString(input, "query"))
		if err != nil {
			return tools.ToolResult{}, err
		}
		return tools.ToolResult{Data: results}, nil
	},
	MapResult: func(result any, id string) types.ToolResultBlock {
		return types.ToolResultBlock{ToolUseID: id, Content: result.(string)}
	},
	UserFacingName:         func(map[string]any) string { return "web_search" },
	GetActivityDescription: func(input map[string]any) string { return "Searching for: " + tools.GetString(input, "query") },
})

type searchResponse struct {
	Results []struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Content string `json:"content"`
	} `json:"results"`
}

func searchWeb(parent context.Context, query string) (string, error) {
	endpoint := strings.TrimSpace(os.Getenv(searchEndpointEnv))
	if endpoint == "" {
		return "", errors.New("web search is unavailable. Configure AGENT_HARNESS_SEARCH_ENDPOINT with a SearXNG JSON endpoint")
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("invalid SearXNG endpoint: %w", err)
	}
	if err = validateFetchURL(endpoint); err != nil {
		return "", err
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, webFetchTimeout)
	defer cancel()
	if !allowPrivateFetch() {
		if err = refusePrivateHost(ctx, u.Hostname()); err != nil {
			return "", err
		}
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("format", "json")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", webFetchUserAgent)
	client := newWebFetchClient(allowPrivateFetch())
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("SearXNG request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("SearXNG returned %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, webFetchMaxBodyBytes+1))
	if err != nil {
		return "", err
	}
	if len(body) > webFetchMaxBodyBytes {
		return "", errors.New("SearXNG response exceeded 1 MiB")
	}
	var decoded searchResponse
	if err = json.Unmarshal(body, &decoded); err != nil {
		return "", fmt.Errorf("invalid SearXNG JSON response: %w", err)
	}
	if len(decoded.Results) == 0 {
		return "", errors.New("SearXNG returned no results")
	}
	var out strings.Builder
	for i, r := range decoded.Results {
		if i >= 5 {
			break
		}
		if err := validateFetchURL(r.URL); err != nil {
			continue
		}
		fmt.Fprintf(&out, "%d. %s\n   %s\n   %s\n", i+1, strings.TrimSpace(r.Title), r.URL, strings.TrimSpace(r.Content))
	}
	result := strings.TrimSpace(out.String())
	if result == "" {
		return "", errors.New("SearXNG returned no usable public URLs")
	}
	return boundedText(result), nil
}
