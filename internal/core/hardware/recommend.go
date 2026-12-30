package hardware

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
)

// Fit summarizes how well a model fits a machine profile.
type Fit struct {
	Score  int
	Badge  string
	Reason string
}

var paramSizeRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(\d+(?:\.\d+)?)b(?:$|[^a-z0-9])`)

// ParseParamBillions extracts a model's parameter count in billions (e.g. "9b" -> 9.0).
func ParseParamBillions(modelID string) float64 {
	m := paramSizeRe.FindStringSubmatch(modelID)
	if len(m) < 2 {
		return 0
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

func isFLMModel(provider, modelID string) bool {
	low := strings.ToLower(modelID)
	return strings.Contains(low, "-flm") || strings.Contains(low, "dflash") || strings.ToLower(provider) == "lemonade" && strings.Contains(low, "flm")
}

// EvaluateModelFit scores a model against the detected hardware profile.
func EvaluateModelFit(hw Profile, provider, modelID string) Fit {
	if !config.IsLocalProvider(provider) {
		return Fit{Score: 50, Badge: "✓ hosted", Reason: "runs remotely via hosted API"}
	}
	low := strings.ToLower(modelID)
	params := ParseParamBillions(modelID)

	if isFLMModel(provider, modelID) {
		if hw.HasAMDNPU {
			switch {
			case params > 0 && params <= 4.5:
				return Fit{Score: 100, Badge: "★ best · NPU fast", Reason: "FLM model runs fast on your AMD NPU with plenty of RAM headroom"}
			case params > 0 && params <= 9.5:
				return Fit{Score: 92, Badge: "★ best · NPU", Reason: "FLM model fits AMD NPU well for balanced quality and speed"}
			case params > 9.5:
				return Fit{Score: 76, Badge: "✓ good · NPU", Reason: "larger FLM model fits NPU/RAM but responds more slowly"}
			default:
				return Fit{Score: 90, Badge: "★ best · NPU", Reason: "FLM model is built for your AMD NPU"}
			}
		}
		return Fit{Score: 35, Badge: "~ tight", Reason: "FLM model targets AMD NPU hardware"}
	}

	if params == 0 {
		if strings.Contains(low, "flash") || strings.Contains(low, "mini") || strings.Contains(low, "small") {
			return Fit{Score: 72, Badge: "✓ good", Reason: "compact model family fits most laptops"}
		}
		return Fit{Score: 60, Badge: "✓ good", Reason: "parameter size unspecified; verify RAM headroom"}
	}

	// Estimate rough Q4 memory budget: ~0.75 GiB per billion params + 2 GiB KV/overhead.
	estGiB := params*0.75 + 2.0
	usableMem := hw.TotalRAMGiB
	if hw.HasNVIDIA && hw.VRAMGiB > 0 {
		if estGiB <= hw.VRAMGiB*0.85 {
			return Fit{Score: 95, Badge: "★ best · GPU", Reason: fmt.Sprintf("fits inside %.0f GiB VRAM (~%.1f GiB est.)", hw.VRAMGiB, estGiB)}
		}
	}
	if usableMem <= 0 {
		return Fit{Score: 60, Badge: "✓ good", Reason: fmt.Sprintf("~%.1f GiB est. RAM", estGiB)}
	}
	ratio := estGiB / usableMem
	switch {
	case ratio <= 0.35:
		return Fit{Score: 88, Badge: "★ best", Reason: fmt.Sprintf("comfortable fit (~%.1f GiB est. of %.0f GiB RAM)", estGiB, usableMem)}
	case ratio <= 0.55:
		return Fit{Score: 74, Badge: "✓ good", Reason: fmt.Sprintf("good fit (~%.1f GiB est. of %.0f GiB RAM)", estGiB, usableMem)}
	case ratio <= 0.80:
		return Fit{Score: 48, Badge: "~ tight", Reason: fmt.Sprintf("tight memory (~%.1f GiB est. of %.0f GiB RAM)", estGiB, usableMem)}
	default:
		return Fit{Score: 18, Badge: "! heavy", Reason: fmt.Sprintf("likely too large (~%.1f GiB est. for %.0f GiB RAM)", estGiB, usableMem)}
	}
}

// RankModelIDs returns a copy of ids stably sorted from best hardware fit to worst.
func RankModelIDs(hw Profile, provider string, ids []string) []string {
	out := append([]string(nil), ids...)
	sort.SliceStable(out, func(i, j int) bool {
		return EvaluateModelFit(hw, provider, out[i]).Score > EvaluateModelFit(hw, provider, out[j]).Score
	})
	return out
}

// TierGuidance gives a short, human-readable recommendation for the machine.
func TierGuidance(hw Profile, provider string) string {
	if !config.IsLocalProvider(provider) {
		return "Hosted provider selected — local hardware limits do not apply."
	}
	switch {
	case hw.HasAMDNPU:
		return "AMD NPU detected: prefer FLM/dflash 4B models for snappy chat and 8–9B FLM for tougher edits."
	case hw.HasNVIDIA && hw.VRAMGiB >= 16:
		return fmt.Sprintf("NVIDIA GPU (%.0f GiB VRAM): 14B–32B quantized models fit comfortably.", hw.VRAMGiB)
	case hw.HasNVIDIA:
		return "NVIDIA GPU detected: 7B–8B quantized models give the best speed/quality balance."
	case hw.TotalRAMGiB >= 32:
		return "32+ GiB RAM: 7B–14B quantized models run smoothly; 32B works if you accept slower tokens/sec."
	case hw.TotalRAMGiB >= 16:
		return "16–31 GiB RAM: 3B–8B quantized models leave comfortable room for context and apps."
	default:
		return "Limited RAM detected: prefer 1.5B–4B quantized models or a hosted provider."
	}
}
