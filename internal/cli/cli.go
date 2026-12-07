// Package cli is the command surface of the frontend-craft binary.
//
// It is hand-rolled: the plan forbids third-party dependencies, because a hook
// binary that pulls a dependency tree is a hook binary that breaks on a user's
// Go version or a yanked module (PLAN.md §5). Everything here is stdlib.
//
// One binary, three faces: the hook entry point, the CLI, and the data source
// for the board mod. One build, one version, no drift (PLAN.md §4).
package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/version"
)

// Run dispatches one command line and returns the process exit code.
//
// The exit code is the contract the hooks rely on: 0 allows the tool call,
// 2 denies it. Anything non-zero from a hook means "stop".
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stdout)
		return 0
	}

	switch args[0] {
	case "doctor":
		return runDoctor(args[1:], stdout, stderr)
	case "spec":
		return runSpec(args[1:], stdout, stderr)
	case "stack":
		return runStack(args[1:], stdout, stderr)
	case "std":
		return runStd(args[1:], stdout, stderr)
	case "approve":
		return runApprove(args[1:], stdout, stderr)
	case "lens":
		return runLens(args[1:], stdout, stderr)
	case "review":
		return runReview(args[1:], stdout, stderr)
	case "ui-state":
		return runUIState(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "runtime":
		return runRuntimeCheck(args[1:], stdout, stderr)
	case "sync":
		return runSync(args[1:], stdout, stderr)
	case "version":
		fmt.Fprintln(stdout, version.String())
		return 0
	case "hook":
		return runHook(args[1:], stdout, stderr)
	case "help", "--help", "-h":
		usage(stdout)
		return 0
	}

	fmt.Fprintf(stderr, "frontend-craft: unknown command %q\n", args[0])
	usage(stderr)
	return 2
}

// runHook is the hook entry point.
//
// An unimplemented hook exits 0 with no output, which is allow: the hook
// protocol's allow decision is silence with exit 0 (PLAN.md §6.2). Failing
// open here matters more than being right — a hook that cannot parse its
// payload must not block a developer's edit.
func runHook(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "frontend-craft hook: missing hook name")
		return 2
	}

	if args[0] == "list" {
		names := hookproto.ImplementedNames()
		if len(names) == 0 {
			fmt.Fprintln(stdout, "(no hooks implemented yet)")
			return 0
		}
		for _, n := range names {
			fmt.Fprintln(stdout, n)
		}
		return 0
	}

	name := hookproto.Name(args[0])
	if !hookproto.Implemented(name) {
		return 0
	}

	hook, ok := hookImplementations[name]
	if !ok {
		return 0
	}

	// Every hook runs inside the fail-open wrapper: a hook that crashes, or
	// reads a payload it cannot parse, allows the tool call. The one
	// deliberate exception lives in the gate, and it is reached only after
	// the payload has been read.
	return hookproto.FailOpenStdin(stderr, os.Stdin, func(payload *hookproto.Payload) int {
		return hook(payload, stdout, stderr)
	})
}

// usage prints the command surface.
//
// It separates what exists from what is planned. A CLI that advertises
// commands it cannot run is the same lie as a check that reports "done" when it
// did not run (PLAN.md §7 goals: honest reporting).
func usage(w io.Writer) {
	fmt.Fprintln(w, "frontend-craft — spec-driven engineering workflow for frontend")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  frontend-craft <command> [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Implemented:")
	fmt.Fprintln(w, "  doctor [--json] [--root DIR]   Report the plugin's own wiring")
	fmt.Fprintln(w, "  spec new|status|trace           The spec, its state, and the trace")
	fmt.Fprintln(w, "  stack detect|checks|skills|paths|lens  Detect stacks and resolve pack data")
	fmt.Fprintln(w, "  std [section/name] [--cwd DIR] [--plugin-root DIR]  List or print effective standards")
	fmt.Fprintln(w, "  lens floor|list|show <name>      The lens floor of the diff, and the eight lenses")
	fmt.Fprintln(w, "  review record|status|adjudicate Record a review round, and rule on a finding")
	fmt.Fprintln(w, "  ui-state [--cwd DIR] [--root DIR] Print the board JSON model")
	fmt.Fprintln(w, "  check --label L -- <command>     Run and record a required, conditional, or deep check")
	fmt.Fprintln(w, "  runtime check                     Check one canonical host tool event (JSON stdin/stdout)")
	fmt.Fprintln(w, "  sync [--root DIR]                Regenerate Codex/Hermes mirrors and AGENTS.md")
	fmt.Fprintln(w, "  approve [--scenarios]           The developer's approval of the spec")
	fmt.Fprintln(w, "  hook <name>|list                The hook entry point")
	fmt.Fprintln(w, "  version                         The build identity")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Planned, not yet implemented (PLAN.md §13):")
	fmt.Fprintln(w, "  spec lenses|close")
	fmt.Fprintln(w, "  scenarios status|draft|add|set|remove")
	fmt.Fprintln(w, "  statusline")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Kill switch: CRAFT_FRONTEND_HOOKS=off disables the hooks. The human sets it.")
}

// pluginRoot resolves the plugin directory.
//
// Order matters: an explicit flag, then the environment the hooks run in, then
// the repository the developer is standing in, then the directory the binary
// was installed into. The walk-up exists so `go run ./cmd/frontend-craft
// doctor` from a clone reports on that clone.
//
// A candidate is only taken when it holds the plugin's own content, so a
// directory that merely has a `stacks` folder somewhere above it is not
// mistaken for the plugin.
func pluginRoot(flagRoot string) string {
	var candidates []string

	add := func(dir string) {
		if dir == "" {
			return
		}
		candidates = append(candidates, absPath(dir))
	}

	add(flagRoot)
	add(os.Getenv("CLAUDE_PLUGIN_ROOT"))

	if cwd, err := os.Getwd(); err == nil {
		add(findPluginRoot(cwd))
	}

	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		add(dir)
		add(filepath.Dir(dir))
		add(findPluginRoot(dir))
	}

	if cwd, err := os.Getwd(); err == nil {
		add(cwd)
	}

	for _, candidate := range candidates {
		if isPluginRoot(candidate) {
			return candidate
		}
	}

	if len(candidates) > 0 {
		return candidates[0]
	}
	return "."
}

// isPluginRoot reports whether a directory holds the plugin's content.
//
// The manifest is the marker. A directory with the packs and no manifest is
// a working copy of the plugin, and it counts too.
func isPluginRoot(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, ".claude-plugin", "plugin.json")); err == nil {
		return true
	}
	info, err := os.Stat(filepath.Join(dir, "stacks"))
	return err == nil && info.IsDir()
}

// findPluginRoot walks up from start looking for a plugin manifest.
func findPluginRoot(start string) string {
	dir := absPath(start)
	for {
		if _, err := os.Stat(filepath.Join(dir, ".claude-plugin", "plugin.json")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// absPath resolves a path to its absolute form, falling back to the input.
func absPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

// splitFlag pulls "--name value" and "--name=value" out of an argument list.
//
// A flag never swallows another flag: "--json --root=/tmp" must leave --root
// alone, or the first flag silently eats the second one's value.
func splitFlag(args []string, name string) (string, []string, bool) {
	rest := make([]string, 0, len(args))
	value := ""
	found := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == name:
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				value = args[i+1]
				i++
			}
			found = true
		case strings.HasPrefix(arg, name+"="):
			value = strings.TrimPrefix(arg, name+"=")
			found = true
		default:
			rest = append(rest, arg)
		}
	}
	return value, rest, found
}
