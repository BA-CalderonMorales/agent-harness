package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
	"github.com/BA-CalderonMorales/agent-harness/pkg/types"
)

// ask sends only the supplied prompt. No session, workspace context or tools.
func ask(ctx context.Context, cwd string, args []string, in io.Reader, out io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: agent-harness ask 'prompt' | agent-harness ask -")
	}
	prompt := args[0]
	const limit = 1 << 20
	if prompt == "-" {
		data, err := readPrompt(ctx, io.LimitReader(in, limit+1))
		if err != nil {
			return err
		}
		prompt = string(data)
	}
	if len(prompt) > limit || strings.TrimSpace(prompt) == "" {
		return fmt.Errorf("supply a nonempty prompt up to 1 MiB")
	}
	app := &App{cwd: cwd}
	if err := app.initConfig(); err != nil {
		return err
	}
	if app.bootNotice != "" {
		return fmt.Errorf("provider needs setup · run agent-harness setup")
	}
	return singleReply(ctx, app.config, prompt, out)
}

func singleReply(ctx context.Context, c *config.LayeredConfig, prompt string, out io.Writer) error {
	client := llm.NewHTTPClientWithBaseURLTimeout(c.Provider, c.APIKey, c.EndpointURL, c.HTTPTimeout)
	req := llm.Request{Model: c.Model, MaxTokens: c.MaxTokens, Temperature: c.Temperature, TemperatureSet: c.TemperatureSet,
		Messages: []types.Message{{Role: types.RoleUser, Content: []types.ContentBlock{types.TextBlock{Text: prompt}}}}}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	events, err := client.Stream(ctx, req)
	if err != nil {
		return replyError(err)
	}
	var answer strings.Builder
	for event := range events {
		switch e := event.(type) {
		case types.LLMTextDelta:
			answer.WriteString(e.Delta)
		case types.LLMError:
			return replyError(e.Error)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if strings.TrimSpace(tui.SanitizeTerminalText(answer.String())) == "" {
		return fmt.Errorf("no text returned · check the model and token limit")
	}
	_, err = fmt.Fprintln(out, tui.SanitizeTerminalText(answer.String()))
	return err
}

func replyError(err error) error {
	if err == nil {
		return fmt.Errorf("response ended without a reply")
	}
	detail := tui.SanitizeTerminalText(err.Error())
	if tui.ClassifyProviderError(detail) == tui.ProviderErrLoad {
		return fmt.Errorf("%s\n  %s", detail, tui.LoadRecovery(detail))
	}
	return fmt.Errorf("%s", detail)
}

// A pipe can stay open after SIGINT. Don't wait for EOF on cancellation.
// The buffered channel also lets a late read finish after the CLI returns.
func readPrompt(ctx context.Context, in io.Reader) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	go func() { b, err := io.ReadAll(in); done <- result{b, err} }()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-done:
		return r.data, r.err
	}
}
