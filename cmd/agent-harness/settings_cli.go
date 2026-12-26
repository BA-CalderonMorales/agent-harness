package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/approval"
)

type cliSettingRow struct {
	Key         string `json:"key"`
	Category    string `json:"category"`
	Value       string `json:"value"`
	Source      string `json:"source"`
	Description string `json:"description"`
	Lab         bool   `json:"lab,omitempty"`
}

const settingsCLIUsage = `Usage: agent-harness settings [command] [flags]

Commands:
  list                  Show all settings and Labs flags (default)
  get <key>             Print one setting's resolved value
  set <key> <value>     Update a setting or Labs flag in user settings.json
  reset <key>           Clear a user override and fall back to project/default

Flags:
  --labs                Show only experimental Labs flags
  --json                Emit machine-readable JSON
  -h, --help            Show this help`

// runSettingsCLI exposes both core settings and Labs flags on the CLI so
// scripts and users can inspect or change configuration without opening the TUI.
func runSettingsCLI(args []string, cwd string, out io.Writer) error {
	var asJSON, labsOnly bool
	pos := make([]string, 0, len(args))
	for _, a := range args {
		switch a {
		case "-h", "--help", "help":
			fmt.Fprintln(out, settingsCLIUsage)
			return nil
		case "--json":
			asJSON = true
		case "--labs":
			labsOnly = true
		default:
			if strings.HasPrefix(a, "-") {
				return fmt.Errorf("unknown flag %q\n%s", a, settingsCLIUsage)
			}
			pos = append(pos, a)
		}
	}

	loader := config.NewLayeredLoader(cwd)
	cfg, err := loader.Load()
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	if len(pos) == 0 || (len(pos) == 1 && pos[0] == "list") {
		return printSettingsList(out, cfg, labsOnly, asJSON)
	}
	switch pos[0] {
	case "get":
		if len(pos) != 2 {
			return fmt.Errorf("usage: agent-harness settings get <key> [--json]")
		}
		return getSettingCLI(out, cfg, pos[1], asJSON)
	case "set":
		if len(pos) != 3 {
			return fmt.Errorf("usage: agent-harness settings set <key> <value>")
		}
		return setSettingCLI(loader, cfg, pos[1], pos[2], out)
	case "reset":
		if len(pos) != 2 {
			return fmt.Errorf("usage: agent-harness settings reset <key>")
		}
		return resetSettingCLI(loader, cfg, pos[1], out)
	default:
		return fmt.Errorf("%s", settingsCLIUsage)
	}
}

