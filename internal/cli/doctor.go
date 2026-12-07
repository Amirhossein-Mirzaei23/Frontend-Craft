package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/version"
)

// Status is the outcome of one check.
type Status string

// The five outcomes. The exit code depends on which of them appeared:
// FAIL sets the exit code to 1, the others never do.
const (
	StatusPass Status = "PASS" // the check ran and the thing is correct
	StatusFail Status = "FAIL" // the check ran and the thing is wrong
	StatusWarn Status = "WARN" // a problem that does not stop the workflow
	StatusSkip Status = "SKIP" // the check could not run, and that is acceptable
	StatusInfo Status = "INFO" // informational only
)

// Check is one line of the doctor report.
type Check struct {
	Group  string `json:"group"`
	Name   string `json:"name"`
	Status Status `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

// Report is the whole doctor run.
type Report struct {
	Root     string  `json:"root"`
	Version  string  `json:"version"`
	Checks   []Check `json:"checks"`
	Passed   int     `json:"passed"`
	Failed   int     `json:"failed"`
	Warned   int     `json:"warned"`
	Skipped  int     `json:"skipped"`
	ExitCode int     `json:"exit_code"`
}

// manifest is the part of .claude-plugin/plugin.json the doctor reads.
type manifest struct {
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Description string         `json:"description"`
	DisplayName string         `json:"displayName"`
	Hooks       string         `json:"hooks"`
	Types       string         `json:"types"`
	UserConfig  map[string]any `json:"userConfig"`
}

// marketplace is the part of .claude-plugin/marketplace.json the doctor reads.
type marketplace struct {
	Name  string `json:"name"`
	Owner struct {
		Name string `json:"name"`
	} `json:"owner"`
	Plugins []struct {
		Name        string          `json:"name"`
		Source      json.RawMessage `json:"source"`
		Description string          `json:"description"`
		Version     string          `json:"version"`
	} `json:"plugins"`
}

// hooksFile is the wiring in hooks/hooks.json.
type hooksFile struct {
	Hooks map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
			Timeout int    `json:"timeout"`
		} `json:"hooks"`
	} `json:"hooks"`
}

// supportedPlatforms are the four platforms the release builds. The shim
// resolves uname to one of them.
var supportedPlatforms = []string{
	"linux-amd64",
	"linux-arm64",
	"darwin-amd64",
	"darwin-arm64",
}

// runDoctor reports the plugin's own wiring.
//
// It answers one question: is this plugin configured well enough to trust what
// it says? The answer is a set of checks, each with a status and, when
// something is wrong, the fix.
//
// It reads. It never writes a file and never mutates git.
func runDoctor(args []string, stdout, stderr io.Writer) int {
	_, rest, wantJSON := splitFlag(args, "--json")
	rootFlag, _, _ := splitFlag(rest, "--root")
	root := pluginRoot(rootFlag)
	if harness, _, ok := splitFlag(args, "--harness"); ok {
		return harnessReport(root, harness, stdout, stderr)
	}
	report := Report{Root: root, Version: versionString()}

	report.Checks = append(report.Checks, checkManifest(root)...)
	report.Checks = append(report.Checks, checkMarketplace(root)...)
	report.Checks = append(report.Checks, checkBinaries(root)...)
	report.Checks = append(report.Checks, checkHooks(root)...)
	report.Checks = append(report.Checks, checkModule(root)...)
	report.Checks = append(report.Checks, checkGeneratedMirrors(root)...)

	for _, c := range report.Checks {
		switch c.Status {
		case StatusPass:
			report.Passed++
		case StatusFail:
			report.Failed++
		case StatusWarn:
			report.Warned++
		case StatusSkip:
			report.Skipped++
		}
	}
	if report.Failed > 0 {
		report.ExitCode = 1
	}

	if wantJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(stderr, "frontend-craft doctor: %v\n", err)
			return 1
		}
		return report.ExitCode
	}

	printReport(stdout, report)
	return report.ExitCode
}

// printReport renders the report for a human.
func printReport(w io.Writer, r Report) {
	fmt.Fprintf(w, "frontend-craft doctor\n")
	fmt.Fprintf(w, "  root: %s\n", r.Root)
	fmt.Fprintf(w, "  version: %s\n\n", r.Version)

	group := ""
	for _, c := range r.Checks {
		if c.Group != group {
			group = c.Group
			fmt.Fprintf(w, "%s\n", group)
		}
		fmt.Fprintf(w, "  %-4s  %-38s %s\n", c.Status, c.Name, c.Detail)
		if c.Fix != "" && c.Status == StatusFail {
			fmt.Fprintf(w, "        fix: %s\n", c.Fix)
		}
	}

	fmt.Fprintf(w, "\n%d passed, %d failed, %d warned, %d skipped\n",
		r.Passed, r.Failed, r.Warned, r.Skipped)
	if r.Failed > 0 {
		fmt.Fprintln(w, "The plugin is not wired correctly. Fix the FAIL lines above before trusting it.")
	}
}

// checkManifest reads .claude-plugin/plugin.json.
func checkManifest(root string) []Check {
	var checks []Check
	path := filepath.Join(root, ".claude-plugin", "plugin.json")

	data, err := os.ReadFile(path)
	if err != nil {
		return append(checks, Check{
			Group:  "manifest",
			Name:   "plugin.json is present",
			Status: StatusFail,
			Detail: "cannot read " + path,
			Fix:    "restore .claude-plugin/plugin.json",
		})
	}

	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return append(checks, Check{
			Group:  "manifest",
			Name:   "plugin.json parses",
			Status: StatusFail,
			Detail: err.Error(),
			Fix:    "fix the JSON syntax in .claude-plugin/plugin.json",
		})
	}

	checks = append(checks, Check{
		Group:  "manifest",
		Name:   "plugin.json parses",
		Status: StatusPass,
		Detail: m.Name + " " + m.Version,
	})

	if m.Name != "frontend-craft" {
		checks = append(checks, Check{
			Group:  "manifest",
			Name:   "manifest name",
			Status: StatusFail,
			Detail: "name is " + m.Name + ", want frontend-craft",
			Fix:    "set the manifest name to frontend-craft",
		})
	} else {
		checks = append(checks, Check{
			Group:  "manifest",
			Name:   "manifest name",
			Status: StatusPass,
			Detail: m.Name,
		})
	}

	if m.Version == "" {
		checks = append(checks, Check{
			Group:  "manifest",
			Name:   "manifest version",
			Status: StatusFail,
			Detail: "no version in the manifest",
			Fix:    "add a version to .claude-plugin/plugin.json",
		})
	} else {
		checks = append(checks, Check{
			Group:  "manifest",
			Name:   "manifest version",
			Status: StatusPass,
			Detail: m.Version,
		})
	}

	if m.Hooks != "" {
		checks = append(checks, Check{
			Group:  "manifest",
			Name:   "manifest points at the hook wiring",
			Status: StatusPass,
			Detail: m.Hooks,
		})
	} else {
		checks = append(checks, Check{
			Group:  "manifest",
			Name:   "manifest points at the hook wiring",
			Status: StatusWarn,
			Detail: "no hooks key in the manifest",
			Fix:    "add \"hooks\": \"./hooks/hooks.json\" to the manifest",
		})
	}

	return checks
}

// checkMarketplace reads .claude-plugin/marketplace.json.
func checkMarketplace(root string) []Check {
	var checks []Check
	path := filepath.Join(root, ".claude-plugin", "marketplace.json")

	data, err := os.ReadFile(path)
	if err != nil {
		return append(checks, Check{
			Group:  "marketplace",
			Name:   "marketplace.json is present",
			Status: StatusFail,
			Detail: "cannot read " + path,
			Fix:    "restore .claude-plugin/marketplace.json",
		})
	}

	var mk marketplace
	if err := json.Unmarshal(data, &mk); err != nil {
		return append(checks, Check{
			Group:  "marketplace",
			Name:   "marketplace.json parses",
			Status: StatusFail,
			Detail: err.Error(),
			Fix:    "fix the JSON syntax in .claude-plugin/marketplace.json",
		})
	}

	checks = append(checks, Check{
		Group:  "marketplace",
		Name:   "marketplace.json parses",
		Status: StatusPass,
		Detail: mk.Name,
	})

	if mk.Name == "" {
		checks = append(checks, Check{
			Group:  "marketplace",
			Name:   "marketplace has a name",
			Status: StatusFail,
			Detail: "no name",
			Fix:    "add a name to .claude-plugin/marketplace.json",
		})
	} else {
		checks = append(checks, Check{
			Group:  "marketplace",
			Name:   "marketplace has a name",
			Status: StatusPass,
			Detail: mk.Name,
		})
	}

	hasCraft, hasWorkflow, sourceOK := false, false, false
	for _, p := range mk.Plugins {
		switch p.Name {
		case "frontend-craft":
			hasCraft = true
			sourceOK = len(p.Source) > 0 && string(p.Source) != "null"
		case "craft-workflow":
			hasWorkflow = true
		}
	}

	if !hasCraft {
		checks = append(checks, Check{
			Group:  "marketplace",
			Name:   "frontend-craft is listed",
			Status: StatusFail,
			Detail: "no frontend-craft entry",
			Fix:    "add a frontend-craft entry to the plugins array",
		})
	} else if !sourceOK {
		checks = append(checks, Check{
			Group:  "marketplace",
			Name:   "frontend-craft is listed",
			Status: StatusFail,
			Detail: "the entry has no source",
			Fix:    "give the entry a source",
		})
	} else {
		checks = append(checks, Check{
			Group:  "marketplace",
			Name:   "frontend-craft is listed",
			Status: StatusPass,
			Detail: "with a source",
		})
	}

	if hasWorkflow {
		checks = append(checks, Check{
			Group:  "marketplace",
			Name:   "craft-workflow is listed beside it",
			Status: StatusPass,
			Detail: "the craft marketplace holds the family",
		})
	} else {
		checks = append(checks, Check{
			Group:  "marketplace",
			Name:   "craft-workflow is listed beside it",
			Status: StatusWarn,
			Detail: "craft-workflow is not in this marketplace",
			Fix:    "add a craft-workflow entry, or move the canonical craft marketplace into craft-workflow's repo",
		})
	}

	return checks
}

// checkBinaries reports the shim and the four committed platform binaries.
func checkBinaries(root string) []Check {
	var checks []Check

	shim := filepath.Join(root, "bin", "frontend-craft")
	if st, err := os.Stat(shim); err != nil {
		checks = append(checks, Check{
			Group:  "binaries",
			Name:   "shim bin/frontend-craft",
			Status: StatusFail,
			Detail: "missing",
			Fix:    "restore the shim; it resolves uname to the right binary",
		})
	} else if st.Mode()&0o111 == 0 {
		checks = append(checks, Check{
			Group:  "binaries",
			Name:   "shim bin/frontend-craft",
			Status: StatusFail,
			Detail: "not executable",
			Fix:    "chmod +x bin/frontend-craft",
		})
	} else {
		checks = append(checks, Check{
			Group:  "binaries",
			Name:   "shim bin/frontend-craft",
			Status: StatusPass,
			Detail: "executable",
		})
	}

	current := runtime.GOOS + "-" + runtime.GOARCH
	binDir := filepath.Join(root, "bin")

	for _, platform := range supportedPlatforms {
		name := "frontend-craft-" + platform
		path := filepath.Join(binDir, name)

		st, err := os.Stat(path)
		switch {
		case err != nil:
			if platform == current {
				checks = append(checks, Check{
					Group:  "binaries",
					Name:   "binary " + name,
					Status: StatusFail,
					Detail: "missing, and it is this platform",
					Fix:    "run `make binaries` to build and commit the platform binaries",
				})
			} else {
				checks = append(checks, Check{
					Group:  "binaries",
					Name:   "binary " + name,
					Status: StatusWarn,
					Detail: "missing",
				})
			}
		case st.Mode()&0o111 == 0:
			checks = append(checks, Check{
				Group:  "binaries",
				Name:   "binary " + name,
				Status: StatusFail,
				Detail: "not executable",
				Fix:    "chmod +x " + path,
			})
		default:
			status := StatusPass
			detail := fmt.Sprintf("%d bytes", st.Size())
			if platform == current {
				detail += ", this platform"
			}
			checks = append(checks, Check{
				Group:  "binaries",
				Name:   "binary " + name,
				Status: status,
				Detail: detail,
			})
		}
	}

	// The version of the committed binary must match the manifest: a stale
	// binary in bin/ is the failure mode the plan calls out in §15.2.
	currentPath := filepath.Join(binDir, "frontend-craft-"+current)
	if out, err := exec.Command(currentPath, "version").Output(); err == nil {
		got := strings.Fields(strings.TrimSpace(string(out)))
		gotVersion := ""
		if len(got) > 0 {
			gotVersion = got[0]
		}
		if want := manifestVersion(root); want != "" && gotVersion != want {
			checks = append(checks, Check{
				Group:  "binaries",
				Name:   "committed binary matches the manifest",
				Status: StatusFail,
				Detail: "binary says " + gotVersion + ", manifest says " + want,
				Fix:    "rebuild the binaries and commit them with the manifest version",
			})
		} else {
			checks = append(checks, Check{
				Group:  "binaries",
				Name:   "committed binary matches the manifest",
				Status: StatusPass,
				Detail: gotVersion,
			})
		}
	} else {
		checks = append(checks, Check{
			Group:  "binaries",
			Name:   "committed binary matches the manifest",
			Status: StatusSkip,
			Detail: "the binary for this platform does not run here",
		})
	}

	return checks
}

// checkHooks reads hooks/hooks.json and compares it with what the binary runs.
func checkHooks(root string) []Check {
	var checks []Check
	path := filepath.Join(root, "hooks", "hooks.json")

	data, err := os.ReadFile(path)
	if err != nil {
		return append(checks, Check{
			Group:  "hooks",
			Name:   "hooks.json is present",
			Status: StatusFail,
			Detail: "cannot read " + path,
			Fix:    "restore hooks/hooks.json",
		})
	}

	var hf hooksFile
	if err := json.Unmarshal(data, &hf); err != nil {
		return append(checks, Check{
			Group:  "hooks",
			Name:   "hooks.json parses",
			Status: StatusFail,
			Detail: err.Error(),
			Fix:    "fix the JSON syntax in hooks/hooks.json",
		})
	}

	checks = append(checks, Check{
		Group:  "hooks",
		Name:   "hooks.json parses",
		Status: StatusPass,
		Detail: fmt.Sprintf("%d events", len(hf.Hooks)),
	})

	wired := 0
	for event, matchers := range hf.Hooks {
		for _, matcher := range matchers {
			for _, h := range matcher.Hooks {
				wired++
				name, binary := parseHookCommand(h.Command)
				if binary == "" {
					checks = append(checks, Check{
						Group:  "hooks",
						Name:   event + " → " + h.Command,
						Status: StatusFail,
						Detail: "the command names no executable",
						Fix:    "point the hook at bin/frontend-craft",
					})
					continue
				}
				resolved := strings.ReplaceAll(binary, "${CLAUDE_PLUGIN_ROOT}", root)
				if st, err := os.Stat(resolved); err != nil || st.Mode()&0o111 == 0 {
					checks = append(checks, Check{
						Group:  "hooks",
						Name:   event + " → " + name,
						Status: StatusFail,
						Detail: "the command target is missing or not executable: " + resolved,
						Fix:    "make the hook command point at an executable in the plugin",
					})
					continue
				}
				if hookproto.Implemented(hookproto.Name(name)) {
					checks = append(checks, Check{
						Group:  "hooks",
						Name:   event + " → " + name,
						Status: StatusPass,
						Detail: "wired and implemented",
					})
				} else {
					checks = append(checks, Check{
						Group:  "hooks",
						Name:   event + " → " + name,
						Status: StatusSkip,
						Detail: "wired, but the binary does not implement this hook yet",
					})
				}
			}
		}
	}

	if wired == 0 {
		checks = append(checks, Check{
			Group:  "hooks",
			Name:   "hooks are wired",
			Status: StatusFail,
			Detail: "no hook entries",
			Fix:    "wire the hooks in hooks/hooks.json",
		})
	}

	return checks
}

// checkModule reports the Go module.
func checkModule(root string) []Check {
	path := filepath.Join(root, "go.mod")
	data, err := os.ReadFile(path)
	if err != nil {
		return []Check{{
			Group:  "module",
			Name:   "go.mod is present",
			Status: StatusFail,
			Detail: "cannot read " + path,
			Fix:    "restore go.mod",
		}}
	}

	module := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			module = strings.TrimSpace(strings.TrimPrefix(line, "module "))
			break
		}
	}

	return []Check{{
		Group:  "module",
		Name:   "go.mod is present",
		Status: StatusPass,
		Detail: module,
	}}
}

// parseHookCommand pulls the hook name and the executable out of a command
// line like `"${CLAUDE_PLUGIN_ROOT}"/bin/frontend-craft hook gate-spec`.
//
// The executable is written as a quoted prefix followed by an unquoted
// suffix, which is how a path with a variable in it is quoted in the shell.
// The quotes are stripped wherever they appear, because a path in a hook
// command never contains one.
func parseHookCommand(command string) (name string, binary string) {
	fields := strings.Fields(command)
	for i, f := range fields {
		if f == "hook" && i+1 < len(fields) {
			name = fields[i+1]
		}
	}
	if len(fields) > 0 {
		binary = strings.NewReplacer(`"`, "", `'`, "").Replace(fields[0])
	}
	return name, binary
}

// manifestVersion reads the version out of the manifest, or "".
func manifestVersion(root string) string {
	data, err := os.ReadFile(filepath.Join(root, ".claude-plugin", "plugin.json"))
	if err != nil {
		return ""
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return ""
	}
	return m.Version
}

// versionString is the build identity of the running binary.
func versionString() string { return version.String() }
