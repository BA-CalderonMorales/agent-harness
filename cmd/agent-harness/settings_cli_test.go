package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
)

func TestSettingsCLI_ListSetResetAndEnvPin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGENT_HARNESS_CONFIG_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AH_LOOP_TRACK", "")
	t.Setenv("AGENT_HARNESS_LOOP_TRACK", "")
	cwd := t.TempDir()

	var out bytes.Buffer
	if err := runSettingsCLI(nil, cwd, &out); err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(out.String(), config.LabLoopTrack) || !strings.Contains(out.String(), "Provider & Connection") {
		t.Fatalf("expected core settings and labs in list:\n%s", out.String())
	}

	out.Reset()
	if err := runSettingsCLI([]string{"set", config.LabLoopTrack, "on"}, cwd, &out); err != nil {
		t.Fatalf("set on: %v", err)
	}
	if !strings.Contains(out.String(), "set loop_track on") {
		t.Fatalf("unexpected set output: %q", out.String())
	}

	out.Reset()
	if err := runSettingsCLI([]string{"list", "--labs"}, cwd, &out); err != nil {
		t.Fatalf("list --labs: %v", err)
	}
	if strings.Contains(out.String(), "Provider & Connection") {
		t.Fatalf("--labs should omit core sections:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "[on ]") || !strings.Contains(out.String(), "(settings)") {
		t.Fatalf("expected persisted lab state:\n%s", out.String())
	}

	out.Reset()
	if err := runSettingsCLI([]string{"reset", config.LabLoopTrack}, cwd, &out); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if !strings.Contains(out.String(), "reset loop_track") {
		t.Fatalf("unexpected reset output: %q", out.String())
	}

	t.Setenv("AH_LOOP_TRACK", "1")
	out.Reset()
	err := runSettingsCLI([]string{"set", config.LabLoopTrack, "off"}, cwd, &out)
	if err == nil || !strings.Contains(err.Error(), "AH_LOOP_TRACK") {
		t.Fatalf("expected env-pin refusal, got: %v", err)
	}
}

func TestSettingsCLI_CoreSettingsJSONAndHelp(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGENT_HARNESS_CONFIG_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	cwd := t.TempDir()

	var out bytes.Buffer
	if err := runSettingsCLI([]string{"--help"}, cwd, &out); err != nil {
		t.Fatalf("--help failed: %v", err)
	}
	if !strings.Contains(out.String(), "Usage: agent-harness settings") {
		t.Fatalf("unexpected help: %s", out.String())
	}

	out.Reset()
	if err := runSettingsCLI([]string{"set", "reasoning_effort", "high"}, cwd, &out); err != nil {
		t.Fatalf("set core: %v", err)
	}

	out.Reset()
	if err := runSettingsCLI([]string{"get", "reasoning_effort"}, cwd, &out); err != nil {
		t.Fatalf("get core: %v", err)
	}
	if strings.TrimSpace(out.String()) != "high" {
		t.Fatalf("got %q, want high", out.String())
	}

	out.Reset()
	if err := runSettingsCLI([]string{"list", "--json"}, cwd, &out); err != nil {
		t.Fatalf("list --json: %v", err)
	}
	var rows []cliSettingRow
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if len(rows) < len(config.Labs)+10 {
		t.Fatalf("expected core + lab rows, got %d", len(rows))
	}

	if err := runSettingsCLI([]string{"set", "temperature", "9.9"}, cwd, &out); err == nil {
		t.Fatal("expected out-of-range temperature to fail")
	}
	if err := runSettingsCLI([]string{"set", "model", ""}, cwd, &out); err == nil {
		t.Fatal("expected blank model to fail")
	}
	if err := runSettingsCLI([]string{"set", "temperature", "0.125"}, cwd, &out); err != nil {
		t.Fatalf("set temperature: %v", err)
	}
	out.Reset()
	if err := runSettingsCLI([]string{"get", "temperature"}, cwd, &out); err != nil {
		t.Fatalf("get temperature: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "0.125" {
		t.Fatalf("temperature lost precision: got %q, want 0.125", got)
	}
	if err := runSettingsCLI([]string{"set", "tagline", "help"}, cwd, &out); err != nil {
		t.Fatalf("set tagline help: %v", err)
	}
	out.Reset()
	if err := runSettingsCLI([]string{"get", "tagline"}, cwd, &out); err != nil {
		t.Fatalf("get tagline: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "help" {
		t.Fatalf("tagline value 'help' was not saved: got %q", got)
	}
	if err := runSettingsCLI([]string{"set", "permission_mode", "danger-full-access"}, cwd, &out); err != nil {
		t.Fatalf("set permission_mode danger-full-access: %v", err)
	}
	out.Reset()
	if err := runSettingsCLI([]string{"get", "execution_mode"}, cwd, &out); err != nil {
		t.Fatalf("get execution_mode: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "yolo" {
		t.Fatalf("effective execution_mode under danger-full-access: got %q, want yolo", got)
	}
	if err := runSettingsCLI([]string{"reset", "permission_mode"}, cwd, &out); err != nil {
		t.Fatalf("reset permission_mode: %v", err)
	}
	out.Reset()
	if err := runSettingsCLI([]string{"get", "perm_execute"}, cwd, &out); err != nil {
		t.Fatalf("get perm_execute after reset: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "off" {
		t.Fatalf("reset permission_mode left perm_execute=%q, want off", got)
	}
	if err := runSettingsCLI([]string{"set", "perm_execute", "on"}, cwd, &out); err != nil {
		t.Fatalf("set perm_execute: %v", err)
	}
	out.Reset()
	if err := runSettingsCLI([]string{"get", "perm_read"}, cwd, &out); err != nil {
		t.Fatalf("get perm_read after perm_execute: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "on" {
		t.Fatalf("setting perm_execute lost sibling perm_read: got %q, want on", got)
	}
	if err := runSettingsCLI([]string{"set", "permission_mode", "read-only"}, cwd, &out); err != nil {
		t.Fatalf("set permission_mode: %v", err)
	}
	out.Reset()
	if err := runSettingsCLI([]string{"get", "perm_write"}, cwd, &out); err != nil {
		t.Fatalf("get perm_write: %v", err)
	}
	if strings.TrimSpace(out.String()) != "off" {
		t.Fatalf("permission_mode read-only did not sync perm_write off: got %q", out.String())
	}
	if err := runSettingsCLI([]string{"set", "provider", "anthropic"}, cwd, &out); err != nil {
		t.Fatalf("set provider: %v", err)
	}
	out.Reset()
	if err := runSettingsCLI([]string{"get", "endpoint_url"}, cwd, &out); err != nil {
		t.Fatalf("get endpoint_url: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != config.DefaultEndpointForProvider("anthropic") {
		t.Fatalf("provider switch did not update endpoint_url: got %q", got)
	}
	if err := runSettingsCLI([]string{"reset", "reasoning_effort"}, cwd, &out); err != nil {
		t.Fatalf("reset core: %v", err)
	}
}
