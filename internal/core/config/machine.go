package config

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// MachineHint is a snapshot, never a background poll. Free RAM alone cannot
// predict throughput, GPU offload or the size of a model's context cache.
func MachineHint() string {
	var ram uint64
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "MemAvailable:") {
				fmt.Sscanf(line, "MemAvailable: %d", &ram)
				break
			}
		}
	}
	_, err := exec.LookPath("ollama")
	return machineHint(ram, err == nil)
}

func machineHint(kib uint64, ollama bool) string {
	runtime := "Local inference"
	if ollama {
		runtime = "Ollama CLI found"
	}
	if kib == 0 {
		return runtime + " · Check free RAM before loading weights."
	}
	gib := float64(kib) / (1 << 20)
	suggestion := "Try a small quantized model."
	if gib < 4 {
		suggestion = "Free memory first or use hosted."
	}
	return fmt.Sprintf("%s · %.1f GiB available · %s", runtime, gib, suggestion)
}

func LocalStep(provider string) string {
	switch provider {
	case "ollama":
		return "If installed, run ollama serve and check ollama list."
	case "lemonade":
		return "Check lemonade status, then reconnect to select a model."
	case "local":
		return "Using Lemonade or Ollama? Press p on Home. For a custom server, check AH_ENDPOINT_URL."
	default:
		return "Start the local runtime and check AH_ENDPOINT_URL."
	}
}

// ModelHint describes single-machine observations documented in evals/npu.md.
// Unknown models deliberately receive no inferred capabilities.
func ModelHint(provider, id string) string {
	if provider != "lemonade" {
		return ""
	}
	switch id {
	case "qwen3.5-dflash2-4b-FLM":
		return "Quick chat and short edits · 3.9 GB"
	case "qwen3.5-4b-FLM":
		return "Everyday chat · 3.2 GB"
	case "qwen3.5-2b-FLM":
		return "Lightweight drafts · verify answers · 1.9 GB"
	case "ornith1.5-9b-FLM":
		return "Coding with tools · 7.6 GB"
	case "qwen3.5-9b-FLM":
		return "Short explanations · 7.6 GB"
	case "gemma4-it-12b-FLM":
		return "Explanations · slower replies · 8.7 GB"
	}
	return ""
}
