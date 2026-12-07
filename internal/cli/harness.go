package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/amirtlbyn/frontend-craft/internal/version"
)

// A standalone doctor can inspect installation files, not a running host's subscriptions.
func harnessReport(root, harness string, out, stderr io.Writer) int {
	names := []string{harness}
	if harness == "all" {
		names = []string{"claude", "omp", "pi"}
	}
	reports := []map[string]any{}
	for _, name := range names {
		var entry string
		var events []string
		switch name {
		case "claude":
			entry = "hooks/hooks.json"
			events = []string{"PreToolUse", "PostToolUse", "PostToolUseFailure", "Stop"}
		case "pi", "omp":
			entry = "integrations/runtime/" + name + ".ts"
			events = []string{"tool_call", "tool_result", "agent_end", "session_shutdown"}
		default:
			fmt.Fprintln(stderr, "unknown harness:", name)
			return 2
		}
		path := filepath.Join(root, entry)
		mode := "advisory"
		binary := filepath.Join(root, "bin", "frontend-craft-"+runtime.GOOS+"-"+runtime.GOARCH)
		var pkg manifest
		data, _ := os.ReadFile(filepath.Join(root, "package.json"))
		_ = json.Unmarshal(data, &pkg)
		if info, err := os.Stat(binary); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			mode = "unavailable"
		} else if _, err := os.Stat(path); err != nil || hooksDisabled() || (name != "claude" && pkg.Version != version.Version) {
			mode = "degraded"
		}
		reports = append(reports, map[string]any{"harness": name, "entry_path": path, "loaded": "unknown", "binary_version": version.Version, "adapter_version": pkg.Version, "supported_events": events, "hooks_disabled": hooksDisabled(), "mode": mode})
	}
	if err := json.NewEncoder(out).Encode(reports); err != nil {
		return 1
	}
	return 0
}
