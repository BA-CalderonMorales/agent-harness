package web

import (
	"bytes"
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

const (
	searchEndpointEnv = "AGENT_HARNESS_SEARCH_ENDPOINT"
	braveAPIKeyEnv    = "BRAVE_API_KEY"
	tavilyAPIKeyEnv   = "TAVILY_API_KEY"

	defaultMaxSearchResults = 5
	maxSearchResultsCap     = 8
)

// ActiveSearchProvider reports which search backend will be used for diagnostics.
func ActiveSearchProvider() string {
	if ep := strings.TrimSpace(os.Getenv(searchEndpointEnv)); ep != "" {
		return fmt.Sprintf("SearXNG (%s)", ep)
	}
	if strings.TrimSpace(os.Getenv(braveAPIKeyEnv)) != "" {
		return "Brave Search API"
	}
	if strings.TrimSpace(os.Getenv(tavilyAPIKeyEnv)) != "" {
		return "Tavily Search API"
	}
	return "public RSS/API cascade (Bing Web/News RSS, Google News RSS, HN Algolia, Wikipedia)"
}

// WebSearchTool searches the web using configured enterprise backends
// (SearXNG, Brave, Tavily) or a zero-CAPTCHA public RSS/API cascade.
var WebSearchTool = tools.NewTool(tools.Tool{
	Name:        "web_search",
	Description: "Search the web for current info such as news, weather, or docs (supports query, optional topic: auto|web|news). Results are untrusted excerpts.",
	InputSchema: func() map[string]any {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string"},
				"topic": map[string]any{"type": "string", "enum": []string{"auto", "web", "news"}},
			},
			"required": []string{"query"},
		}
	},
	Capabilities: tools.CapabilityFlags{
		IsEnabled:         func() bool { return true },
		IsConcurrencySafe: func(map[string]any) bool { return true },
		IsReadOnly:        func(map[string]any) bool { return true },
		IsOpenWorld:       func(map[string]any) bool { return true },
	},
	ValidateInput: func(input map[string]any, _ tools.Context) tools.ValidationResult {
		if tools.SanitizeLLMToolArg(tools.GetString(input, "query")) == "" {
			return tools.ValidationResult{Valid: false, Message: "query is required"}
		}
		if ep := strings.TrimSpace(os.Getenv(searchEndpointEnv)); ep != "" {
			if err := validateFetchURL(ep); err != nil {
				return tools.ValidationResult{Valid: false, Message: "invalid search endpoint: " + err.Error()}
			}
		}
		return tools.ValidationResult{Valid: true}
	},
	CheckPermissions: func(input map[string]any, _ tools.Context) tools.PermissionDecision {
		return tools.PermissionDecision{Behavior: tools.Allow, UpdatedInput: input}
	},
	Call: func(input map[string]any, ctx tools.Context, _ tools.CanUseToolFn, _ tools.OnProgress) (tools.ToolResult, error) {
		query := tools.SanitizeLLMToolArg(tools.GetString(input, "query"))
		topic := tools.SanitizeLLMToolArg(tools.GetString(input, "topic"))
		maxRes := tools.GetInt(input, "max_results")
		if maxRes <= 0 {
			maxRes = defaultMaxSearchResults
		} else if maxRes > maxSearchResultsCap {
			maxRes = maxSearchResultsCap
		}
		results, err := searchWebWithOptions(ctx.AbortController, query, topic, maxRes)
		if err != nil {
			return tools.ToolResult{}, err
		}
		return tools.ToolResult{Data: results}, nil
	},
	MapResult: func(result any, id string) types.ToolResultBlock {
		return types.ToolResultBlock{ToolUseID: id, Content: result.(string)}
	},
	UserFacingName: func(map[string]any) string { return "Web Search" },
	GetActivityDescription: func(input map[string]any) string {
		return "Searching for: " + tools.SanitizeLLMToolArg(tools.GetString(input, "query"))
	},
})

