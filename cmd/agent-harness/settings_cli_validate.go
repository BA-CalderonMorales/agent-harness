package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/persona"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/approval"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
)

func canonicalSettingKey(key string) string {
	if key == "permissions" {
		return "permission_mode"
	}
	return key
}

func isCoreSettingKey(key string) bool {
	switch key {
	case "provider", "endpoint_url", "runtime", "model", "persona",
		"context_length", "max_tokens", "temperature", "reasoning_effort",
		"permission_mode", "execution_mode", "perm_read", "perm_write",
		"perm_delete", "perm_execute", "session_dir", "tagline", "theme",
		"reduced_motion":
		return true
	}
	return false
}

func validateCoreSetting(key, raw string) (interface{}, error) {
	switch key {
	case "provider":
		valid := []string{"local", "openai", "anthropic", "openrouter", "ollama", "flm", "lemonade", "fireworks", "nvidia", "omniroute"}
		if !slices.Contains(valid, raw) {
			return nil, fmt.Errorf("unknown provider %q; valid: %s", raw, strings.Join(valid, ", "))
		}
		return raw, nil
	case "endpoint_url", "model", "session_dir":
		if strings.TrimSpace(raw) == "" {
			return nil, fmt.Errorf("%s cannot be empty; use `agent-harness settings reset %s` to clear it", key, key)
		}
		return raw, nil
	case "runtime", "tagline":
		return raw, nil
	case "persona":
		p, err := persona.Parse(raw)
		if err != nil {
			return nil, err
		}
		return p.String(), nil
	case "context_length", "max_tokens":
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("%s must be a positive integer", key)
		}
		return n, nil
	case "temperature":
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil || f < 0 || f > 2 {
			return nil, fmt.Errorf("temperature must be between 0.0 and 2.0")
		}
		return f, nil
	case "reasoning_effort":
		if !slices.Contains(config.EffortLevels, raw) {
			return nil, fmt.Errorf("reasoning_effort must be one of: %s", strings.Join(config.EffortLevels, ", "))
		}
		return raw, nil
	case "permission_mode":
		m, err := config.ParsePermissionMode(raw)
		if err != nil {
			return nil, err
		}
		return m.String(), nil
	case "execution_mode":
		m, err := approval.ParseExecutionMode(raw)
		if err != nil {
			return nil, err
		}
		return m.String(), nil
	case "theme":
		if raw == "default" {
			return "default", nil
		}
		theme, ok := tui.LookupTheme(raw)
		if !ok {
			return nil, fmt.Errorf("unknown theme %q; valid: %s", raw, strings.Join(tui.ThemeNames(), ", "))
		}
		return theme.Name, nil
	case "perm_read", "perm_write", "perm_delete", "perm_execute", "reduced_motion":
		on, ok := parseSwitch(raw)
		if !ok {
			return nil, fmt.Errorf("expected on or off for %s", key)
		}
		return on, nil
	default:
		return nil, fmt.Errorf("unknown setting %q; run `agent-harness settings list`", key)
	}
}

func boolWord(v bool) string {
	if v {
		return "on"
	}
	return "off"
}

func parseSwitch(raw string) (bool, bool) {
	switch strings.ToLower(raw) {
	case "on", "1", "true":
		return true, true
	case "off", "0", "false":
		return false, true
	default:
		return false, false
	}
}
