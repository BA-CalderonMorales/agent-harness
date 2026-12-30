package web

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	stdhtml "html"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// SearchResult holds a single vetted public search hit.
type SearchResult struct {
	Title   string
	URL     string
	Snippet string
}

var inlineTagRe = regexp.MustCompile(`<[^>]+>`)

func stripCDATA(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "<![CDATA[") && strings.HasSuffix(t, "]]>") && len(t) >= 12 {
		return t[9 : len(t)-3]
	}
	t = strings.ReplaceAll(t, "<![CDATA[", "")
	return strings.ReplaceAll(t, "]]>", "")
}

func cleanInlineText(s string) string {
	plain := inlineTagRe.ReplaceAllString(stripCDATA(s), " ")
	plain = stdhtml.UnescapeString(plain)
	return strings.Join(strings.Fields(plain), " ")
}

func unwrapBingNewsURL(raw string) string {
	href := strings.TrimSpace(stdhtml.UnescapeString(stripCDATA(raw)))
	if strings.Contains(href, "bing.com/news/apiclick.aspx") {
		if u, err := url.Parse(href); err == nil {
			if target := strings.TrimSpace(u.Query().Get("url")); target != "" {
				return target
			}
		}
	}
	return href
}

func cleanRSSPubDate(raw string) string {
	s := strings.TrimSpace(stripCDATA(raw))
	s = strings.TrimSuffix(s, " GMT")
	s = strings.TrimSuffix(s, " +0000")
	return strings.TrimSpace(s)
}

type rssFeed struct {
	Channel struct {
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			Description string `xml:"description"`
			PubDate     string `xml:"pubDate"`
		} `xml:"item"`
	} `xml:"channel"`
}

// ParseRSSResults extracts safe public http/https items from RSS 2.0 feeds
// (Bing Web RSS, Bing News RSS with apiclick.aspx redirect unwrapping, and
// Google News RSS with CDATA titles/descriptions).
func ParseRSSResults(rawXML string, maxResults int) ([]SearchResult, error) {
	if maxResults <= 0 {
		maxResults = 5
	}
	var feed rssFeed
	if err := xml.Unmarshal([]byte(rawXML), &feed); err != nil {
		return nil, fmt.Errorf("invalid RSS XML response: %w", err)
	}
	out := make([]SearchResult, 0, min(maxResults, len(feed.Channel.Items)))
	for _, item := range feed.Channel.Items {
		if len(out) >= maxResults {
			break
		}
		target := unwrapBingNewsURL(item.Link)
		title := cleanInlineText(item.Title)
		if title == "" || validateFetchURL(target) != nil {
			continue
		}
		desc := cleanInlineText(item.Description)
		pub := cleanRSSPubDate(item.PubDate)
		snippet := ""
		switch {
		case pub != "" && desc != "" && desc != title:
			snippet = fmt.Sprintf("[%s] %s", pub, desc)
		case desc != "" && desc != title:
			snippet = desc
		case pub != "":
			snippet = fmt.Sprintf("[%s]", pub)
		}
		out = append(out, SearchResult{Title: title, URL: target, Snippet: snippet})
	}
	return out, nil
}

// ParseSearXNGResults parses SearXNG JSON search responses.
func ParseSearXNGResults(body []byte, maxResults int) ([]SearchResult, error) {
	return parseResultsArrayJSON(body, maxResults, "SearXNG")
}

// ParseTavilyResults parses Tavily JSON search responses.
func ParseTavilyResults(body []byte, maxResults int) ([]SearchResult, error) {
	return parseResultsArrayJSON(body, maxResults, "Tavily")
}

func parseResultsArrayJSON(body []byte, maxResults int, provider string) ([]SearchResult, error) {
	if maxResults <= 0 {
		maxResults = 5
	}
	var decoded struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("invalid %s JSON response: %w", provider, err)
	}
	out := make([]SearchResult, 0, min(maxResults, len(decoded.Results)))
	for _, r := range decoded.Results {
		if len(out) >= maxResults {
			break
		}
		u := strings.TrimSpace(r.URL)
		if u == "" || validateFetchURL(u) != nil {
			continue
		}
		title := cleanInlineText(r.Title)
		if title == "" {
			title = u
		}
		out = append(out, SearchResult{Title: title, URL: u, Snippet: cleanInlineText(r.Content)})
	}
	return out, nil
}

