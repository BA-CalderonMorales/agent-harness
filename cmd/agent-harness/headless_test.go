package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BA-CalderonMorales/agent-harness/internal/interface/cli"
)

func TestSetupThenAskLocal(t *testing.T) {
	dir := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("local request included credentials")
		}
		switch r.URL.Path {
		case "/api/tags":
			fmt.Fprint(w, `{"models":[{"name":"fixture"}]}`)
		case "/v1/chat/completions":
			b, _ := io.ReadAll(r.Body)
			var payload struct {
				Model    string
				Tools    []any
				Messages []struct {
					Role    string
					Content any
				}
			}
			if json.Unmarshal(b, &payload) != nil || payload.Model != "fixture" || len(payload.Tools) != 0 || len(payload.Messages) != 1 || payload.Messages[0].Role != "user" || !bytes.Contains(b, []byte("hello")) {
				t.Errorf("unexpected request %s", b)
			}
			fmt.Fprint(w, "data: "+`{"choices":[{"delta":{"content":"hello!"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AH_PROVIDER", "ollama")
	t.Setenv("AH_ENDPOINT_URL", server.URL+"/v1")
	t.Setenv("AH_MODEL", "fixture")
	t.Setenv("AH_API_KEY", "private-fixture")
	var out bytes.Buffer
	if err := cli.Setup(context.Background(), dir, []string{"--json"}, &out); err != nil {
		t.Fatal(err)
	}
	var report struct{ State string }
	if json.Unmarshal(out.Bytes(), &report) != nil || report.State != "listed" || strings.Contains(out.String(), "private-fixture") {
		t.Fatal(out.String())
	}
	out.Reset()
	if err := ask(context.Background(), dir, []string{"-"}, strings.NewReader("hello"), &out); err != nil || out.String() != "hello!\n" {
		t.Fatalf("%v %q", err, out.String())
	}
}
