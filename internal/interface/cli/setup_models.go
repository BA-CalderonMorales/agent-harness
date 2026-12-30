package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/hardware"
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
	hw := hardware.Detect()
	ranked := hardware.RankModelIDs(hw, cfg.Provider, ids)
	type choice struct {
		ID        string `json:"id"`
		Hint      string `json:"hint,omitempty"`
		Selected  bool   `json:"selected"`
		FitBadge  string `json:"fit_badge,omitempty"`
		FitReason string `json:"fit_reason,omitempty"`
	}
	rows := make([]choice, 0, len(ranked))
	for _, id := range ranked {
		fit := hardware.EvaluateModelFit(hw, cfg.Provider, id)
		rows = append(rows, choice{
			ID:        id,
			Hint:      config.ModelHint(cfg.Provider, id),
			Selected:  id == cfg.Model,
			FitBadge:  fit.Badge,
			FitReason: fit.Reason,
		})
	}
	if jsonOut {
		return json.NewEncoder(out).Encode(rows)
	}
	if len(rows) == 0 {
		return fmt.Errorf("no models listed · install a model in your local runtime")
	}
	fmt.Fprintln(out, hw.FullSummary())
	fmt.Fprintln(out, hardware.TierGuidance(hw, cfg.Provider))
	fmt.Fprintln(out, "* selected · Ranked best fit first for this machine.")
	for _, row := range rows {
		mark := " "
		if row.Selected {
			mark = "*"
		}
		fit := ""
		if row.FitBadge != "" {
			fit = "[" + row.FitBadge + "] "
		}
		fmt.Fprintf(out, "%s %-32s %s%s\n", mark, tui.SanitizeTerminalText(row.ID), fit, row.Hint)
	}
	if cfg.Provider == "lemonade" {
		fmt.Fprintln(out, "Task hints reflect one NPU evaluation. Download sizes differ from memory use.")
	}
	_, err = fmt.Fprintln(out, "Choose with agent-harness settings set model MODEL_ID, then run agent-harness setup --test.")
	return err
}
