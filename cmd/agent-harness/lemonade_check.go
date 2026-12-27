package main

import (
	"context"
	"net"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Inspect this machine only when a local, explicitly requested test
// reports an FLM startup failure. Never run hardware probes while idle.
func localBackendHint(ctx context.Context, endpoint, detail string) string {
	if runtime.GOOS != "linux" || !strings.Contains(strings.ToLower(detail), "fastflowlm failed to start") {
		return ""
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Hostname() != "localhost" && !net.ParseIP(u.Hostname()).IsLoopback()) {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// xrt-smi can report a broken driver while exiting successfully.
	data, _ := exec.CommandContext(ctx, "/usr/bin/xrt-smi", "examine").CombinedOutput()
	return xrtHint(string(data))
}

func xrtHint(output string) string {
	if strings.Contains(output, "libxrt_driver_xdna") && strings.Contains(output, "undefined symbol") {
		return "The AMD XDNA plugin cannot link to XRT. Check xrt-smi examine and align the runtime and plugin versions before retrying."
	}
	return ""
}
