package cli

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/gate"
	"github.com/amirtlbyn/frontend-craft/internal/stack"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// runCheck runs a command and records what it returned.
//
// The recorded exit code is the evidence Gate A reads. A check that is not
// recorded is a check that did not happen, however green the agent says it
// was.
func runCheck(args []string, stdout, stderr io.Writer) int {
	label, rest, _ := splitFlag(args, "--label")
	cwdFlag, rest, _ := splitFlag(rest, "--cwd")

	command := commandAfterSeparator(rest)
	if strings.TrimSpace(command) == "" {
		fmt.Fprintln(stderr, "frontend-craft check: a command is required")
		fmt.Fprintln(stderr, "  frontend-craft check --label tests -- npm test")
		return 2
	}

	root := stackRepositoryRoot(cwdFlag)
	if label == "" {
		label = deriveCheckLabel(root, command)
	}

	process := exec.Command("sh", "-c", command)
	process.Dir = root
	output, err := process.CombinedOutput()

	exitCode := 0
	if err != nil {
		var execError *exec.ExitError
		if errors.As(err, &execError) {
			exitCode = execError.ExitCode()
		} else {
			exitCode = 1
		}
	}

	store := state.New(root)
	if err := store.EnsureDirs(); err != nil {
		fmt.Fprintf(stderr, "frontend-craft check: %v\n", err)
		return 1
	}
	tier := gate.TierForGroup(label)
	if err := store.RecordCheckTier(command, exitCode, label, tier); err != nil {
		fmt.Fprintf(stderr, "frontend-craft check: %v\n", err)
		return 1
	}

	if len(output) > 0 {
		fmt.Fprint(stdout, string(output))
		if !strings.HasSuffix(string(output), "\n") {
			fmt.Fprintln(stdout)
		}
	}
	fmt.Fprintf(stdout, "check recorded: %s (label %s, tier %s, exit %d)\n", command, label, tier, exitCode)

	return exitCode
}

// commandAfterSeparator returns the command after a "--" separator.
//
// The separator is how the command is told apart from the plugin's own
// flags: without it, the whole argument list is the command.
func commandAfterSeparator(args []string) string {
	for index, arg := range args {
		if arg == "--" {
			return strings.Join(args[index+1:], " ")
		}
	}
	return strings.Join(args, " ")
}

// deriveCheckLabel guesses the label of a command from the detected pack.
//
// The label is what Gate A matches on, so a check the pack knows about gets
// the pack's own name for it.
func deriveCheckLabel(root, command string) string {
	pluginRootPath := pluginRoot("")
	packs, err := stack.LoadPacks(pluginRootPath)
	if err != nil {
		return "check"
	}
	repository, err := stack.DetectRepository(root, packs)
	if err != nil {
		return "check"
	}

	for _, detection := range repository.Directories {
		for _, check := range stack.ResolveChecks(root, detection) {
			if check.Resolved && check.Command == command {
				return check.Group
			}
		}
	}
	return "check"
}
