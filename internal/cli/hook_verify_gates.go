package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/amirtlbyn/frontend-craft/internal/gate"
	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/lens"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// hookVerifyGates is the Stop hook that refuses an unverified end of session.
//
// The Stop event is the done claim: the agent is saying the work is finished.
// The hook reads the evidence — the recorded checks, the criterion trace and
// the review — and refuses the stop when the evidence does not support the
// claim (PLAN.md §12).
//
// It fails open on a payload it cannot read, and it fails closed on a gate
// that is simply not satisfied: a missing check is a missing check, not a
// malformed input.
func hookVerifyGates(payload *hookproto.Payload, stdout, stderr io.Writer) int {
	if hooksDisabled() {
		return 0
	}

	store, root := hookStore(payload)

	// A file that changed while the gate was shut must be restored before
	// the session may stop (PLAN.md, Phase 2).
	if reason := unrestoredViolations(store, root); reason != "" {
		return hookproto.WriteDecision(stdout, stderr, hookproto.EventStop, hookproto.Block, reason)
	}

	specName := store.ActiveSpecName()
	if specName == "" {
		// No spec: no gate, nothing to verify.
		return 0
	}

	gateState := gate.Compute(store)
	if gateState.Route == gate.RouteQuick {
		return 0
	}

	specState, _ := store.SpecStateOf(specName)
	if specState != state.SpecApproved {
		// The spec is not approved, so no work may legitimately have
		// happened. The gate did its job; the developer is in control.
		return 0
	}

	scenariosState, _ := store.ScenariosStateOf(specName)
	if scenariosState != state.SpecApproved {
		// The scenarios are not approved, so the agent may not write a test
		// yet, so the trace cannot be green. The work is not finishable, and
		// the session is waiting on the developer.
		return 0
	}

	lensInfo, err := computeLensContext(root)
	if err != nil {
		hookError(stderr, fmt.Errorf("the lens floor could not be computed: %w", err))
		return 0
	}
	floor := lensInfo.Floor

	session := store.ReadSession()
	trace, traceRecorded := store.ReadTrace()
	required := gate.RequiredChecks(root, lensInfo.Repository, floor)
	changedAt := newestChangeTime(root, floor.Paths)

	gateA := gate.EvaluateGateA(session, specName, trace, traceRecorded, required, changedAt)
	binding := currentReviewBinding(root, store, floor)
	gateB := gate.EvaluateGateB(floor, store.SessionReviews(session.SessionID), store.Spawns(), store.Findings(), session.SessionID, binding)

	if gateA.OK && gateB.OK {
		return 0
	}

	reason := gateReport(floor, gateA, gateB)
	return hookproto.WriteDecision(stdout, stderr, hookproto.EventStop, hookproto.Block, reason)
}

// gateReport renders the verdict for the developer.
//
// It says what is missing and what to do about it. A gate that refuses
// without a path forward is a gate people turn off.
func gateReport(floor *lens.Floor, gateA gate.GateAResult, gateB gate.GateBResult) string {
	var b strings.Builder

	b.WriteString("The session cannot end yet: the work is not verified.\n\n")

	if !gateA.OK {
		b.WriteString("Gate A — the spec is not verified\n")
		for _, reason := range gateA.Reasons {
			b.WriteString("  - " + reason + "\n")
		}
		b.WriteString("\n")
	}

	if !gateB.OK {
		b.WriteString("Gate B — the review is not green\n")
		b.WriteString(fmt.Sprintf("  lens floor: %s\n", strings.Join(floor.LensNames(), ", ")))
		for _, reason := range gateB.Reasons {
			b.WriteString("  - " + reason + "\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("Nothing was changed. Do what is listed, then stop again.\n")
	return b.String()
}

// unrestoredViolations reports the violations that were never restored.
//
// A violation is a file that changed while the spec gate was shut. The
// snapshot taken before the call holds the digests from before it, so the
// comparison says whether the file is back where it was.
func unrestoredViolations(store *state.Store, root string) string {
	violations := store.Violations()
	if len(violations) == 0 {
		return ""
	}

	var unrestored []string
	for _, violation := range violations {
		snapshot, ok := readSnapshot(store, violation.ToolUseID)
		if !ok {
			// No snapshot: nothing to compare against. The hook allows.
			continue
		}
		for _, path := range violation.Paths {
			before, existed := snapshot.Files[path]
			if !existed {
				unrestored = append(unrestored, path)
				continue
			}
			if state.FileDigest(filepath.Join(root, filepath.FromSlash(path))) != before {
				unrestored = append(unrestored, path)
			}
		}
	}

	if len(unrestored) == 0 {
		return ""
	}

	return fmt.Sprintf(
		"A file changed while the spec gate was shut, and it was not restored: %s.\n"+
			"The gate was shut, so the change was not allowed to happen.\n"+
			"Restore recipe: git restore -- %s\n"+
			"Restore the file before the session stops.",
		formatPaths(unrestored), formatPaths(unrestored))
}

// newestChangeTime is when the code last changed.
//
// The recorded checks expire against it: a check that ran before the last
// edit is not evidence of the current code.
func newestChangeTime(root string, paths []lens.PathChange) time.Time {
	var newest time.Time

	for _, path := range paths {
		absolute := filepath.Join(root, filepath.FromSlash(path.Path))
		info, err := os.Stat(absolute)
		if err != nil {
			// A deleted file: the directory's mtime moved with it.
			info, err = os.Stat(filepath.Dir(absolute))
			if err != nil {
				continue
			}
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}

	return newest
}
