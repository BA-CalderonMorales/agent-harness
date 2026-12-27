package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
)

func setupModels(cfg *config.LayeredConfig, jsonOut bool, out io.Writer) error {
	if !config.IsLocalProvider(cfg.Provider) {
		return fmt.Errorf("--models lists local providers only")
	}
	client := llm.NewHTTPClientWithBaseURL(cfg.Provider, "", cfg.EndpointURL)
	client.HTTPClient.Timeout = 3 * time.Second
	ids, err := client.ListModels()
	if err != nil {
		return fmt.Errorf("cannot list local models · %s", config.LocalStep(cfg.Provider))
	}
	type choice struct {
		ID       string `json:"id"`
		Hint     string `json:"hint,omitempty"`
		Selected bool   `json:"selected"`
	}
	rows := make([]choice, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, choice{id, config.ModelHint(cfg.Provider, id), id == cfg.Model})
	}
	if jsonOut {
		return json.NewEncoder(out).Encode(rows)
	}
	if len(rows) == 0 {
		return fmt.Errorf("no models listed · install a model in your local runtime")
	}
	fmt.Fprintln(out, config.MachineHint())
	fmt.Fprintln(out, "* selected · Leave memory for context and other apps.")
	for _, row := range rows {
		mark := " "
		if row.Selected {
			mark = "*"
		}
		fmt.Fprintf(out, "%s %-32s %s\n", mark, tui.SanitizeTerminalText(row.ID), row.Hint)
	}
	if cfg.Provider == "lemonade" {
		fmt.Fprintln(out, "Task hints reflect one NPU evaluation. Download sizes differ from memory use.")
	}
	_, err = fmt.Fprintln(out, "Choose with agent-harness settings set model MODEL_ID, then run agent-harness setup --test.")
	return err
}
