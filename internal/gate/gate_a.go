package gate

import (
	"fmt"
	"strings"
	"time"

	"github.com/amirtlbyn/frontend-craft/internal/lens"
	"github.com/amirtlbyn/frontend-craft/internal/stack"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// The check groups Gate A requires (PLAN.md §12).
//
// The build is not in the list: it joins the required set only when the diff
// touches routes or server code.
var requiredGroups = []string{"tests", "types", "lint", "format"}

// RequiredCheck is one check Gate A requires, and where it comes from.
type RequiredCheck struct {
	// Group is the check group: tests, types, lint, format, build.
	Group string `json:"group"`
	// Command is the command the pack resolves for the group.
	Command string `json:"command"`
	// Reason says why the check is required.
	Reason string `json:"reason"`
	// Resolved is false when the pack could not resolve a command.
	Resolved bool `json:"resolved"`
	// Directory is the directory the check runs in.
	Directory string `json:"directory,omitempty"`
}

// GateAResult is the verdict of Gate A.
type GateAResult struct {
	// OK is true when the evidence supports the claim.
	OK bool `json:"ok"`
	// Reasons say what is missing, in the order a developer should fix it.
	Reasons []string `json:"reasons,omitempty"`
}

// RequiredChecks resolves the checks Gate A requires for a diff.
//
// The required set is the pack's own required groups, plus the build when the
// diff touches routes or server code: a route change is exactly where a
// build-only failure appears, and a component change is not.
func RequiredChecks(repoRoot string, repository stack.Repository, floor *lens.Floor) []RequiredCheck {
	var required []RequiredCheck

	directories := owningDirectories(repoRoot, repository, floor)
	if len(directories) == 0 {
		return nil
	}

	buildNeeded := touchesServerCode(floor)

	for _, detection := range directories {
		resolved := stack.ResolveChecks(repoRoot, detection)
		for _, check := range resolved {
			if !isRequiredGroup(check.Group, buildNeeded) {
				continue
			}
			required = append(required, RequiredCheck{
				Group:     check.Group,
				Command:   check.Command,
				Reason:    check.Reason,
				Resolved:  check.Resolved,
				Directory: detection.Relative,
			})
		}
	}

	return required
}

// isRequiredGroup reports whether a check group is required.
func isRequiredGroup(group string, buildNeeded bool) bool {
	for _, wanted := range requiredGroups {
		if group == wanted {
			return true
		}
	}
	return buildNeeded && group == "build"
}

// touchesServerCode reports whether the diff touches routes or server code.
func touchesServerCode(floor *lens.Floor) bool {
	if floor == nil {
		return false
	}
	for _, path := range floor.Paths {
		for _, group := range path.Groups {
			if group == "routes" || group == "api" {
				return true
			}
		}
	}
	return false
}

// owningDirectories returns the detected directories the diff touches.
func owningDirectories(repoRoot string, repository stack.Repository, floor *lens.Floor) []stack.DirectoryDetection {
	if floor == nil {
		return nil
	}

	seen := map[string]bool{}
	var detections []stack.DirectoryDetection

	for _, path := range floor.Paths {
		absolute := repoRoot + "/" + path.Path
		detection, ok := repository.OwnerDirectory(absolute)
		if !ok {
			continue
		}
		if seen[detection.Path] {
			continue
		}
		seen[detection.Path] = true
		detections = append(detections, detection)
	}

	return detections
}

// EvaluateGateA checks the recorded evidence against Gate A.
//
// The evidence is what ran, not what the agent said: the recorded checks, the
// criterion trace, and the time the code last changed. A check that ran
// before the last edit is not evidence of the current code.
func EvaluateGateA(session state.Session, specName string, trace state.TraceSnapshot, traceRecorded bool, required []RequiredCheck, changedAt time.Time) GateAResult {
	var result GateAResult

	// 1. The criterion trace.
	switch {
	case !traceRecorded:
		result.Reasons = append(result.Reasons,
			"the criterion trace is not recorded.\n"+
				"    Action: run `frontend-craft spec trace` — every criterion needs exactly one test,\n"+
				"    and the trace is what proves it.")
	case len(trace.Missing) > 0:
		result.Reasons = append(result.Reasons, fmt.Sprintf(
			"the criterion trace is not green: no test names %s.\n"+
				"    Action: write one test per criterion, naming its ID, then run\n"+
				"    `frontend-craft spec trace` again.",
			strings.Join(trace.Missing, ", ")))
	case specName != "" && trace.Spec != "" && trace.Spec != specName:
		result.Reasons = append(result.Reasons, fmt.Sprintf(
			"the recorded trace is for the spec %q, not the active spec %q.\n"+
				"    Action: run `frontend-craft spec trace` against the active spec.",
			trace.Spec, specName))
	case expired(trace.At, changedAt):
		result.Reasons = append(result.Reasons,
			"the criterion trace is stale: the code changed after it ran.\n"+
				"    Action: run `frontend-craft spec trace` again, after the last change.")
	}

	// 2. The required checks of the pack.
	for _, check := range required {
		if !check.Resolved {
			// The pack cannot resolve the command, so it cannot be run and
			// cannot be required. The reason is reported, not enforced.
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"the %s check could not be resolved for %s: %s\n"+
					"    Action: make the command resolvable, or record it by hand:\n"+
					"    `frontend-craft check --label %s -- <command>`",
				check.Group, check.Directory, check.Reason, check.Group))
			continue
		}

		record, found := findCheck(session.Checks, check)
		switch {
		case !found:
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"the %s check is not recorded.\n"+
					"    Action: run `%s` through the recorder:\n"+
					"    `frontend-craft check --label %s -- %s`",
				check.Group, check.Command, check.Group, check.Command))
		case record.ExitCode != 0:
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"the %s check failed (exit %d): %s\n"+
					"    Action: fix the failure and run it again:\n"+
					"    `frontend-craft check --label %s -- %s`",
				check.Group, record.ExitCode, record.Command, check.Group, check.Command))
		case expired(record.At, changedAt):
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"the %s check is stale: the code changed after it ran.\n"+
					"    Action: run it again against the current code:\n"+
					"    `frontend-craft check --label %s -- %s`",
				check.Group, check.Group, check.Command))
		}
	}

	// 3. The checkpoint command of the session.
	if session.CheckpointCommand != "" {
		record, found := findCheckpoint(session.Checks, session.CheckpointCommand)
		switch {
		case !found:
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"the checkpoint command is not recorded: %s\n"+
					"    Action: run it through the recorder:\n"+
					"    `frontend-craft check --label checkpoint -- %s`",
				session.CheckpointCommand, session.CheckpointCommand))
		case record.ExitCode != 0:
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"the checkpoint command failed (exit %d): %s\n"+
					"    Action: fix the failure and run it again.",
				record.ExitCode, record.Command))
		case expired(record.At, changedAt):
			result.Reasons = append(result.Reasons,
				"the checkpoint command is stale: the code changed after it ran.\n"+
					"    Action: run it again against the current code.")
		}
	}

	result.OK = len(result.Reasons) == 0
	return result
}

// findCheck returns the recorded check that answers a required check.
//
// A check answers when it carries the group's label, or when it is the same
// command. The label is what the recorder writes, and the command is what
// the pack resolves, so either one is enough.
func findCheck(checks []state.Check, required RequiredCheck) (state.Check, bool) {
	for _, check := range checks {
		if check.Label == required.Group {
			return check, true
		}
	}
	for _, check := range checks {
		if check.Command != "" && check.Command == required.Command {
			return check, true
		}
	}
	return state.Check{}, false
}

// findCheckpoint returns the recorded check that ran the checkpoint command.
func findCheckpoint(checks []state.Check, command string) (state.Check, bool) {
	for _, check := range checks {
		if check.Label == "checkpoint" {
			return check, true
		}
	}
	for _, check := range checks {
		if strings.Contains(check.Command, command) {
			return check, true
		}
	}
	return state.Check{}, false
}

// expired reports whether a recorded run happened before the last change.
//
// A recorded check expires when the code changes after it ran. Re-running
// the same code does not expire it.
func expired(at string, changedAt time.Time) bool {
	if changedAt.IsZero() || at == "" {
		return false
	}
	when, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return false
	}
	return when.Add(time.Second).Before(changedAt)
}
