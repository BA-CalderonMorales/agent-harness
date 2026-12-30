package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	agentloop "github.com/BA-CalderonMorales/agent-harness/internal/agent/loop"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/projects"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/state"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools/builtin"
)

type globalFlags struct {
	cwd      string
	model    string
	provider string
}

func parseGlobalFlags(args []string) (globalFlags, []string, error) {
	var gf globalFlags
	i := 0
	for i < len(args) {
		a := args[i]
		switch {
		case a == "-C" || a == "--cwd":
			if i+1 >= len(args) {
				return gf, nil, fmt.Errorf("missing directory for %s", a)
			}
			gf.cwd = args[i+1]
			i += 2
		case strings.HasPrefix(a, "--cwd="):
			gf.cwd = strings.TrimPrefix(a, "--cwd=")
			i++
		case a == "-m" || a == "--model":
			if i+1 >= len(args) {
				return gf, nil, fmt.Errorf("missing value for %s", a)
			}
			gf.model = args[i+1]
			i += 2
		case strings.HasPrefix(a, "--model="):
			gf.model = strings.TrimPrefix(a, "--model=")
			i++
		case a == "--provider":
			if i+1 >= len(args) {
				return gf, nil, fmt.Errorf("missing value for %s", a)
			}
			gf.provider = args[i+1]
			i += 2
		case strings.HasPrefix(a, "--provider="):
			gf.provider = strings.TrimPrefix(a, "--provider=")
			i++
		default:
			return gf, args[i:], nil
		}
	}
	return gf, nil, nil
}

func applyGlobalFlags(cfg *config.LayeredConfig, gf globalFlags) {
	if cfg == nil {
		return
	}
	if gf.provider != "" {
		cfg.Provider = gf.provider
	}
	if gf.model != "" {
		cfg.Model = gf.model
	}
}

type headlessRunResult struct {
	Model        string  `json:"model"`
	StopReason   string  `json:"stop_reason"`
	Turns        int     `json:"turns"`
	ToolCalls    int     `json:"tool_calls"`
	Text         string  `json:"text"`
	InputTokens  int     `json:"input_tokens"`
	OutputTokens int     `json:"output_tokens"`
	DecodeTPS    float64 `json:"decode_tps,omitempty"`
}

func shortHeadlessToolArg(input map[string]any) string {
	for _, k := range []string{"file_path", "path", "pattern", "query", "url", "command"} {
		if v, ok := input[k].(string); ok && strings.TrimSpace(v) != "" {
			s := tools.SanitizeLLMToolArg(v)
			if len(s) > 64 {
				return s[:61] + "..."
			}
			return s
		}
	}
	return ""
}

func runHeadlessAgent(ctx context.Context, cwd string, gf globalFlags, args []string, in io.Reader, out, errOut io.Writer) error {
	var yes, jsonOut bool
	maxTurns := 12
	var promptParts []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--yes", "-y":
			yes = true
		case "--plan":
			yes = false
		case "--json":
			jsonOut = true
		case "--max-turns":
			if i+1 >= len(args) {
				return errors.New("missing value for --max-turns")
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 1 {
				return errors.New("--max-turns must be a positive integer")
			}
			maxTurns = n
			i++
		case "-h", "--help":
			_, err := fmt.Fprintln(out, "usage: agent-harness run [--plan | --yes | -y] [--max-turns N] [--json] <prompt... | ->")
			return err
		default:
			promptParts = append(promptParts, args[i])
		}
	}
	prompt := strings.Join(promptParts, " ")
	if strings.TrimSpace(prompt) == "-" {
		data, err := io.ReadAll(io.LimitReader(in, 1<<20))
		if err != nil {
			return err
		}
		prompt = string(data)
	}
	if strings.TrimSpace(prompt) == "" {
		return errors.New("usage: agent-harness run [--plan | --yes | -y] [--max-turns N] [--json] <prompt... | ->")
	}

	cfg, err := config.NewLayeredLoader(cwd).Load()
	if err != nil {
		return err
	}
	applyGlobalFlags(cfg, gf)
	if cfg.Model == "" {
		cfg.Model = config.DefaultModel
	}
	client := llm.NewHTTPClientWithBaseURLTimeout(cfg.Provider, cfg.APIKey, cfg.EndpointURL, cfg.HTTPTimeout)
	return execHeadlessLoop(ctx, cwd, cfg, client, prompt, yes, maxTurns, jsonOut, out, errOut)
}