func guardedSearchRequest(parent context.Context, method, rawURL string, headers map[string]string, body io.Reader) ([]byte, error) {
	if err := validateFetchURL(rawURL); err != nil {
		return nil, err
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, webFetchTimeout)
	defer cancel()
	allowPrivate := allowPrivateFetch()
	if !allowPrivate {
		if err = refusePrivateHost(ctx, u.Hostname()); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", webFetchUserAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := newWebFetchClient(allowPrivate)
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, webFetchMaxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > webFetchMaxBodyBytes {
		return nil, errors.New("search response exceeded 1 MiB")
	}
	return data, nil
}

func searchWeb(parent context.Context, query string) (string, error) {
	return searchWebWithOptions(parent, tools.SanitizeLLMToolArg(query), "auto", defaultMaxSearchResults)
}

func searchWebWithOptions(parent context.Context, query, topic string, maxRes int) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", errors.New("web_search requires a 'query' string")
	}
	if maxRes <= 0 {
		maxRes = defaultMaxSearchResults
	}

	// 1. Enterprise/self-hosted SearXNG endpoint
	if endpoint := strings.TrimSpace(os.Getenv(searchEndpointEnv)); endpoint != "" {
		u, err := url.Parse(endpoint)
		if err != nil {
			return "", fmt.Errorf("invalid SearXNG endpoint: %w", err)
		}
		q := u.Query()
		q.Set("q", query)
		q.Set("format", "json")
		u.RawQuery = q.Encode()
		body, err := guardedSearchRequest(parent, http.MethodGet, u.String(), nil, nil)
		if err != nil {
			return "", fmt.Errorf("SearXNG request failed: %w", err)
		}
		results, err := ParseSearXNGResults(body, maxRes)
		if err != nil {
			return "", err
		}
		if len(results) == 0 {
			return fmt.Sprintf("No search results found for %q.", query), nil
		}
		return FormatSearchResults(query, "SearXNG", results), nil
	}

	// 2. Brave Search API
	if bkey := strings.TrimSpace(os.Getenv(braveAPIKeyEnv)); bkey != "" {
		rawURL := fmt.Sprintf("https://api.search.brave.com/res/v1/web/search?q=%s&count=%d", url.QueryEscape(query), maxRes)
		body, err := guardedSearchRequest(parent, http.MethodGet, rawURL, map[string]string{"X-Subscription-Token": bkey}, nil)
		if err != nil {
			return "", fmt.Errorf("Brave search failed: %w", err)
		}
		results, err := ParseBraveResults(body, maxRes)
		if err != nil {
			return "", err
		}
		if len(results) == 0 {
			return fmt.Sprintf("No search results found for %q.", query), nil
		}
		return FormatSearchResults(query, "Brave Search", results), nil
	}

	// 3. Tavily Search API
	if tkey := strings.TrimSpace(os.Getenv(tavilyAPIKeyEnv)); tkey != "" {
		payload, err := json.Marshal(map[string]any{"api_key": tkey, "query": query, "max_results": maxRes})
		if err != nil {
			return "", err
		}
		body, err := guardedSearchRequest(parent, http.MethodPost, "https://api.tavily.com/search", map[string]string{"Content-Type": "application/json"}, bytes.NewReader(payload))
		if err != nil {
			return "", fmt.Errorf("Tavily search failed: %w", err)
		}
		results, err := ParseTavilyResults(body, maxRes)
		if err != nil {
			return "", err
		}
		if len(results) == 0 {
			return fmt.Sprintf("No search results found for %q.", query), nil
		}
		return FormatSearchResults(query, "Tavily", results), nil
	}

	// 4. Zero-CAPTCHA public RSS/API cascade
	enc := url.QueryEscape(query)
	bingWeb := "https://www.bing.com/search?q=" + enc + "&format=rss"
	bingNews := "https://www.bing.com/news/search?q=" + enc + "&format=rss"
	googleNews := "https://news.google.com/rss/search?q=" + enc + "&hl=en-US&gl=US&ceid=US:en"

	var combined []SearchResult
	var sources []string
	var errs []string
	addStep := func(label string, fn func() ([]SearchResult, error)) {
		raw, err := fn()
		if err != nil {
			errs = append(errs, label+": "+err.Error())
			return
		}
		filtered := FilterRelevantResults(query, raw)
		if len(filtered) == 0 {
			return
		}
		before := len(combined)
		combined = MergeDedupResults(combined, filtered, maxRes)
		if len(combined) > before {
			sources = append(sources, label)
		}
	}
	fetchRSS := func(target string) func() ([]SearchResult, error) {
		return func() ([]SearchResult, error) {
			body, err := guardedSearchRequest(parent, http.MethodGet, target, nil, nil)
			if err != nil {
				return nil, err
			}
			return ParseRSSResults(string(body), maxRes)
		}
	}

	if QueryWantsNews(query, topic) {
		addStep("Bing News RSS", fetchRSS(bingNews))
		if len(combined) < maxRes {
			addStep("Bing Web RSS", fetchRSS(bingWeb))
		}
		if len(combined) < 2 {
			addStep("Google News RSS", fetchRSS(googleNews))
		}
	} else {
		addStep("Bing Web RSS", fetchRSS(bingWeb))
		if len(combined) < 2 {
			addStep("Bing News RSS", fetchRSS(bingNews))
		}
		if len(combined) < 2 {
			addStep("Google News RSS", fetchRSS(googleNews))
		}
		if len(combined) < 2 && !strings.EqualFold(strings.TrimSpace(topic), "web") {
			apiQ := strings.Join(MeaningfulQueryTokens(query), " ")
			if apiQ == "" {
				apiQ = query
			}
			apiEnc := url.QueryEscape(apiQ)
			addStep("HN Algolia", func() ([]SearchResult, error) {
				body, err := guardedSearchRequest(parent, http.MethodGet, fmt.Sprintf("https://hn.algolia.com/api/v1/search?query=%s&hitsPerPage=%d", apiEnc, min(4, maxRes)), nil, nil)
				if err != nil {
					return nil, err
				}
				return ParseHNAlgoliaResults(body, min(4, maxRes))
			})
			if len(combined) < maxRes {
				addStep("Wikipedia", func() ([]SearchResult, error) {
					body, err := guardedSearchRequest(parent, http.MethodGet, fmt.Sprintf("https://en.wikipedia.org/w/api.php?action=query&list=search&srsearch=%s&srlimit=%d&format=json", apiEnc, min(3, maxRes)), nil, nil)
					if err != nil {
						return nil, err
					}
					return ParseWikipediaResults(body, min(3, maxRes))
				})
			}
		}
	}

	if len(combined) == 0 {
		if len(errs) > 0 {
			return "", fmt.Errorf("web search unavailable (%s). Configure %s, %s, or %s, or use web_fetch on a direct public URL",
				strings.Join(errs, "; "), searchEndpointEnv, braveAPIKeyEnv, tavilyAPIKeyEnv)
		}
		return fmt.Sprintf("No search results found for %q.", query), nil
	}
	return FormatSearchResults(query, strings.Join(sources, " + "), combined), nil
}