func collectCLISettings(cfg *config.LayeredConfig, labsOnly bool) []cliSettingRow {
	var rows []cliSettingRow
	if !labsOnly {
		theme := cfg.Theme
		if theme == "" {
			theme = "default"
		}
		effort := cfg.Effort
		if effort == "" {
			effort = config.DefaultEffort
		}
		execMode := cfg.ExecutionMode
		if execMode == "" {
			execMode = approval.ModeInteractive.String()
		}
		core := []struct {
			key, cat, val, desc string
			pinned              bool
			pinEnv              string
		}{
			{"provider", "Provider & Connection", cfg.Provider, "Hosted provider or local runtime.", cfg.ProviderPinned, "AH_PROVIDER"},
			{"endpoint_url", "Provider & Connection", cfg.EndpointURL, "OpenAI-compatible API base URL.", cfg.EndpointPinned, "AH_ENDPOINT_URL"},
			{"runtime", "Provider & Connection", cfg.Runtime, "Local runtime (llama.cpp, ollama, lemonade).", cfg.RuntimePinned, "AH_RUNTIME"},
			{"model", "Model & Agent Behavior", cfg.Model, "Default model identifier.", cfg.ModelPinned, "AH_MODEL"},
			{"persona", "Model & Agent Behavior", cfg.Persona, "Agent behavior mode (developer, designer, pm, scientist, explorer).", false, ""},
			{"context_length", "Model & Agent Behavior", strconv.Itoa(cfg.ContextLength), "Model context window in tokens.", false, ""},
			{"max_tokens", "Model & Agent Behavior", strconv.Itoa(cfg.MaxTokens), "Maximum output tokens per turn.", false, ""},
			{"temperature", "Model & Agent Behavior", fmt.Sprintf("%.2f", cfg.Temperature), "Sampling temperature (0.0-2.0).", false, ""},
			{"reasoning_effort", "Model & Agent Behavior", effort, "Reasoning effort (low, medium, high).", false, ""},
			{"permission_mode", "Workspace & Permissions", cfg.PermissionMode.String(), "Permission preset (read-only, workspace-write, danger-full-access).", false, ""},
			{"execution_mode", "Workspace & Permissions", execMode, "Approval mode (interactive or yolo).", false, ""},
			{"perm_read", "Workspace & Permissions", boolWord(cfg.PermRead), "Allow read/search tools.", false, ""},
			{"perm_write", "Workspace & Permissions", boolWord(cfg.PermWrite), "Allow write/edit tools.", false, ""},
			{"perm_delete", "Workspace & Permissions", boolWord(cfg.PermDelete), "Allow delete tools.", false, ""},
			{"perm_execute", "Workspace & Permissions", boolWord(cfg.PermExecute), "Enable shell commands.", false, ""},
			{"session_dir", "System & Storage", cfg.SessionDir, "Directory for saved sessions.", false, ""},
			{"tagline", "Appearance", cfg.Tagline, "Home dashboard tagline.", false, ""},
			{"theme", "Appearance", theme, "TUI color palette.", false, ""},
			{"reduced_motion", "Appearance", boolWord(cfg.ReducedMotion), "Disable TUI animation shimmer.", false, ""},
		}
		for _, c := range core {
			src := "default"
			if c.pinned {
				src = "env:" + c.pinEnv
			} else if cfg.LayerSet(c.key) {
				src = "config"
			}
			rows = append(rows, cliSettingRow{
				Key: c.key, Category: c.cat, Value: c.val, Source: src, Description: c.desc,
			})
		}
	}
	for _, lab := range config.Labs {
		rows = append(rows, cliSettingRow{
			Key: lab.Key, Category: "Labs (experimental, off by default)",
			Value: boolWord(cfg.LabEnabled(lab.Key)), Source: labSource(cfg, lab),
			Description: lab.Description, Lab: true,
		})
	}
	return rows
}

func printSettingsList(out io.Writer, cfg *config.LayeredConfig, labsOnly, asJSON bool) error {
	rows := collectCLISettings(cfg, labsOnly)
	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	maxKey, maxVal := 0, 0
	for _, r := range rows {
		if len(r.Key) > maxKey {
			maxKey = len(r.Key)
		}
		if v := displayVal(r); len(v) > maxVal && !r.Lab {
			maxVal = len(v)
		}
	}
	if maxVal > 36 {
		maxVal = 36
	}
	cat := ""
	for _, r := range rows {
		if r.Category != cat {
			if cat != "" {
				fmt.Fprintln(out)
			}
			cat = r.Category
			fmt.Fprintln(out, cat)
		}
		if r.Lab {
			state := "off"
			if r.Value == "on" {
				state = "on "
			}
			fmt.Fprintf(out, "  [%s]  %-*s  %s  (%s)\n", state, maxKey, r.Key, r.Description, r.Source)
			continue
		}
		fmt.Fprintf(out, "  %-*s  %-*s  (%s)\n", maxKey, r.Key, maxVal, displayVal(r), r.Source)
	}
	return nil
}

func displayVal(r cliSettingRow) string {
	if r.Value == "" {
		return "(unset)"
	}
	return r.Value
}

func getSettingCLI(out io.Writer, cfg *config.LayeredConfig, key string, asJSON bool) error {
	key = canonicalSettingKey(key)
	for _, r := range collectCLISettings(cfg, false) {
		if r.Key == key {
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(r)
			}
			fmt.Fprintln(out, r.Value)
			return nil
		}
	}
	return fmt.Errorf("unknown setting %q; run `agent-harness settings list`", key)
}

