package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/gate"
	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// hookFunc is the shape of a hook implementation.
//
// A hook reads the payload and writes the decision. The writers are passed
// in so a test can run a hook without touching the process's streams.
type hookFunc func(*hookproto.Payload, io.Writer, io.Writer) int

// The hooks this binary runs.
//
// The registry in hookproto says which hooks exist; this table says which
// ones the binary can actually answer for. Every hook here is registered at
// init, so the doctor cannot drift from the code: a hook that is implemented
// is a hook the doctor reports as implemented.
var hookImplementations = map[hookproto.Name]hookFunc{
	hookproto.GateSpec:          hookGateSpec,
	hookproto.ProtectApproval:   hookProtectApproval,
	hookproto.ProtectHumanOwned: hookProtectHumanOwned,
	hookproto.GateBashAfter:     hookGateBashAfter,
	hookproto.AgentGate:         hookAgentGate,
	hookproto.AgentGateComplete: hookAgentGateCompletion,
	hookproto.VerifyGates:       hookVerifyGates,
	hookproto.ComponentGate:     hookComponentGate,
	hookproto.A11yStatic:        hookA11yStatic,
}

func init() {
	for name := range hookImplementations {
		hookproto.MarkImplemented(name)
	}
}

// hooksDisabled reports whether the human turned the hooks off.
//
// The kill switch belongs to the human. The agent cannot set it — the
// approval hook refuses that — but the human can, and then the plugin stops
// enforcing anything and says so.
func hooksDisabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CRAFT_FRONTEND_HOOKS"))) {
	case "off", "0", "false", "no":
		return true
	}
	return false
}

// hookStore returns the state store and the root of the host repository the
// payload is about.
//
// The payload's working directory is the truth: the hook runs in the
// developer's project, not in the plugin.
func hookStore(payload *hookproto.Payload) (*state.Store, string) {
	cwd := payload.CWD
	if cwd == "" {
		if current, err := os.Getwd(); err == nil {
			cwd = current
		}
	}
	return hostStore(cwd)
}

// repoSnapshot is the state of the repository before a Bash call.
//
// It is what gate-bash-after diffs against, to notice a file that changed
// while the gate was shut.
type repoSnapshot struct {
	ToolUseID string            `json:"tool_use_id"`
	At        string            `json:"at"`
	Root      string            `json:"root"`
	GateShut  bool              `json:"gate_shut"`
	Files     map[string]string `json:"files"`
}

// snapshotSkipDirectories are the directories the snapshot does not walk.
//
// They hold build output and dependencies: thousands of files that change on
// every build and say nothing about the source the gate is about.
var snapshotSkipDirectories = map[string]bool{
	".git": true, "node_modules": true, "dist": true, "build": true,
	"out": true, ".next": true, ".nuxt": true, ".output": true,
	".svelte-kit": true, "coverage": true, "storybook-static": true,
	"vendor": true, "__pycache__": true, ".venv": true, "venv": true,
	"target": true, ".turbo": true, ".cache": true, ".idea": true,
	".vscode": true, "tmp": true,
}

// maxSnapshotFiles bounds the snapshot's size.
//
// A repository with more files than this is not one whose source the gate
// can reason about anyway.
const maxSnapshotFiles = 20000

// scanRepository returns the digest of every file in the repository.
//
// The paths are relative to the root and use forward slashes.
func scanRepository(root string) map[string]string {
	files := map[string]string{}

	filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		name := entry.Name()
		if entry.IsDir() {
			if path == root {
				return nil
			}
			if strings.HasPrefix(name, ".") && name != ".claude" {
				return filepath.SkipDir
			}
			if snapshotSkipDirectories[name] {
				return filepath.SkipDir
			}
			return nil
		}

		if len(files) >= maxSnapshotFiles {
			return filepath.SkipAll
		}

		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		files[filepath.ToSlash(rel)] = state.Digest(data)
		return nil
	})

	return files
}

// diffSnapshots returns the files that changed between two snapshots.
//
// The result names what was added, what was removed and what was rewritten.
func diffSnapshots(before, after map[string]string) []string {
	var changed []string

	for path, digest := range after {
		old, existed := before[path]
		if !existed {
			changed = append(changed, path)
			continue
		}
		if old != digest {
			changed = append(changed, path)
		}
	}

	for path := range before {
		if _, still := after[path]; !still {
			changed = append(changed, path)
		}
	}

	sort.Strings(changed)
	return changed
}

// writeSnapshot stores the pre-call snapshot of a tool call.
func writeSnapshot(store *state.Store, snapshot repoSnapshot) error {
	data, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	return store.WriteSnapshot(snapshot.ToolUseID, data)
}

// readSnapshot reads the pre-call snapshot of a tool call.
//
// A snapshot that cannot be read is not an error: there is nothing to
// compare, and the hook allows.
func readSnapshot(store *state.Store, toolUseID string) (repoSnapshot, bool) {
	var snapshot repoSnapshot

	data, err := store.ReadSnapshot(toolUseID)
	if err != nil {
		return snapshot, false
	}
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return snapshot, false
	}
	return snapshot, true
}

// humanOwned reports whether a path is a file the human owns.
//
// A standards file the team wrote is renamed ".human.md" (TASKS.md 5.12).
// The agent may read it and follow it; it may not edit it.
func humanOwned(path string) bool {
	return strings.HasSuffix(strings.ToLower(filepath.Base(path)), ".human.md")
}

// humanFragment describes what the human owns in a file.
//
// The fragment is the rule the file carries: its headings, or its first line
// when it has none. The deny message shows it so the developer can decide
// what to change.
func humanFragment(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return filepath.Base(path)
	}

	var headings []string
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			headings = append(headings, strings.TrimPrefix(trimmed, "## "))
		}
	}
	if len(headings) > 0 {
		return strings.Join(headings, " · ")
	}

	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if len(trimmed) > 120 {
			trimmed = trimmed[:120] + "…"
		}
		return trimmed
	}
	return filepath.Base(path)
}

// gateKindsOf returns the paths of the changed files that the gate governs.
//
// A build that writes dist/ is not a violation: the gate is about source
// and test files, not about artifacts.
func gateKindsOf(paths []string) []string {
	var governed []string
	for _, path := range paths {
		switch gate.ClassifyPath(path) {
		case gate.KindSource, gate.KindTest:
			governed = append(governed, path)
		}
	}
	return governed
}

// formatPaths renders a list of paths for a message.
func formatPaths(paths []string) string {
	return strings.Join(paths, ", ")
}

// hookError writes a hook's own failure to stderr.
//
// A hook that cannot do its job allows the tool call and says why. The one
// exception is the shell scanner, and it lives in the gate.
func hookError(stderr io.Writer, err error) {
	fmt.Fprintf(stderr, "frontend-craft: %v\n", err)
}
