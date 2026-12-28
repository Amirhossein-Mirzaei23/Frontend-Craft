package cli

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/amirtlbyn/frontend-craft/internal/gate"
	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/shellscan"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// hookProtectHumanOwned is the PreToolUse hook that protects the rules the
// human owns.
//
// A standards file the team wrote is renamed ".human.md" (TASKS.md 5.12).
// The agent may read it and follow it; it may not edit it. The hook reports
// the fragment the human owns and leaves the decision with the developer.
func hookProtectHumanOwned(payload *hookproto.Payload, stdout, stderr io.Writer) int {
	if hooksDisabled() {
		return 0
	}

	input := payload.WriteInput()
	_, root := hookStore(payload)

	switch payload.ToolName {
	case "Write", "Edit", "MultiEdit":
		return protectHumanOwnedPathAt(input.FilePath, root, stdout, stderr)
	case "NotebookEdit":
		return protectHumanOwnedPathAt(input.NotebookPath, root, stdout, stderr)
	case "Bash":
		return protectHumanOwnedCommandAt(input.Command, root, stdout, stderr)
	}

	return 0
}

// protectHumanOwnedPath refuses an edit to a human-owned file.
func protectHumanOwnedPath(path string, stdout, stderr io.Writer) int {
	root := state.FindHostRoot(filepath.Dir(absPath(path)))
	if root == "" {
		root = filepath.Dir(absPath(path))
	}
	return protectHumanOwnedPathAt(path, root, stdout, stderr)
}

func protectHumanOwnedPathAt(path, root string, stdout, stderr io.Writer) int {
	rel, ok := gate.ResolvePath(root, path)
	if !ok || !humanOwned(rel) {
		return 0
	}

	return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny,
		humanOwnedReasonAt(rel, root))
}

// protectHumanOwnedCommand refuses a command that writes a human-owned file.
//
// The file is the human's whichever way the write arrives: through the Edit
// tool or through the shell.
func protectHumanOwnedCommand(command string, stdout, stderr io.Writer) int {
	root := state.FindHostRoot(absPath("."))
	if root == "" {
		root = absPath(".")
	}
	return protectHumanOwnedCommandAt(command, root, stdout, stderr)
}

func protectHumanOwnedCommandAt(command, root string, stdout, stderr io.Writer) int {
	if command == "" {
		return 0
	}

	result := shellscan.Scan(command)
	if result.Unparseable {
		return 0
	}

	for _, cmd := range result.Commands {
		if cmd.Effect == shellscan.EffectReadOnly {
			continue
		}
		for _, target := range cmd.Targets {
			rel, ok := gate.ResolvePath(root, target)
			if !ok || !humanOwned(rel) {
				continue
			}
			return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny,
				humanOwnedReasonAt(rel, root))
		}
	}

	return 0
}

// humanOwnedReason explains that a file belongs to the human.
func humanOwnedReason(path string) string {
	return humanOwnedReasonAt(path, "")
}

func humanOwnedReasonAt(path, root string) string {
	fragmentPath := path
	if root != "" {
		fragmentPath = filepath.Join(root, filepath.FromSlash(path))
	}
	return fmt.Sprintf(
		"%s is human-owned. The agent may read it and follow it; it may not edit it.\n"+
			"The human owns:\n  %s\n"+
			"Ask the developer to change it. Nothing was written.",
		path, humanFragment(fragmentPath))
}
