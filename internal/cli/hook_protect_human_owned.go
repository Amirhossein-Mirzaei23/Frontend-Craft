package cli

import (
	"fmt"
	"io"

	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/shellscan"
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

	switch payload.ToolName {
	case "Write", "Edit", "MultiEdit":
		return protectHumanOwnedPath(input.FilePath, stdout, stderr)
	case "NotebookEdit":
		return protectHumanOwnedPath(input.NotebookPath, stdout, stderr)
	case "Bash":
		return protectHumanOwnedCommand(input.Command, stdout, stderr)
	}

	return 0
}

// protectHumanOwnedPath refuses an edit to a human-owned file.
func protectHumanOwnedPath(path string, stdout, stderr io.Writer) int {
	if path == "" || !humanOwned(path) {
		return 0
	}

	return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny,
		humanOwnedReason(path))
}

// protectHumanOwnedCommand refuses a command that writes a human-owned file.
//
// The file is the human's whichever way the write arrives: through the Edit
// tool or through the shell.
func protectHumanOwnedCommand(command string, stdout, stderr io.Writer) int {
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
			if !humanOwned(target) {
				continue
			}
			return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny,
				humanOwnedReason(target))
		}
	}

	return 0
}

// humanOwnedReason explains that a file belongs to the human.
func humanOwnedReason(path string) string {
	return fmt.Sprintf(
		"%s is human-owned. The agent may read it and follow it; it may not edit it.\n"+
			"The human owns:\n  %s\n"+
			"Ask the developer to change it. Nothing was written.",
		path, humanFragment(path))
}
