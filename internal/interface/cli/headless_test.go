package cli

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
	"time"
)

func TestAskRejectsEmptyInput(t *testing.T) {
	if Ask(context.Background(), nil, []string{"-"}, strings.NewReader("  "), io.Discard) == nil {
		t.Fatal("empty prompt accepted")
	}
}

func TestLemonadeSetupRequiresAnActualReply(t *testing.T) {
	for _, tc := range []struct {
		model  string
		status int
		state  string
		body   string
	}{
		{"missing", 0, "warning", ""},
		{"selected", 500, "failed", `{"error":{"message":"Failed to load model 'selected': FastFlowLM failed to start"}}`},
		{"selected", 200, "ready", "data: " + `{"choices":[{"delta":{"content":"OK"},"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"},
		{"selected", 200, "failed", "data: " + `{"choices":[{"delta":{"content":"\u001b[31m\u001b[0m"},"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"},
	} {
		t.Run(tc.state, func(t *testing.T) {
			dir := t.TempDir()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/models":
					fmt.Fprint(w, `{"data":[{"id":"selected"}]}`)
				case "/v1/chat/completions":
					if tc.status == 0 {
						t.Error("sent a prompt to an unlisted model")
						return
					}
					w.WriteHeader(tc.status)
					fmt.Fprint(w, tc.body)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
				}
			}))
			defer server.Close()
			t.Setenv("AGENT_HARNESS_CONFIG_HOME", dir)
			t.Setenv("AH_MODEL", tc.model)
			t.Setenv("AH_PROVIDER", "lemonade")
			t.Setenv("AH_ENDPOINT_URL", server.URL+"/v1")
			var out bytes.Buffer
			err := Setup(context.Background(), dir, []string{"--test", "--json"}, &out)
			var report setupReport
			if json.Unmarshal(out.Bytes(), &report) != nil || report.State != tc.state || (err == nil) != (tc.state == "ready") {
				t.Fatalf("%s %v", out.String(), err)
			}
			if tc.status == 500 && !strings.Contains(report.Detail, "FastFlowLM") {
				t.Fatal(report)
			}
			if tc.status == 500 && (!strings.Contains(report.Next, "setup --test") || strings.Contains(report.Next, "Home")) {
				t.Fatalf("missing shell recovery: %q", report.Next)
			}
		})
	}
}
func TestSetupNeverTestsHosted(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGENT_HARNESS_CONFIG_HOME", dir)
	t.Setenv("AH_PROVIDER", "openai")
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected hosted request") }))
	defer server.Close()
	t.Setenv("AH_ENDPOINT_URL", server.URL)
	var out bytes.Buffer
	if Setup(context.Background(), dir, []string{"--test"}, &out) != ErrCheckFailed || !strings.Contains(out.String(), "No prompt sent") {
		t.Fatal(out.String())
	}
}

func TestXRTDiagnosisRequiresLinkerEvidence(t *testing.T) {
	if xrtHint("0 devices found") != "" || xrtHint("libxrt_driver_xdna.so.2: undefined symbol: test") == "" {
		t.Fatal("wrong XRT diagnosis")
	}
}

func TestSetupModelGuide(t *testing.T) {
	dir := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Method != "GET" {
			t.Error("unexpected request", r.URL.Path)
		}
		fmt.Fprint(w, `{"data":[{"id":"ornith1.5-9b-FLM"},{"id":"custom"}]}`)
	}))
	defer server.Close()
	t.Setenv("AGENT_HARNESS_CONFIG_HOME", dir)
	t.Setenv("AH_ENDPOINT_URL", server.URL+"/v1")
	t.Setenv("AH_PROVIDER", "lemonade")
	t.Setenv("AH_MODEL", "custom")
	var out bytes.Buffer
	if err := Setup(t.Context(), dir, []string{"--models", "--json"}, &out); err != nil || !strings.Contains(out.String(), "Coding with tools") || !strings.Contains(out.String(), `"id":"custom","selected":true`) {
		t.Fatal(err, out.String())
	}
	t.Setenv("AH_PROVIDER", "openai")
	if Setup(t.Context(), dir, []string{"--models"}, &out) == nil {
		t.Fatal("hosted catalog request")
	}
}

func TestAskCancelledPipe(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Ask(ctx, nil, []string{"-"}, r, io.Discard) }()
	if _, err := w.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("still waiting for EOF")
	}
}
