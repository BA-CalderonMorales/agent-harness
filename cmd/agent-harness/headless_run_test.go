package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/projects"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
)

type stubHeadlessClient struct {
	reply string
}

func (s *stubHeadlessClient) Stream(_ context.Context, _ llm.Request) (<-chan types.LLMEvent, error) {
	ch := make(chan types.LLMEvent, 3)
	ch <- types.LLMTextDelta{Delta: s.reply}
	ch <- types.LLMMessageStop{StopReason: "stop", Model: "stub-model", Usage: types.TokenUsage{InputTokens: 10, OutputTokens: 5, DecodeTPS: 42.0}}
	close(ch)
	return ch, nil
}
func (s *stubHeadlessClient) ListModels() ([]string, error) { return []string{"stub-model"}, nil }

func TestParseGlobalFlags(t *testing.T) {
	gf, rest, err := parseGlobalFlags([]string{"-C", "/tmp", "-m", "my-model", "--provider=lemonade", "run", "--yes", "hello"})
	if err != nil {
		t.Fatalf("parseGlobalFlags error: %v", err)
	}
	if gf.cwd != "/tmp" || gf.model != "my-model" || gf.provider != "lemonade" {
		t.Fatalf("gf = %+v", gf)
	}
	if strings.Join(rest, " ") != "run --yes hello" {
		t.Fatalf("rest = %v", rest)
	}
}

func TestExecHeadlessLoopJSON(t *testing.T) {
	cfg := &config.LayeredConfig{Model: "stub-model", MaxTokens: 256}
	var out, errOut bytes.Buffer
	err := execHeadlessLoop(context.Background(), t.TempDir(), cfg, &stubHeadlessClient{reply: "All clear."}, "status", false, 4, true, &out, &errOut)
	if err != nil {
		t.Fatalf("execHeadlessLoop: %v", err)
	}
	var res headlessRunResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("invalid json %q: %v", out.String(), err)
	}
	if res.Model != "stub-model" || res.Text != "All clear." || res.OutputTokens != 5 || res.DecodeTPS != 42.0 {
		t.Fatalf("unexpected res = %+v", res)
	}
}

func TestRunProjectsAndSessionsCLI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGENT_HARNESS_DATA_HOME", dir)
	if _, err := projects.NewStore(dir).Create("Sprint", "Ship parity"); err != nil {
		t.Fatalf("Create project: %v", err)
	}
	var out bytes.Buffer
	if err := runProjectsCLI([]string{"list", "--json"}, &out); err != nil {
		t.Fatalf("runProjectsCLI: %v", err)
	}
	if !strings.Contains(out.String(), `"name": "Sprint"`) && !strings.Contains(out.String(), `"name":"Sprint"`) {
		t.Fatalf("projects json = %s", out.String())
	}

	out.Reset()
	if err := runSessionsCLI(dir, []string{"--json"}, &out); err != nil {
		t.Fatalf("runSessionsCLI: %v", err)
	}
	if strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("sessions json = %s, want []", out.String())
	}
}