// ParseBraveResults parses Brave Search API JSON responses.
func ParseBraveResults(body []byte, maxResults int) ([]SearchResult, error) {
	if maxResults <= 0 {
		maxResults = 5
	}
	var decoded struct {
		Web struct {
			Results []struct {
				Title       string `json:"title"`
				URL         string `json:"url"`
				Description string `json:"description"`
				Age         string `json:"age"`
			} `json:"results"`
		} `json:"web"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("invalid Brave JSON response: %w", err)
	}
	out := make([]SearchResult, 0, min(maxResults, len(decoded.Web.Results)))
	for _, r := range decoded.Web.Results {
		if len(out) >= maxResults {
			break
		}
		u := strings.TrimSpace(r.URL)
		if u == "" || validateFetchURL(u) != nil {
			continue
		}
		title := cleanInlineText(r.Title)
		if title == "" {
			title = u
		}
		desc := cleanInlineText(r.Description)
		age := strings.TrimSpace(r.Age)
		if age != "" && desc != "" {
			desc = fmt.Sprintf("[%s] %s", age, desc)
		}
		out = append(out, SearchResult{Title: title, URL: u, Snippet: desc})
	}
	return out, nil
}

// ParseHNAlgoliaResults parses Hacker News Algolia JSON search responses.
func ParseHNAlgoliaResults(body []byte, maxResults int) ([]SearchResult, error) {
	if maxResults <= 0 {
		maxResults = 5
	}
	var decoded struct {
		Hits []struct {
			Title     string `json:"title"`
			URL       string `json:"url"`
			ObjectID  string `json:"objectID"`
			CreatedAt string `json:"created_at"`
			Points    int    `json:"points"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("invalid HN Algolia JSON response: %w", err)
	}
	out := make([]SearchResult, 0, min(maxResults, len(decoded.Hits)))
	for _, h := range decoded.Hits {
		if len(out) >= maxResults {
			break
		}
		title := cleanInlineText(h.Title)
		target := strings.TrimSpace(h.URL)
		if target == "" && strings.TrimSpace(h.ObjectID) != "" {
			target = "https://news.ycombinator.com/item?id=" + strings.TrimSpace(h.ObjectID)
		}
		if title == "" || validateFetchURL(target) != nil {
			continue
		}
		dateS := ""
		if len(h.CreatedAt) >= 10 {
			dateS = h.CreatedAt[:10]
		}
		snippet := "Hacker News discussion"
		switch {
		case dateS != "" && h.Points > 0:
			snippet = fmt.Sprintf("[%s · %d pts on Hacker News]", dateS, h.Points)
		case dateS != "":
			snippet = fmt.Sprintf("[%s · Hacker News]", dateS)
		}
		out = append(out, SearchResult{Title: title, URL: target, Snippet: snippet})
	}
	return out, nil
}