func execHeadlessLoop(
	ctx context.Context,
	cwd string,
	cfg *config.LayeredConfig,
	client llm.Client,
	prompt string,
	yes bool,
	maxTurns int,
	jsonOut bool,
	out, errOut io.Writer,
) error {
	reg := tools.NewRegistry()
	reg.RegisterBuiltIn(builtin.BashTool)
	reg.RegisterBuiltIn(builtin.FileReadTool)
	reg.RegisterBuiltIn(builtin.FileEditTool)
	reg.RegisterBuiltIn(builtin.FileWriteTool)
	reg.RegisterBuiltIn(builtin.GlobTool)
	reg.RegisterBuiltIn(builtin.GrepTool)
	reg.RegisterBuiltIn(builtin.ListDirectoryTool)
	reg.RegisterBuiltIn(builtin.FindTool)
	reg.RegisterBuiltIn(builtin.TodoWriteTool)
	reg.RegisterBuiltIn(builtin.WebFetchTool)
	reg.RegisterBuiltIn(builtin.WebSearchTool)
	enabled := reg.FilterEnabled()

	blocked := map[string]bool{"write": true, "edit": true, "bash": true}
	canUse := func(toolName string, input map[string]any, _ tools.Context) (tools.PermissionDecision, error) {
		if !yes && blocked[toolName] {
			return tools.PermissionDecision{
				Behavior: tools.Deny,
				Message:  "non-interactive plan mode (pass --yes to allow writes/bash)",
			}, nil
		}
		return tools.PermissionDecision{Behavior: tools.Allow, UpdatedInput: input}, nil
	}
	sysPrompt := fmt.Sprintf("You are a concise coding assistant running headlessly in read-only PLAN mode inside %s. Writes, edits, and bash are disabled — use read, ls, glob, grep, web_search, and web_fetch to inspect, then answer clearly.", cwd)
	if yes {
		sysPrompt = fmt.Sprintf("You are a concise coding assistant running headlessly inside %s. Use read/grep/glob/edit/write for files, bash for tests/builds/git, and web_search/web_fetch for current web info.", cwd)
	}

	loop := agentloop.NewLoop(client)
	if cfg.ContextLength > 0 {
		loop.Config.BlockingTokenLimit = cfg.ContextLength
	}
	loop.Config.DefaultMaxTurns = maxTurns
	params := agentloop.QueryParams{
		Messages:        []types.Message{{Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: prompt}}}},
		SystemPrompt:    sysPrompt,
		CanUseTool:      canUse,
		ToolUseContext:  tools.Context{Options: tools.Options{MainLoopModel: cfg.Model, Tools: enabled, IsNonInteractiveSession: true}, AbortController: ctx, RequireCanUseTool: true},
		MaxOutputTokens: cfg.MaxTokens,
		Temperature:     cfg.Temperature,
		TemperatureSet:  cfg.TemperatureSet,
		ReasoningEffort: cfg.Effort,
	}

	started := time.Now()
	stream, err := loop.Query(ctx, params)
	if err != nil {
		return err
	}
	var text strings.Builder
	var toolCalls, turns int
	toolStarts := map[string]time.Time{}
	printedBytes := 0
	endsWithNL := true
	stopReason := "complete"

	for ev := range stream {
		switch e := ev.(type) {
		case types.StreamTextDelta:
			clean := tui.SanitizeTerminalText(e.Text)
			if clean != "" {
				text.WriteString(clean)
				if !jsonOut {
					_, _ = io.WriteString(out, clean)
					printedBytes += len(clean)
					endsWithNL = strings.HasSuffix(clean, "\n")
				}
			}
		case types.StreamToolUse:
			toolCalls++
			toolStarts[e.Block.ID] = time.Now()
			if !jsonOut {
				if printedBytes > 0 && !endsWithNL {
					_, _ = io.WriteString(out, "\n")
					endsWithNL = true
				}
				if arg := shortHeadlessToolArg(e.Block.Input); arg != "" {
					_, _ = fmt.Fprintf(errOut, "→ %s %s\n", e.Block.Name, arg)
				} else {
					_, _ = fmt.Fprintf(errOut, "→ %s\n", e.Block.Name)
				}
			}
		case types.StreamMessage:
			if e.Message.Role == types.RoleAssistant {
				turns++
			}
			for _, b := range e.Message.Content {
				if tr, ok := b.(types.ToolResultBlock); ok && !jsonOut {
					mark := "✓"
					if tr.IsError {
						mark = "✗"
					}
					dur := time.Since(toolStarts[tr.ToolUseID]).Round(time.Millisecond)
					_, _ = fmt.Fprintf(errOut, "%s tool (%s)\n", mark, dur)
				}
			}
		case types.StreamTerminal:
			if e.Reason != "" {
				stopReason = e.Reason
			}
			if e.Error != nil && !jsonOut {
				return e.Error
			}
		case types.StreamError:
			if !jsonOut {
				return e.Error
			}
			stopReason = "error"
		}
	}

	usage := loop.LastTokenUsage()
	tps := usage.DecodeTPS
	if tps <= 0 && usage.OutputTokens >= 4 {
		if secs := time.Since(started).Seconds(); secs >= 0.15 {
			tps = float64(usage.OutputTokens) / secs
		}
	}
	if jsonOut {
		return json.NewEncoder(out).Encode(headlessRunResult{
			Model:        cfg.Model,
			StopReason:   stopReason,
			Turns:        turns,
			ToolCalls:    toolCalls,
			Text:         text.String(),
			InputTokens:  usage.InputTokens,
			OutputTokens: usage.OutputTokens,
			DecodeTPS:    tps,
		})
	}
	if printedBytes == 0 && text.Len() > 0 {
		_, _ = fmt.Fprintln(out, text.String())
	} else if !endsWithNL {
		_, _ = io.WriteString(out, "\n")
	}
	return nil
}

