package web

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"golang.org/x/net/html"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
)

// WebFetchTool fetches content from a URL.
var WebFetchTool = tools.NewTool(tools.Tool{
	Name:        "web_fetch",
	Description: "Fetch the contents of a web page.",
	InputSchema: func() map[string]any {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url": map[string]any{"type": "string"},
			},
			"required": []string{"url"},
		}
	},
	Capabilities: tools.CapabilityFlags{
		IsEnabled:         func() bool { return true },
		IsConcurrencySafe: func(map[string]any) bool { return true },
		IsReadOnly:        func(map[string]any) bool { return true },
	},
	ValidateInput: func(input map[string]any, ctx tools.Context) tools.ValidationResult {
		url := tools.SanitizeLLMToolArg(tools.GetString(input, "url"))
		if url == "" {
			return tools.ValidationResult{Valid: false, Message: "valid http/https URL is required"}
		}
		if err := validateFetchURL(url); err != nil {
			return tools.ValidationResult{Valid: false, Message: err.Error()}
		}
		return tools.ValidationResult{Valid: true}
	},
	CheckPermissions: func(input map[string]any, ctx tools.Context) tools.PermissionDecision {
		return tools.PermissionDecision{Behavior: tools.Allow, UpdatedInput: input}
	},
	Call: func(input map[string]any, ctx tools.Context, canUse tools.CanUseToolFn, onProgress tools.OnProgress) (tools.ToolResult, error) {
		url := tools.SanitizeLLMToolArg(tools.GetString(input, "url"))
		status, content, err := fetchWebContent(ctx.AbortController, url)
		if err != nil {
			// A non-2xx response is a tool-reported failure: keep the status
			// and bounded body so the model can read the server's message.
			if httpErr, ok := err.(*webFetchHTTPError); ok {
				return tools.ToolResult{Data: fmt.Sprintf("Status: %s\n\n%s", httpErr.status, httpErr.body), IsError: true}, nil
			}
			return tools.ToolResult{}, err
		}
		return tools.ToolResult{Data: fmt.Sprintf("Status: %s\n\n%s", status, content)}, nil
	},
	MapResult: func(result any, toolUseID string) types.ToolResultBlock {
		return types.ToolResultBlock{ToolUseID: toolUseID, Content: result.(string)}
	},
	UserFacingName: func(map[string]any) string { return "web_fetch" },
	GetActivityDescription: func(input map[string]any) string {
		if u, ok := input["url"].(string); ok && u != "" {
			return "Fetching " + u
		}
		return "Fetching URL"
	},
})

// webFetchHTTPError marks a non-2xx response while keeping its status and
// bounded body so Call can report it as a tool result instead of dropping it.
type webFetchHTTPError struct {
	status string
	body   string
}

func (e *webFetchHTTPError) Error() string { return "web_fetch returned " + e.status }

// fetchWebContent performs the guarded request and returns the status
// line plus a bounded amount of body text. The body read is capped so a
// hostile or misconfigured server cannot exhaust memory before the
// truncation check runs.
func fetchWebContent(parent context.Context, rawURL string) (string, string, error) {
	if err := validateFetchURL(rawURL); err != nil {
		return "", "", err
	}
	ctx := parent
	if ctx == nil {
		ctx = context.Background()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", webFetchUserAgent)

	allowPrivate := allowPrivateFetch()
	if !allowPrivate {
		if err := refusePrivateHost(ctx, req.URL.Hostname()); err != nil {
			return "", "", err
		}
	}

	client := newWebFetchClient(allowPrivate)
	// The transport is per-fetch (its dialer carries the destination
	// policy), so its idle pool must not outlive the call.
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, webFetchMaxBodyBytes+1))
	if err != nil {
		return "", "", err
	}
	truncated := len(body) > webFetchMaxBodyBytes
	if truncated {
		body = body[:webFetchMaxBodyBytes]
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyText := boundedText(string(body))
		return resp.Status, bodyText, &webFetchHTTPError{status: resp.Status, body: bodyText}
	}
	content := string(body)
	kind := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(kind, "text/html") || strings.Contains(kind, "application/xhtml+xml") || strings.Contains(http.DetectContentType(body), "text/html") {
		content = extractReadableHTML(body)
	}
	if strings.TrimSpace(content) == "" {
		return resp.Status, "", fmt.Errorf("no readable text at this URL. Ask for another source")
	}
	if len(content) > webFetchMaxOutput {
		content = boundedText(content)
	} else if truncated {
		content += "\n... (truncated at 1 MiB)"
	}
	return resp.Status, content, nil
}

// extractReadableHTML removes page chrome and executable/style content before
// text reaches the model. The input and output are both bounded by the caller.
// Headers and footers inside article or main are content (titles, bylines,
// author notes), so only page-level ones count as chrome.
func extractReadableHTML(raw []byte) string {
	z := html.NewTokenizer(strings.NewReader(string(raw)))
	var b strings.Builder
	var skip []string
	contentDepth := 0 // inside article or main
	preDepth := 0     // inside pre: keep text whitespace verbatim
	isChrome := func(tag string) bool {
		switch tag {
		case "script", "style", "noscript", "svg", "nav":
			return true
		case "header", "footer":
			return contentDepth == 0
		}
		return false
	}
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return strings.TrimSpace(b.String())
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			tag := strings.ToLower(string(name))
			if len(skip) > 0 {
				if tt == html.StartTagToken && (isChrome(tag) || tag == "header" || tag == "footer") {
					skip = append(skip, tag)
				}
				continue
			}
			if isChrome(tag) {
				if tt == html.StartTagToken {
					skip = append(skip, tag)
				}
				continue
			}
			if tt == html.StartTagToken {
				switch tag {
				case "article", "main":
					contentDepth++
				case "pre":
					preDepth++
					b.WriteByte('\n')
				}
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			tag := strings.ToLower(string(name))
			if len(skip) > 0 {
				if skip[len(skip)-1] == tag {
					skip = skip[:len(skip)-1]
				}
				continue
			}
			switch tag {
			case "article", "main":
				if contentDepth > 0 {
					contentDepth--
				}
				b.WriteByte('\n')
			case "pre":
				if preDepth > 0 {
					preDepth--
				}
				b.WriteByte('\n')
			case "p", "div", "section", "li", "h1", "h2", "h3", "br", "header", "footer":
				b.WriteByte('\n')
			}
		case html.TextToken:
			if len(skip) == 0 {
				text := string(z.Text())
				if preDepth > 0 {
					b.WriteString(text)
				} else if normalized := strings.Join(strings.Fields(text), " "); normalized != "" {
					b.WriteString(normalized)
					b.WriteByte(' ')
				}
			}
		}
	}
}

func boundedText(text string) string {
	if len(text) <= webFetchMaxOutput {
		return text
	}
	return strings.ToValidUTF8(text[:webFetchMaxOutput], "") + "\n... (truncated)"
}
