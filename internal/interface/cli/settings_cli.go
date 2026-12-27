package cli

import (
	"encoding/json"
	"fmt"
	"io"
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
func Settings(args []string, cwd string, out io.Writer) error {
	var asJSON, labsOnly, endFlags bool
	pos := make([]string, 0, len(args))
	for _, a := range args {
		// In `set <key> <value>`, treat the value position literally so values
		// like "help", "--json", or "-hello" are stored rather than parsed as flags.
		inSetValue := len(pos) == 2 && pos[0] == "set"
		if endFlags || inSetValue {
			pos = append(pos, a)
			continue
		}
		if a == "--" {
			endFlags = true
			continue
		}
		if a == "-h" || a == "--help" || (len(pos) == 0 && a == "help") {
			fmt.Fprintln(out, settingsCLIUsage)
			return nil
		}
		switch a {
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

	// Preserve existing preferences when ~/.agent-harness/settings.json has not
	// yet been migrated into the XDG config directory.
	_ = config.MigrateLegacyHome()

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
		execMode := EffectiveExecutionMode(cfg).String()
		permRead, permWrite, permDelete, permExecute := config.EffectiveGranularPermissions(cfg)
		tempStr := strconv.FormatFloat(cfg.Temperature, 'f', -1, 64)
		core := []struct {
			key, cat, val, desc string
		}{
			{"provider", "Provider & Connection", cfg.Provider, "Hosted provider or local runtime."},
			{"endpoint_url", "Provider & Connection", cfg.EndpointURL, "OpenAI-compatible API base URL."},
			{"runtime", "Provider & Connection", cfg.Runtime, "Local runtime (llama.cpp, ollama, lemonade)."},
			{"model", "Model & Agent Behavior", cfg.Model, "Default model identifier."},
			{"persona", "Model & Agent Behavior", cfg.Persona, "Agent behavior mode (developer, designer, pm, scientist, explorer)."},
			{"context_length", "Model & Agent Behavior", strconv.Itoa(cfg.ContextLength), "Model context window in tokens."},
			{"max_tokens", "Model & Agent Behavior", strconv.Itoa(cfg.MaxTokens), "Maximum output tokens per turn."},
			{"temperature", "Model & Agent Behavior", tempStr, "Sampling temperature (0.0-2.0)."},
			{"reasoning_effort", "Model & Agent Behavior", effort, "Reasoning effort (low, medium, high)."},
			{"permission_mode", "Workspace & Permissions", cfg.PermissionMode.String(), "Permission preset (read-only, workspace-write, danger-full-access)."},
			{"execution_mode", "Workspace & Permissions", execMode, "Approval mode (interactive or yolo)."},
			{"perm_read", "Workspace & Permissions", boolWord(permRead), "Allow read/search tools."},
			{"perm_write", "Workspace & Permissions", boolWord(permWrite), "Allow write/edit tools."},
			{"perm_delete", "Workspace & Permissions", boolWord(permDelete), "Allow delete tools."},
			{"perm_execute", "Workspace & Permissions", boolWord(permExecute), "Enable shell commands."},
			{"session_dir", "System & Storage", cfg.SessionDir, "Directory for saved sessions."},
			{"tagline", "Appearance", cfg.Tagline, "Home dashboard tagline."},
			{"theme", "Appearance", theme, "TUI color palette."},
			{"reduced_motion", "Appearance", boolWord(cfg.ReducedMotion), "Disable TUI animation shimmer."},
		}
		for _, c := range core {
			src := "default"
			if env := cfg.EnvOverride(c.key); env != "" {
				src = "env:" + env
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
	switch key {
	case "provider":
		if provider, ok := val.(string); ok {
			patch["endpoint_url"] = config.DefaultEndpointForProvider(provider)
		}
	case "permission_mode":
		// Let the preset own granular defaults at load time instead of
		// writing synthetic perm_* overrides that would survive a reset.
		patch["perm_read"] = nil
		patch["perm_write"] = nil
		patch["perm_delete"] = nil
		patch["perm_execute"] = nil
	case "perm_read", "perm_write", "perm_delete", "perm_execute":
		// Preserve effective sibling preset switches when transitioning from
		// preset-derived defaults to explicit granular overrides.
		if !cfg.PermExplicit {
			r, w, d, x := config.EffectiveGranularPermissions(cfg)
			patch["perm_read"] = r
			patch["perm_write"] = w
			patch["perm_delete"] = d
			patch["perm_execute"] = x
			patch[key] = val
		}
	}
	if err := loader.SaveSettings(config.SourceUser, patch); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	fmt.Fprintf(out, "set %s %v\n", key, rawVal)
	if env := cfg.EnvOverride(key); env != "" {
		fmt.Fprintf(out, "note: %s overrides %s in this session\n", env, key)
	}
	return nil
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
	if cfg.LabSetByProject(lab.Key) {
		return "project"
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
	// Persist only the single modified lab key so concurrent edits to other
	// flags are never overwritten from a stale snapshot.
	var saveVal interface{}
	if v, ok := cfg.LabsSaved[lab.Key]; ok {
		saveVal = v
	}
	if err := loader.SaveSettings(config.SourceUser, map[string]interface{}{lab.Key: saveVal}); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	if value == nil {
		fmt.Fprintf(out, "reset %s to default\n", lab.Key)
	} else {
		fmt.Fprintf(out, "set %s %s\n", lab.Key, boolWord(*value))
	}
	return nil
}

func SettingsArgs(args []string) ([]string, bool) {
	if len(args) > 0 && args[0] == "settings" {
		return args[1:], true
	}
	return nil, false
}

// EffectiveExecutionMode resolves the effective approval mode from explicit
// execution_mode config or falls back to the permission_mode preset.
func EffectiveExecutionMode(cfg *config.LayeredConfig) approval.ExecutionMode {
	if cfg.ExecutionMode != "" {
		if mode, err := approval.ParseExecutionMode(cfg.ExecutionMode); err == nil {
			return mode
		}
		return approval.ModeInteractive
	}
	if cfg.PermissionMode == config.PermissionDangerFullAccess {
		return approval.ModeYolo
	}
	return approval.ModeInteractive
}