// ParseWikipediaResults parses MediaWiki query search JSON responses.
func ParseWikipediaResults(body []byte, maxResults int) ([]SearchResult, error) {
	if maxResults <= 0 {
		maxResults = 3
	}
	var decoded struct {
		Query struct {
			Search []struct {
				Title   string `json:"title"`
				Snippet string `json:"snippet"`
			} `json:"search"`
		} `json:"query"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("invalid Wikipedia JSON response: %w", err)
	}
	out := make([]SearchResult, 0, min(maxResults, len(decoded.Query.Search)))
	for _, s := range decoded.Query.Search {
		if len(out) >= maxResults {
			break
		}
		title := cleanInlineText(s.Title)
		if title == "" {
			continue
		}
		slug := url.PathEscape(strings.ReplaceAll(title, " ", "_"))
		out = append(out, SearchResult{
			Title:   title,
			URL:     "https://en.wikipedia.org/wiki/" + slug,
			Snippet: cleanInlineText(s.Snippet),
		})
	}
	return out, nil
}

func splitQueryTokens(s string) []string {
	low := strings.ToLower(s)
	var out []string
	var buf strings.Builder
	for i := 0; i < len(low); i++ {
		c := low[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			buf.WriteByte(c)
		} else if buf.Len() > 0 {
			out = append(out, buf.String())
			buf.Reset()
		}
	}
	if buf.Len() > 0 {
		out = append(out, buf.String())
	}
	return out
}

var newsTokens = map[string]bool{
	"latest": true, "news": true, "today": true, "yesterday": true,
	"breaking": true, "recent": true, "announced": true, "announcement": true,
	"drama": true, "ordeal": true, "scandal": true, "outage": true,
	"incident": true, "report": true, "reports": true, "update": true,
	"updates": true, "married": true, "wedding": true, "launched": true,
	"released": true, "2025": true, "2026": true,
}

// QueryWantsNews chooses news-first routing based on explicit topic or recency terms.
func QueryWantsNews(query, topic string) bool {
	switch strings.ToLower(strings.TrimSpace(topic)) {
	case "news":
		return true
	case "web":
		return false
	}
	for _, tok := range splitQueryTokens(query) {
		if newsTokens[tok] {
			return true
		}
	}
	return false
}

var searchStopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "from": true,
	"that": true, "this": true, "into": true, "about": true, "what": true,
	"when": true, "where": true, "which": true, "how": true, "who": true,
	"why": true, "are": true, "was": true, "were": true, "has": true,
	"have": true, "had": true, "been": true, "can": true, "could": true,
	"will": true, "would": true, "search": true, "find": true, "web": true,
	"info": true, "information": true, "details": true, "latest": true,
	"news": true, "current": true, "docs": true, "documentation": true,
	"getting": true, "took": true, "place": true, "there": true, "their": true,
	"them": true, "then": true, "than": true, "in": true, "on": true,
	"of": true, "to": true, "at": true, "by": true, "is": true,
	"it": true, "or": true, "an": true, "as": true,
}

// MeaningfulQueryTokens extracts deduplicated non-stop-word tokens from a query.
func MeaningfulQueryTokens(query string) []string {
	var out []string
	for _, tok := range splitQueryTokens(query) {
		if len(tok) >= 2 && !searchStopWords[tok] && !slices.Contains(out, tok) {
			out = append(out, tok)
		}
	}
	return out
}

// FilterRelevantResults removes single-keyword or geo-default misses using
// whole-token matching (e.g. "Seattle - The Weather Channel" must not match
// "ne" as a substring of "channel").
func FilterRelevantResults(query string, results []SearchResult) []SearchResult {
	terms := MeaningfulQueryTokens(query)
	if len(terms) < 2 {
		return results
	}
	out := make([]SearchResult, 0, len(results))
	for _, r := range results {
		hayTokens := splitQueryTokens(r.Title + " " + r.URL + " " + r.Snippet)
		hits := 0
		for _, t := range terms {
			if slices.Contains(hayTokens, t) {
				hits++
			}
		}
		if hits >= 2 {
			out = append(out, r)
		}
	}
	return out
}

func normDedupURL(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) > 8 {
		s = strings.TrimSuffix(s, "/")
	}
	return s
}

// MergeDedupResults appends unique hits from secondary after primary up to maxResults.
func MergeDedupResults(primary, secondary []SearchResult, maxResults int) []SearchResult {
	if maxResults <= 0 {
		maxResults = 5
	}
	out := make([]SearchResult, 0, min(maxResults, len(primary)+len(secondary)))
	seen := make(map[string]bool, len(primary)+len(secondary))
	for _, list := range [][]SearchResult{primary, secondary} {
		for _, r := range list {
			if len(out) >= maxResults {
				return out
			}
			k := normDedupURL(r.URL)
			if !seen[k] {
				seen[k] = true
				out = append(out, r)
			}
		}
	}
	return out
}

// FormatSearchResults formats results with explicit untrusted-excerpt attribution.
func FormatSearchResults(query, source string, results []SearchResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Search results for %q (source: %s · untrusted web excerpts):\n", query, source)
	for i, r := range results {
		fmt.Fprintf(&b, "%d. %s\n   %s\n", i+1, r.Title, r.URL)
		if r.Snippet != "" {
			fmt.Fprintf(&b, "   %s\n", r.Snippet)
		}
	}
	return boundedText(strings.TrimSpace(b.String()))
}