func setSettingCLI(loader *config.LayeredLoader, cfg *config.LayeredConfig, rawKey, rawVal string, out io.Writer) error {
	key := canonicalSettingKey(rawKey)
	if _, ok := config.LookupLab(key); ok {
		on, valid := parseSwitch(rawVal)
		if !valid {
			return fmt.Errorf("expected on or off for %s", key)
		}
		return updateLabCLI(loader, cfg, key, &on, out)
	}
	val, err := validateCoreSetting(key, rawVal)
	if err != nil {
		return err
	}
	patch := map[string]interface{}{key: val}
	if key == "provider" {
		if provider, ok := val.(string); ok {
			patch["endpoint_url"] = config.DefaultEndpointForProvider(provider)
		}
	}
	if key == "permission_mode" {
		if mode, err := config.ParsePermissionMode(fmt.Sprint(val)); err == nil {
			patch["perm_read"] = true
			patch["perm_write"] = mode != config.PermissionReadOnly
			patch["perm_delete"] = mode == config.PermissionDangerFullAccess
			patch["perm_execute"] = mode == config.PermissionDangerFullAccess
		}
	}
	if err := loader.SaveSettings(config.SourceUser, patch); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	fmt.Fprintf(out, "set %s %v\n", key, rawVal)
	if pin := coreSettingEnvPin(cfg, key); pin != "" {
		fmt.Fprintf(out, "note: %s overrides %s in this session\n", pin, key)
	}
	return nil
}

func coreSettingEnvPin(cfg *config.LayeredConfig, key string) string {
	switch key {
	case "provider":
		if cfg.ProviderPinned {
			return "AH_PROVIDER"
		}
	case "endpoint_url":
		if cfg.EndpointPinned {
			return "AH_ENDPOINT_URL"
		}
	case "runtime":
		if cfg.RuntimePinned {
			return "AH_RUNTIME"
		}
	case "model":
		if cfg.ModelPinned {
			return "AH_MODEL"
		}
	}
	return ""
}

func resetSettingCLI(loader *config.LayeredLoader, cfg *config.LayeredConfig, rawKey string, out io.Writer) error {
	key := canonicalSettingKey(rawKey)
	if _, ok := config.LookupLab(key); ok {
		return updateLabCLI(loader, cfg, key, nil, out)
	}
	if !isCoreSettingKey(key) {
		return fmt.Errorf("unknown setting %q; run `agent-harness settings list`", rawKey)
	}
	if err := loader.SaveSettings(config.SourceUser, map[string]interface{}{key: nil}); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	fmt.Fprintf(out, "reset %s to default\n", key)
	return nil
}

func labSource(cfg *config.LayeredConfig, lab config.Lab) string {
	switch {
	case cfg.LabPinned(lab.Key):
		return "env:" + cfg.LabPinnedBy(lab.Key)
	case cfg.LabSetByLocal(lab.Key):
		return "local"
	case cfg.LabsSaved != nil:
		if _, ok := cfg.LabsSaved[lab.Key]; ok {
			return "settings"
		}
	}
	return "default"
}

func updateLabCLI(loader *config.LayeredLoader, cfg *config.LayeredConfig, key string, value *bool, out io.Writer) error {
	lab, ok := config.LookupLab(key)
	if !ok {
		names := make([]string, 0, len(config.Labs))
		for _, l := range config.Labs {
			names = append(names, l.Key)
		}
		return fmt.Errorf("unknown flag %q; valid flags: %s", key, strings.Join(names, ", "))
	}
	if cfg.LabPinned(lab.Key) {
		return fmt.Errorf("%s is pinned by %s for this session", lab.Key, cfg.LabPinnedBy(lab.Key))
	}
	if cfg.LabSetByLocal(lab.Key) {
		return fmt.Errorf("%s is set by settings.local.json; edit that file instead", lab.Key)
	}
	if value == nil {
		cfg.ClearLab(lab.Key)
	} else {
		cfg.SetLab(lab.Key, *value)
	}
	if err := loader.SaveSettings(config.SourceUser, cfg.LabSettingsValues()); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	if value == nil {
		fmt.Fprintf(out, "reset %s to default\n", lab.Key)
	} else {
		fmt.Fprintf(out, "set %s %s\n", lab.Key, boolWord(*value))
	}
	return nil
}

func settingsCLIArgs(args []string) ([]string, bool) {
	if len(args) > 0 && args[0] == "settings" {
		return args[1:], true
	}
	return nil, false
}

func maybeRunSettingsCLI() (bool, error) {
	rest, ok := settingsCLIArgs(os.Args[1:])
	if !ok {
		return false, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return true, err
	}
	return true, runSettingsCLI(rest, cwd, os.Stdout)
}
