package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
)

type setupReport struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	State    string `json:"state"`
	Detail   string `json:"detail"`
	Next     string `json:"next"`
}

var ErrCheckFailed = errors.New("model check failed")

const setupUsage = "usage: agent-harness setup [--models | --test] [--json]"

// Setup reports local availability without loading credentials.
func Setup(ctx context.Context, cwd string, args []string, out io.Writer) error {
	var models, test, jsonOut bool
	for _, arg := range args {
		switch arg {
		case "--json":
			jsonOut = true
		case "--models":
			models = true
		case "--test":
			test = true
		case "-h", "--help":
			_, err := fmt.Fprintln(out, setupUsage+"\nCheck the server without loading weights. --models lists local choices. --test sends one short prompt to the configured local runtime and may load the model.")
			return err
		default:
			return errors.New(setupUsage)
		}
	}
	cfg, err := config.NewLayeredLoader(cwd).Load()
	if err != nil {
		return err
	}
	if models && test {
		return errors.New(setupUsage)
	}
	if models {
		return setupModels(cfg, jsonOut, out)
	}
	report := checkSetup(ctx, cfg, test)
	if jsonOut {
		err = json.NewEncoder(out).Encode(report)
	} else {
		_, err = fmt.Fprintf(out, "\n  %s  ·  %s  [%s]\n  %s\n\n  → %s\n\n", tui.SanitizeTerminalText(report.Provider), tui.SanitizeTerminalText(report.Model), report.State, tui.SanitizeTerminalText(report.Detail), report.Next)
	}
	if err == nil && test && report.State != "ready" {
		return ErrCheckFailed
	}
	return err
}

func checkSetup(ctx context.Context, cfg *config.LayeredConfig, test bool) setupReport {
	r := setupReport{Provider: cfg.Provider, Model: cfg.Model}
	cli := "agent-harness"
	if strings.HasPrefix(os.Args[0], "./") {
		cli = os.Args[0]
	}
	if !config.IsLocalProvider(cfg.Provider) {
		r.State = "unverified"
		r.Detail = "Hosted inference can incur fees. No prompt sent."
		r.Next = "Open Home and press p to configure a provider. --test is local only."
		return r
	}
	prober := llm.NewHTTPProber(cfg.Provider, "", cfg.EndpointURL)
	prober.Model = cfg.Model
	state, detail := prober.Probe(ctx)
	r.State = state.String()
	r.Detail = detail
	r.Next = config.LocalStep(cfg.Provider)
	if state != llm.ProviderReady {
		if cfg.Provider == "local" && cfg.EndpointURL == config.DefaultEndpointURL {
			r.Next = "For Lemonade, run " + cli + " settings set provider lemonade, then " + cli + " setup --models. For a custom server, check AH_ENDPOINT_URL."
		}
		if state == llm.ProviderWarning {
			r.Next = "Choose a listed model with " + cli + " settings set model MODEL_ID or press p on Home."
			if cfg.Provider == "lemonade" {
				r.Next = "Run lemonade list --downloaded, then " + cli + " settings set model MODEL_ID."
			}
		}
		return r
	}
	r.State = "listed"
	r.Detail = "Server reachable. The first request may load the model."
	r.Next = cli + " setup --test or " + cli + " setup --models"
	if !test {
		return r
	}
	// Use exactly the probed local configuration. No credential lookup or tool loop.
	if err := singleReply(ctx, cfg, "Reply with OK.", io.Discard); err != nil {
		r.State = "failed"
		r.Detail = tui.SanitizeTerminalText(err.Error())
		r.Next = "Run " + cli + " setup --models to check local choices, then " + cli + " setup --test."
		if tui.ClassifyProviderError(r.Detail) == tui.ProviderErrConnection {
			r.Next = config.LocalStep(cfg.Provider) + " Retry with " + cli + " setup --test."
		}
		if cfg.Provider == "lemonade" {
			if hint := localBackendHint(ctx, cfg.EndpointURL, r.Detail); hint != "" {
				r.Next = hint + " Retry with " + cli + " setup --test."
			}
		}
		return r
	}
	r.State = "ready"
	r.Detail = "Received a text reply from the selected model."
	r.Next = cli + " ask 'Explain goroutines simply'"
	return r
}
