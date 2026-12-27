package main

import (
	"context"
	"fmt"
	"io"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/cli"
)

// Defer credential resolution until the CLI has accepted a valid prompt.
func ask(ctx context.Context, cwd string, args []string, in io.Reader, out io.Writer) error {
	return cli.Ask(ctx, func() (*config.LayeredConfig, error) {
		app := &App{cwd: cwd}
		if err := app.initConfig(); err != nil {
			return nil, err
		}
		if app.bootNotice != "" {
			return nil, fmt.Errorf("provider needs setup · run agent-harness setup")
		}
		return app.config, nil
	}, args, in, out)
}