func runSessionsCLI(cwd string, args []string, out io.Writer) error {
	jsonOut := false
	for _, a := range args {
		switch a {
		case "list":
		case "--json":
			jsonOut = true
		default:
			return errors.New("usage: agent-harness sessions [list] [--json]")
		}
	}
	sm, err := state.NewSessionManager()
	if err != nil {
		return err
	}
	list, _, err := sm.ListSessionsWithIssues()
	if err != nil {
		return err
	}
	pStore := projects.NewStore(config.DataHome())
	projBySession := map[string]string{}
	if ps, err := pStore.Load(); err == nil {
		for _, p := range ps {
			for _, sid := range p.SessionIDs {
				projBySession[sid] = p.Name
			}
		}
	}
	type row struct {
		ID           string    `json:"id"`
		Title        string    `json:"title,omitempty"`
		Project      string    `json:"project,omitempty"`
		Model        string    `json:"model,omitempty"`
		MessageCount int       `json:"message_count"`
		Turns        int       `json:"turns"`
		UpdatedAt    time.Time `json:"updated_at"`
	}
	rows := make([]row, 0, len(list))
	for _, s := range list {
		rows = append(rows, row{
			ID:           s.ID,
			Title:        s.ID,
			Project:      projBySession[s.ID],
			Model:        s.Model,
			MessageCount: s.MessageCount,
			Turns:        s.Turns,
			UpdatedAt:    s.UpdatedAt,
		})
	}
	if jsonOut {
		return json.NewEncoder(out).Encode(rows)
	}
	if len(rows) == 0 {
		_, err = fmt.Fprintln(out, "No saved sessions.")
		return err
	}
	for _, r := range rows {
		tag := ""
		if r.Project != "" {
			tag = " [" + r.Project + "]"
		}
		title := r.Title
		if title == "" {
			title = r.ID
		}
		_, _ = fmt.Fprintf(out, "%-12s %s%s (%d turns, %d msgs)\n", r.ID[:min(12, len(r.ID))], title, tag, r.Turns, r.MessageCount)
	}
	return nil
}

func runProjectsCLI(args []string, out io.Writer) error {
	jsonOut := false
	for _, a := range args {
		switch a {
		case "list":
		case "--json":
			jsonOut = true
		default:
			return errors.New("usage: agent-harness projects [list] [--json]")
		}
	}
	list, err := projects.NewStore(config.DataHome()).Load()
	if err != nil {
		return err
	}
	if jsonOut {
		return json.NewEncoder(out).Encode(list)
	}
	if len(list) == 0 {
		_, err = fmt.Fprintln(out, "No projects yet.")
		return err
	}
	for _, p := range list {
		desc := ""
		if p.Description != "" {
			desc = " — " + p.Description
		}
		_, _ = fmt.Fprintf(out, "%s (%d chats)%s\n", p.Name, len(p.SessionIDs), desc)
	}
	return nil
}
