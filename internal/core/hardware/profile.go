package hardware

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Profile captures the host machine's compute and memory envelope using
// strictly read-only system probes.
type Profile struct {
	OS          string
	Arch        string
	CPUModel    string
	CPUCores    int
	TotalRAMGiB float64
	AvailRAMGiB float64
	HasAMDNPU   bool
	HasNVIDIA   bool
	HasAMDGPU   bool
	GPUName     string
	VRAMGiB     float64
	Tier        string
}

// Detect inspects the current machine without writing files or running subprocesses.
func Detect() Profile {
	p := Profile{
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
		CPUCores: runtime.NumCPU(),
	}
	if runtime.GOOS == "linux" {
		p.CPUModel = readCPUModel("/proc/cpuinfo")
		p.TotalRAMGiB, p.AvailRAMGiB = readMemInfo("/proc/meminfo")
		p.HasAMDNPU = detectAMDNPU(p.CPUModel, "/dev")
		p.HasNVIDIA, p.GPUName, p.VRAMGiB = detectNVIDIA("/proc/driver/nvidia/gpus")
		if !p.HasNVIDIA {
			p.HasAMDGPU = detectAMDGPU("/sys/class/drm")
			if p.HasAMDGPU && p.GPUName == "" {
				p.GPUName = "AMD GPU"
			}
		}
	}
	p.Tier = classifyTier(p)
	return p
}

// Summary returns a compact one-line description suitable for TUI badges.
func (p Profile) Summary() string {
	parts := []string{}
	if p.TotalRAMGiB > 0 {
		parts = append(parts, fmt.Sprintf("%.0f GiB RAM", p.TotalRAMGiB))
	}
	switch {
	case p.HasAMDNPU:
		parts = append(parts, "AMD NPU")
	case p.HasNVIDIA:
		if p.VRAMGiB > 0 {
			parts = append(parts, fmt.Sprintf("NVIDIA %.0f GiB", p.VRAMGiB))
		} else {
			parts = append(parts, "NVIDIA GPU")
		}
	case p.HasAMDGPU:
		parts = append(parts, "AMD GPU")
	default:
		parts = append(parts, fmt.Sprintf("%d-core CPU", p.CPUCores))
	}
	return strings.Join(parts, " · ")
}

// FullSummary returns a detailed single-line machine summary for diagnostics.
func (p Profile) FullSummary() string {
	head := p.OS + "/" + p.Arch
	if p.CPUModel != "" {
		head = fmt.Sprintf("%s (%d cores)", p.CPUModel, p.CPUCores)
	} else if p.CPUCores > 0 {
		head = fmt.Sprintf("%s (%d cores)", head, p.CPUCores)
	}
	mem := ""
	if p.TotalRAMGiB > 0 {
		if p.AvailRAMGiB > 0 {
			mem = fmt.Sprintf("%.1f GiB RAM (%.1f GiB avail)", p.TotalRAMGiB, p.AvailRAMGiB)
		} else {
			mem = fmt.Sprintf("%.1f GiB RAM", p.TotalRAMGiB)
		}
	}
	accel := "CPU-only"
	switch {
	case p.HasAMDNPU:
		accel = "AMD NPU (FLM/XDNA)"
	case p.HasNVIDIA:
		if p.GPUName != "" && p.VRAMGiB > 0 {
			accel = fmt.Sprintf("%s (%.1f GiB VRAM)", p.GPUName, p.VRAMGiB)
		} else if p.GPUName != "" {
			accel = p.GPUName
		} else {
			accel = "NVIDIA GPU"
		}
	case p.HasAMDGPU:
		accel = "AMD GPU"
	}
	parts := []string{head}
	if mem != "" {
		parts = append(parts, mem)
	}
	parts = append(parts, accel)
	return strings.Join(parts, " · ")
}

func classifyTier(p Profile) string {
	switch {
	case p.HasAMDNPU:
		return "npu"
	case p.HasNVIDIA && p.VRAMGiB >= 16:
		return "gpu-large"
	case p.HasNVIDIA:
		return "gpu"
	case p.TotalRAMGiB >= 32:
		return "cpu-large"
	case p.TotalRAMGiB >= 16:
		return "cpu-mid"
	default:
		return "cpu-small"
	}
}

func readCPUModel(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "model name") {
			if _, val, ok := strings.Cut(line, ":"); ok {
				return strings.TrimSpace(val)
			}
		}
	}
	return ""
}

func readMemInfo(path string) (totalGiB, availGiB float64) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			totalGiB = parseMemKiB(line) / (1024 * 1024)
		} else if strings.HasPrefix(line, "MemAvailable:") {
			availGiB = parseMemKiB(line) / (1024 * 1024)
		}
	}
	return totalGiB, availGiB
}

func parseMemKiB(line string) float64 {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0
	}
	v, err := strconv.ParseFloat(fields[1], 64)
	if err != nil {
		return 0
	}
	return v
}

func detectAMDNPU(cpuModel, devDir string) bool {
	if matches, err := filepath.Glob(filepath.Join(devDir, "accel", "accel*")); err == nil && len(matches) > 0 {
		if strings.Contains(strings.ToLower(cpuModel), "ryzen") || strings.Contains(strings.ToLower(cpuModel), "amd") {
			return true
		}
	}
	low := strings.ToLower(cpuModel)
	return strings.Contains(low, "ryzen ai")
}

func detectNVIDIA(gpusDir string) (has bool, name string, vramGiB float64) {
	entries, err := os.ReadDir(gpusDir)
	if err != nil || len(entries) == 0 {
		return false, "", 0
	}
	infoPath := filepath.Join(gpusDir, entries[0].Name(), "information")
	if data, err := os.ReadFile(infoPath); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "Model:") {
				name = strings.TrimSpace(strings.TrimPrefix(line, "Model:"))
			}
		}
	}
	return true, name, 0
}

func detectAMDGPU(drmDir string) bool {
	entries, err := os.ReadDir(drmDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "card") || strings.Contains(e.Name(), "-") {
			continue
		}
		v, err := os.ReadFile(filepath.Join(drmDir, e.Name(), "device", "vendor"))
		if err == nil && strings.TrimSpace(strings.ToLower(string(v))) == "0x1002" {
			return true
		}
	}
	return false
}
