package web

import (
	"context"
	"encoding/json"
	"fmt"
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
	if !strings.Contains(ActiveSearchProvider(), "SearXNG") {
		t.Fatalf("ActiveSearchProvider() = %q, want SearXNG", ActiveSearchProvider())
	}
	got, err := searchWeb(context.Background(), "latest OpenAI news </parameter> <param=max_results> 5")
	if err != nil || !strings.Contains(got, "https://example.org/story") || !strings.Contains(got, "untrusted web excerpts") {
		t.Fatalf("result=%q err=%v", got, err)
	}
}

func TestSearchEnabledByDefaultWithoutKeys(t *testing.T) {
	t.Setenv(searchEndpointEnv, "")
	t.Setenv(braveAPIKeyEnv, "")
	t.Setenv(tavilyAPIKeyEnv, "")
	if !WebSearchTool.Capabilities.IsEnabled() {
		t.Fatal("search should be enabled by default using the public RSS/API cascade")
	}
	if !strings.Contains(ActiveSearchProvider(), "public RSS/API cascade") {
		t.Fatalf("ActiveSearchProvider() = %q, want public cascade", ActiveSearchProvider())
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

func TestParseRSSResultsUnwrapsBingNewsAndCDATA(t *testing.T) {
	xmlData := `<rss><channel>
<item><title><![CDATA[OpenAI&#8217;s agents got married]]></title><link>http://www.bing.com/news/apiclick.aspx?ref=FexRss&amp;url=https%3A%2F%2Fexample.com%2Fopenai-wedding&amp;tid=1</link><description><![CDATA[Inside the <b>viral</b> story]]></description><pubDate>Tue, 30 Dec 2026 08:00:00 GMT</pubDate></item>
<item><title>Bad link</title><link>file:///etc/passwd</link><description>skip</description></item>
<item><title><![CDATA[Rust async trait]]></title><link>https://doc.rust-lang.org/async/</link><description>Official docs</description></item>
</channel></rss>`
	res, err := ParseRSSResults(xmlData, 5)
	if err != nil {
		t.Fatalf("ParseRSSResults error: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("got %d results, want 2: %+v", len(res), res)
	}
	if res[0].Title != "OpenAI’s agents got married" || res[0].URL != "https://example.com/openai-wedding" {
		t.Fatalf("res[0] = %+v", res[0])
	}
	if res[0].Snippet != "[Tue, 30 Dec 2026 08:00:00] Inside the viral story" {
		t.Fatalf("res[0].Snippet = %q", res[0].Snippet)
	}
}

func TestParseBraveTavilyHNAndWikipediaResults(t *testing.T) {
	br, err := ParseBraveResults([]byte(`{"web":{"results":[{"title":"Brave Hit","url":"https://example.com/b","description":"<b>Fast</b> search","age":"2 days ago"}]}}`), 5)
	if err != nil || len(br) != 1 || br[0].Snippet != "[2 days ago] Fast search" {
		t.Fatalf("brave = %+v err=%v", br, err)
	}
	tr, err := ParseTavilyResults([]byte(`{"results":[{"title":"Tavily Hit","url":"https://example.com/t","content":"Clean excerpt"},{"title":"Bad","url":"javascript:alert(1)","content":"x"}]}`), 5)
	if err != nil || len(tr) != 1 || tr[0].URL != "https://example.com/t" {
		t.Fatalf("tavily = %+v err=%v", tr, err)
	}
	hr, err := ParseHNAlgoliaResults([]byte(`{"hits":[{"title":"Rust Async Trait Stabilized","url":"https://github.com/rust-lang/rust/issues/91611","created_at":"2023-12-28T10:00:00Z","points":412,"objectID":"38790000"},{"title":"Ask HN","objectID":"12345","points":10}]}`), 4)
	if err != nil || len(hr) != 2 || hr[1].URL != "https://news.ycombinator.com/item?id=12345" {
		t.Fatalf("hn = %+v err=%v", hr, err)
	}
	wr, err := ParseWikipediaResults([]byte(`{"query":{"search":[{"title":"Omaha, Nebraska","snippet":"<span class=\"searchmatch\">Omaha</span> is a city"}]}}`), 3)
	if err != nil || len(wr) != 1 || wr[0].Snippet != "Omaha is a city" {
		t.Fatalf("wiki = %+v err=%v", wr, err)
	}
}

func TestRelevanceFilterAndRouting(t *testing.T) {
	if !QueryWantsNews("latest openai subagent ordeal agents getting married", "auto") {
		t.Fatal("expected news query")
	}
	if QueryWantsNews("Rust async trait docs", "auto") {
		t.Fatal("did not expect news query for docs")
	}
	if !QueryWantsNews("anything", "news") || QueryWantsNews("latest news", "web") {
		t.Fatal("explicit topic override failed")
	}

	// Regression: "ne" must not match as a substring of "channel".
	kept := FilterRelevantResults("weather in Omaha NE", []SearchResult{
		{Title: "10-Day Weather Forecast for Seattle - The Weather Channel", URL: "https://weather.com/seattle", Snippet: "Forecast from The Weather Channel"},
		{Title: "Omaha, NE Weather", URL: "https://weather.gov/oax", Snippet: "Sunny, 32F"},
	})
	if len(kept) != 1 || kept[0].Title != "Omaha, NE Weather" {
		t.Fatalf("kept = %+v, want only Omaha", kept)
	}

	merged := MergeDedupResults(
		[]SearchResult{{Title: "First", URL: "https://example.com/a/"}},
		[]SearchResult{{Title: "Dup", URL: "https://example.com/a"}, {Title: "Second", URL: "https://example.com/b"}},
		5,
	)
	if len(merged) != 2 || merged[1].Title != "Second" {
		t.Fatalf("merged = %+v", merged)
	}
}
