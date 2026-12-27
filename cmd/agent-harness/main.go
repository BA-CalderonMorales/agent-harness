// Package main provides the entry point for agent-harness.
//
// The application is organized into layers:
//   - main: entry point only
//   - app: App struct and lifecycle
//   - init: initialization (config, session, tools, commands)
//   - handlers: user input processing
//   - delegates: TUI integration
//   - helpers: utility functions
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/interface/cli"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
)

var (
	Version   = devVersion
	BuildTime = "unknown"
	GitSHA    = "unknown"
	GitTag    = "unknown"
)

func main() {
	if err := run(); err != nil {
		if err == cli.ErrCheckFailed {
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "\n%s\n", renderCLIError(err.Error()))
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		return runServe(os.Args[2:])
	}
	if len(os.Args) > 1 && (os.Args[1] == "setup" || os.Args[1] == "ask") {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if os.Args[1] == "setup" {
			return cli.Setup(ctx, cwd, os.Args[2:], os.Stdout)
		}
		return ask(ctx, cwd, os.Args[2:], os.Stdin, os.Stdout)
	}
	if rest, ok := cli.SettingsArgs(os.Args[1:]); ok {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		return cli.Settings(rest, cwd, os.Stdout)
	}
	var showVersion, showHelp bool
	flag.BoolVar(&showVersion, "version", false, "Show version")
	flag.BoolVar(&showVersion, "v", false, "Show version (shorthand)")
	flag.BoolVar(&showHelp, "help", false, "Show help")
	flag.BoolVar(&showHelp, "h", false, "Show help (shorthand)")

	var showDiagnose bool
	flag.BoolVar(&showDiagnose, "diagnose", false, "Diagnose configuration issues")
	flag.BoolVar(&showDiagnose, "d", false, "Diagnose configuration issues (shorthand)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: agent-harness [options]\n       agent-harness serve [--addr host:port] [--token value] [--workspace dir]  Start the localhost mobile API\n       agent-harness setup [--models | --test] [--json]  List status or test one local reply\n       agent-harness ask <prompt|->   Send one prompt without tools or session history\n       agent-harness settings [list|get <key>|set <key> <value>|reset <key>] [--labs] [--json]\n\n")
		fmt.Fprintf(os.Stderr, "Agent Harness - AI-powered coding assistant\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		fmt.Fprintf(os.Stderr, "  -v, --version    Show version\n")
		fmt.Fprintf(os.Stderr, "  -h, --help       Show help\n")
		fmt.Fprintf(os.Stderr, "  -d, --diagnose   Diagnose configuration issues\n")
		fmt.Fprintf(os.Stderr, "\nFor more: https://github.com/BA-CalderonMorales/agent-harness\n")
	}

	flag.Parse()

	if showVersion {
		printVersion()
		return nil
	}

	if showHelp {
		flag.Usage()
		return nil
	}

	if showDiagnose {
		return runDiagnose()
	}

	app, err := newApp()
	if err != nil {
		return err
	}
	defer func() { _ = app.mcpManager.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	done := make(chan struct{})
	go func() {
		select {
		case <-done:
			return
		case <-sigCh:
		}
		cancel()
		if ta := app.activeTUI.Load(); ta != nil {
			ta.Send(tui.QuitMsg{})
			select {
			case <-done:
				return
			case <-time.After(2 * time.Second):
			}
		}
		if app.sessionManager != nil {
			_, _ = app.sessionManager.SaveCurrent()
		}
		_ = app.mcpManager.Close()
		os.Exit(0)
	}()

	_ = ctx
	err = app.run()
	if app.sessionManager != nil {
		_, _ = app.sessionManager.SaveCurrent()
	}
	close(done)
	return err
}

func printVersion() {
	fmt.Printf("agent-harness %s\n", Version)
	fmt.Printf("  Build type: %s\n", buildType(Version))
	if GitTag != "unknown" && GitTag != "" {
		fmt.Printf("  Tag: %s\n", GitTag)
	}
	if BuildTime != "unknown" && BuildTime != "" {
		fmt.Printf("  Built: %s\n", BuildTime)
	}
	if GitSHA != "unknown" && GitSHA != "" {
		fmt.Printf("  Git: %s\n", GitSHA)
	}
}
