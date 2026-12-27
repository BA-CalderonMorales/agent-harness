package config

import (
	"os"
	"strconv"
	"time"
)

func (ll *LayeredLoader) extractPermissionToggles(config *LayeredConfig, values map[string]interface{}) {
	applyBoolValue(values, "perm_read", &config.PermRead, &config.PermExplicit)
	applyBoolValue(values, "read", &config.PermRead, &config.PermExplicit)
	applyBoolValue(values, "perm_write", &config.PermWrite, &config.PermExplicit)
	applyBoolValue(values, "write", &config.PermWrite, &config.PermExplicit)
	applyBoolValue(values, "perm_delete", &config.PermDelete, &config.PermExplicit)
	applyBoolValue(values, "delete", &config.PermDelete, &config.PermExplicit)
	applyBoolValue(values, "perm_execute", &config.PermExecute, &config.PermExplicit)
	applyBoolValue(values, "execute", &config.PermExecute, &config.PermExplicit)
}

func (ll *LayeredLoader) applyEnvOverrides(config *LayeredConfig) {
	if val, name := firstEnvWithName("AH_PROVIDER", "AGENT_HARNESS_PROVIDER"); val != "" {
		applyEnvString(val, &config.Provider)
		config.ProviderPinned = true
		config.noteEnvOverride("provider", name)
	}
	if val, name := firstEnvWithName("AH_RUNTIME", "AGENT_HARNESS_RUNTIME"); val != "" {
		applyEnvString(val, &config.Runtime)
		config.RuntimePinned = true
		config.noteEnvOverride("runtime", name)
	}
	if val, name := firstEnvWithName("AH_MODEL", "AGENT_HARNESS_MODEL"); val != "" {
		applyEnvString(val, &config.Model)
		// The env pin outranks a resumed session's stored model, the
		// same way EndpointPinned outranks provider defaults.
		config.ModelPinned = true
		config.noteEnvOverride("model", name)
	}
	applyEnvString(firstEnv("AH_MODEL_PATH", "AGENT_HARNESS_MODEL_PATH"), &config.ModelPath)
	if endpoint, name := firstEnvWithName("AH_ENDPOINT_URL", "AGENT_HARNESS_ENDPOINT_URL"); endpoint != "" {
		applyEnvString(endpoint, &config.EndpointURL)
		// An env-pinned endpoint survives provider switches: runtime
		// provider mutations must not clobber an explicit endpoint with
		// the provider default, or the wizard's verified connection
		// would lie about what the app will actually use.
		config.EndpointPinned = true
		config.noteEnvOverride("endpoint_url", name)
	}
	applyEnvString(firstEnv("AH_API_KEY", "AGENT_HARNESS_API_KEY", "OPENROUTER_API_KEY", "NVIDIA_API_KEY"), &config.APIKey)
	if config.Provider == "omniroute" && firstEnv("AH_API_KEY", "AGENT_HARNESS_API_KEY") == "" {
		applyEnvString(firstEnv("OMNIROUTE_API_KEY", "OMNITROUTE_API_KEY"), &config.APIKey)
	}
	if raw, name := firstEnvWithName("AH_CONTEXT_LENGTH", "AGENT_HARNESS_CONTEXT_LENGTH"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			config.ContextLength = parsed
			config.noteEnvOverride("context_length", name)
		}
	}
	if raw, name := firstEnvWithName("AH_TEMPERATURE", "AGENT_HARNESS_TEMPERATURE"); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil {
			config.Temperature = parsed
			config.TemperatureSet = true
			config.noteEnvOverride("temperature", name)
		}
	}
	if raw, name := firstEnvWithName("AH_MAX_TOKENS", "AGENT_HARNESS_MAX_TOKENS"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			config.MaxTokens = parsed
			config.noteEnvOverride("max_tokens", name)
		}
	}
	applyEnvString(firstEnv("AH_WORKSPACE_PATH", "AGENT_HARNESS_WORKSPACE_PATH"), &config.WorkspacePath)
	applyEnvString(firstEnv("AH_LOCAL_SERVER_COMMAND", "AGENT_HARNESS_LOCAL_SERVER_COMMAND"), &config.ServerCommand)
	if val, name := firstEnvWithName("AH_PERSONA", "AGENT_HARNESS_PERSONA"); val != "" {
		applyEnvString(val, &config.Persona)
		config.noteEnvOverride("persona", name)
	}
	if val, name := firstEnvWithName("AH_SESSION_DIR", "AGENT_HARNESS_SESSION_DIR"); val != "" {
		applyEnvString(val, &config.SessionDir)
		config.noteEnvOverride("session_dir", name)
	}
	// Reduced motion can be pinned from the environment, which is how a
	// shared session, a screen reader, or a remote shell asks for a
	// still interface without editing settings.
	if v, name := firstEnvWithName("AH_REDUCED_MOTION", "AGENT_HARNESS_REDUCED_MOTION"); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			config.ReducedMotion = parsed
			config.noteEnvOverride("reduced_motion", name)
		}
	}
	// Labs flags (AH_LOOP_TRACK and the rest of the registry) pin for
	// the session; see labs.go.
	applyLabEnvOverrides(config)
	if v, name := firstEnvWithName("AH_PERMISSION_MODE", "AGENT_HARNESS_PERMISSION_MODE"); v != "" {
		if mode, err := ParsePermissionMode(v); err == nil {
			config.PermissionMode = mode
			config.noteEnvOverride("permission_mode", name)
		}
	}
	if v, name := firstEnvWithName("AH_EXECUTION_MODE", "AGENT_HARNESS_EXECUTION_MODE"); v != "" {
		applyEnvString(v, &config.ExecutionMode)
		config.noteEnvOverride("execution_mode", name)
	}
	for _, item := range []struct {
		key    string
		names  []string
		target *bool
	}{
		{"perm_read", []string{"AH_PERM_READ", "AGENT_HARNESS_PERM_READ"}, &config.PermRead},
		{"perm_write", []string{"AH_PERM_WRITE", "AGENT_HARNESS_PERM_WRITE"}, &config.PermWrite},
		{"perm_delete", []string{"AH_PERM_DELETE", "AGENT_HARNESS_PERM_DELETE"}, &config.PermDelete},
		{"perm_execute", []string{"AH_PERM_EXECUTE", "AGENT_HARNESS_PERM_EXECUTE"}, &config.PermExecute},
	} {
		if v, name := firstEnvWithName(item.names...); v != "" {
			if parsed, err := strconv.ParseBool(v); err == nil {
				*item.target = parsed
				config.PermExplicit = true
				config.noteEnvOverride(item.key, name)
			}
		}
	}
	// Timeouts: pinned by env so a provider switch must not recompute them.
	if v := firstEnv("AH_STREAM_IDLE_TIMEOUT", "AGENT_HARNESS_STREAM_IDLE_TIMEOUT"); v != "" {
		config.StreamIdleTimeout = parseEnvDuration(v)
	}
	if v := firstEnv("AH_HTTP_TIMEOUT", "AGENT_HARNESS_HTTP_TIMEOUT"); v != "" {
		config.HTTPTimeout = parseEnvDuration(v)
	}
	config.TimeoutPinned = config.StreamIdleTimeout > 0 || config.HTTPTimeout > 0
}

