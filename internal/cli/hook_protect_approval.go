package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/gate"
	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/shellscan"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// protectedPaths are the files the agent may not write.
//
// The approval is the developer's. If the agent could write the approval
// file, the gate would be a suggestion (PLAN.md §6.3).
var protectedPaths = []string{
	".claude/fe/state",
	".claude/fe/snapshots",
	".claude/fe/backups",
	".claude/fe/config.json",
	".claude/settings.json",
	".claude/settings.local.json",
	".claude/fe/specs/ACTIVE",
}

// hookProtectApproval is the PreToolUse hook that protects the approval.
//
// It refuses four things:
//
//	frontend-craft approve     the agent approving its own spec
//	the state files            the agent writing the gate's own state
//	CRAFT_FRONTEND_HOOKS=off   the agent turning the hooks off
//	.claude/settings.json      the agent disabling the hooks
//
// A human runs the approval. The agent asks for one.
func hookProtectApproval(payload *hookproto.Payload, stdout, stderr io.Writer) int {
	if hooksDisabled() {
		return 0
	}

	input := payload.WriteInput()
	_, root := hookStore(payload)

	switch payload.ToolName {
	case "Write", "Edit", "MultiEdit":
		return protectApprovalPathAt(input.FilePath, root, stdout, stderr)
	case "NotebookEdit":
		return protectApprovalPathAt(input.NotebookPath, root, stdout, stderr)
	case "Bash":
		return protectApprovalCommandAt(input.Command, root, stdout, stderr)
	}

	return 0
}

// protectApprovalPath refuses a write to a protected file.
func protectApprovalPath(path string, stdout, stderr io.Writer) int {
	root := state.FindHostRoot(filepath.Dir(absPath(path)))
	if root == "" {
		root = filepath.Dir(absPath(path))
	}
	return protectApprovalPathAt(path, root, stdout, stderr)
}

func protectApprovalPathAt(path, root string, stdout, stderr io.Writer) int {
	if path == "" {
		return 0
	}

	rel, ok := gate.ResolvePath(root, path)
	if !ok {
		return 0
	}

	if !isProtected(rel) {
		return 0
	}

	reason := fmt.Sprintf(
		"%s belongs to the developer, not to the agent.\n"+
			"The approval is the developer's: the agent asks for one, it does not give one.\n"+
			"Nothing was written.",
		rel)
	if lexical, err := filepath.Rel(root, path); err == nil && filepath.ToSlash(lexical) != rel {
		reason += fmt.Sprintf("\nRequested path: %s", path)
	}

	return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny, reason)
}

// protectApprovalCommand refuses a command that would approve, or disable.
func protectApprovalCommand(command string, stdout, stderr io.Writer) int {
	return protectApprovalCommandAt(command, absPath("."), stdout, stderr)
}

func protectApprovalCommandAt(command, root string, stdout, stderr io.Writer) int {
	if command == "" {
		return 0
	}

	result := shellscan.Scan(command)

	// "frontend-craft approve" in any shape: the binary, the shim, a path.
	for _, cmd := range result.Commands {
		if cmd.Name != "frontend-craft" {
			continue
		}
		for _, human := range humanOnlyCommands {
			if !hasArgumentSequence(cmd.Args, human.sequence) {
				continue
			}
			return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny, human.message)
		}
	}

	// The kill switch.
	if turnsHooksOff(command) {
		return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny,
			"The hooks are the developer's to turn off, not the agent's.\n"+
				"CRAFT_FRONTEND_HOOKS=off would turn the gate off for everyone.\n"+
				"Nothing was run.")
	}

	// A write to a protected file.
	for _, cmd := range result.Commands {
		if cmd.Effect == shellscan.EffectReadOnly {
			continue
		}
		for _, target := range cmd.Targets {
			rel, ok := gate.ResolvePath(root, target)
			if !ok {
				continue
			}
			if !isProtected(rel) {
				continue
			}
			return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny,
				fmt.Sprintf("%s belongs to the developer, not to the agent.\n"+
					"The command was refused before it ran; nothing changed.", rel))
		}
	}

	return 0
}

// humanOnlyCommands are the commands only a human may run.
//
// The approval and the ruling on a finding are the developer's: an agent
// that approves its own spec, or closes its own finding, makes the gate
// theatre.
var humanOnlyCommands = []struct {
	sequence []string
	message  string
}{
	{
		sequence: []string{"approve"},
		message: "The approval is the developer's, not the agent's.\n" +
			"Run `frontend-craft approve` yourself, or ask the developer to.\n" +
			"Nothing was run.",
	},
	{
		sequence: []string{"review", "adjudicate"},
		message: "The ruling on a finding is the developer's, not the agent's.\n" +
			"Run `frontend-craft review adjudicate` yourself, or ask the developer to.\n" +
			"Nothing was run.",
	},
}

// hasArgumentSequence reports whether the arguments contain the sequence, in
// order and without anything in between.
func hasArgumentSequence(args, sequence []string) bool {
	if len(sequence) == 0 || len(args) < len(sequence) {
		return false
	}
	for index := 0; index+len(sequence) <= len(args); index++ {
		matched := true
		for offset, wanted := range sequence {
			if args[index+offset] != wanted {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// turnsHooksOff reports whether a command turns the hooks off.
//
// The kill switch is read from the environment of the hook, which the agent
// cannot change. The only way the agent could turn the hooks off is by
// putting the assignment in its own command, which is what this looks for.
func turnsHooksOff(command string) bool {
	lower := strings.ToLower(command)
	if !strings.Contains(lower, "craft_frontend_hooks") {
		return false
	}
	for _, value := range []string{"off", "0", "false", "no"} {
		if strings.Contains(lower, "craft_frontend_hooks="+value) {
			return true
		}
		if strings.Contains(lower, "craft_frontend_hooks = "+value) {
			return true
		}
	}
	return false
}

// isProtected reports whether a repository-relative path is protected.
//
// A path is protected when it is one of the protected files, when it is
// inside one of the protected directories, and when it holds one of them —
// "rm -rf .claude" takes the protected files with it.
func isProtected(rel string) bool {
	rel = filepath.ToSlash(rel)

	for _, protected := range protectedPaths {
		if rel == protected {
			return true
		}
		if strings.HasPrefix(rel, protected+"/") {
			return true
		}
		if strings.HasPrefix(protected, rel+"/") {
			return true
		}
	}
	return false
}

// protectedRelative turns a path into a repository-relative path.
//
// The second return value is false when the path cannot be resolved, which
// happens for a path outside any repository. The hook then allows: it cannot
// tell what the path is, and a hook that guesses is worse than no hook.
func protectedRelative(path string) (string, bool) {
	if path == "" {
		return "", false
	}
	absolute := path
	if !filepath.IsAbs(absolute) {
		var err error
		absolute, err = filepath.Abs(absolute)
		if err != nil {
			return "", false
		}
	}
	root := state.FindHostRoot(filepath.Dir(absolute))
	if root == "" {
		return "", false
	}
	return gate.ResolvePath(root, absolute)
}
