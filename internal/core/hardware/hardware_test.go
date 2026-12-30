package hardware

import (
	"strings"
	"testing"
)

func TestEvaluateAndRankAMDNPU(t *testing.T) {
	hw := Profile{
		OS:          "linux",
		Arch:        "amd64",
		CPUModel:    "AMD Ryzen AI 7 PRO 350",
		CPUCores:    16,
		TotalRAMGiB: 32,
		HasAMDNPU:   true,
		Tier:        "npu",
	}
	dflash := EvaluateModelFit(hw, "lemonade", "qwen3.5-dflash2-4b-FLM")
	if !strings.Contains(dflash.Badge, "NPU fast") || dflash.Score < 95 {
		t.Fatalf("dflash fit = %+v, want NPU fast top score", dflash)
	}
	huge := EvaluateModelFit(hw, "lemonade", "llama-70b-q4")
	if !strings.Contains(huge.Badge, "heavy") {
		t.Fatalf("70b fit = %+v, want heavy", huge)
	}

	ranked := RankModelIDs(hw, "lemonade", []string{"llama-70b-q4", "qwen3.5-9b-FLM", "qwen3.5-dflash2-4b-FLM"})
	if ranked[0] != "qwen3.5-dflash2-4b-FLM" || ranked[2] != "llama-70b-q4" {
		t.Fatalf("ranked = %v, want [dflash, 9b, 70b]", ranked)
	}
	if !strings.Contains(hw.Summary(), "AMD NPU") {
		t.Fatalf("Summary() = %q, want AMD NPU", hw.Summary())
	}
}

func TestEvaluateNVIDIAAndCPUOnly(t *testing.T) {
	nv := Profile{OS: "linux", Arch: "amd64", CPUCores: 12, TotalRAMGiB: 32, HasNVIDIA: true, GPUName: "RTX 4090", VRAMGiB: 24}
	if fit := EvaluateModelFit(nv, "ollama", "qwen2.5:14b"); !strings.Contains(fit.Badge, "GPU") {
		t.Fatalf("nvidia 14b fit = %+v, want GPU badge", fit)
	}

	cpu16 := Profile{OS: "linux", Arch: "amd64", CPUCores: 8, TotalRAMGiB: 16}
	if fit := EvaluateModelFit(cpu16, "ollama", "qwen2.5:3b"); !strings.Contains(fit.Badge, "best") {
		t.Fatalf("cpu16 3b fit = %+v, want best", fit)
	}
	if fit := EvaluateModelFit(cpu16, "ollama", "qwen2.5:32b"); !strings.Contains(fit.Badge, "heavy") {
		t.Fatalf("cpu16 32b fit = %+v, want heavy", fit)
	}

	hosted := EvaluateModelFit(cpu16, "openrouter", "anthropic/claude-sonnet-4")
	if hosted.Badge != "✓ hosted" {
		t.Fatalf("hosted fit = %+v, want hosted badge", hosted)
	}
	if got := ParseParamBillions("qwen3.5-dflash2-4b-FLM"); got != 4 {
		t.Fatalf("ParseParamBillions = %v, want 4", got)
	}
}