func firstEnvWithName(names ...string) (string, string) {
	for _, name := range names {
		if v := os.Getenv(name); v != "" {
			return v, name
		}
	}
	return "", ""
}

func firstEnv(names ...string) string {
	v, _ := firstEnvWithName(names...)
	return v
}

func envSet(names ...string) bool {
	return firstEnv(names...) != ""
}

func stringValue(values map[string]interface{}, key string) (string, bool) {
	v, ok := values[key].(string)
	return v, ok && v != ""
}

func mapValue(values map[string]interface{}, key string) (map[string]interface{}, bool) {
	v, ok := values[key].(map[string]interface{})
	return v, ok
}

func intValue(values map[string]interface{}, key string) (int, bool) {
	switch v := values[key].(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	case string:
		n, err := strconv.Atoi(v)
		return n, err == nil
	default:
		return 0, false
	}
}

func floatValue(values map[string]interface{}, key string) (float64, bool) {
	switch v := values[key].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case string:
		n, err := strconv.ParseFloat(v, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func boolValue(values map[string]interface{}, key string) (bool, bool) {
	switch v := values[key].(type) {
	case bool:
		return v, true
	case string:
		n, err := strconv.ParseBool(v)
		return n, err == nil
	default:
		return false, false
	}
}

func applyBoolValue(values map[string]interface{}, key string, target *bool, explicit *bool) {
	if v, ok := boolValue(values, key); ok {
		*target = v
		*explicit = true
	}
}

func applyEnvString(value string, target *string) {
	if value != "" {
		*target = value
	}
}

// parseEnvDuration accepts Go duration strings ("5m", "1h30m") and falls
// back to plain-integer seconds for shell-friendliness.
func parseEnvDuration(value string) time.Duration {
	if d, err := time.ParseDuration(value); err == nil && d > 0 {
		return d
	}
	if n, err := strconv.Atoi(value); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return 0
}

// EffectiveGranularPermissions resolves the effective granular switches from
// explicit config flags or the active permission_mode preset.
func EffectiveGranularPermissions(cfg *LayeredConfig) (read, write, del, exec bool) {
	if cfg.PermExplicit || cfg.PermRead || cfg.PermWrite || cfg.PermDelete || cfg.PermExecute {
		return cfg.PermRead, cfg.PermWrite, cfg.PermDelete, cfg.PermExecute
	}
	switch cfg.PermissionMode {
	case PermissionReadOnly:
		return true, false, false, false
	case PermissionWorkspaceWrite:
		return true, true, false, false
	case PermissionDangerFullAccess:
		return true, true, true, true
	}
	return false, false, false, false
}
