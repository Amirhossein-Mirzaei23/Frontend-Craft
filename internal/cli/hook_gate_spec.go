package cli

import (
	"fmt"
	"io"

	"github.com/amirtlbyn/frontend-craft/internal/gate"
	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// hookGateSpec is the PreToolUse hook that enforces the spec gate.
//
// It answers for the tools that write: Write, Edit, MultiEdit, NotebookEdit
// and Bash. A file write is checked against the gate directly; a Bash write
// is classified first, because the command is not the file (PLAN.md §6.3).
//
// The gate is shut when the approval is missing. On the quick route there is
// no spec and no gate.
func hookGateSpec(payload *hookproto.Payload, stdout, stderr io.Writer) int {
	if hooksDisabled() {
		return 0
	}

	store, root := hookStore(payload)
	g := gate.Open(store, root)
	input := payload.WriteInput()

	switch payload.ToolName {
	case "Write", "Edit", "MultiEdit":
		return gateSpecWrite(g, input.FilePath, stdout, stderr)
	case "NotebookEdit":
		return gateSpecWrite(g, input.NotebookPath, stdout, stderr)
	case "Bash":
		return gateSpecBash(payload, g, store, root, stdout, stderr)
	}

	return 0
}

// gateSpecWrite decides whether a file may be written.
func gateSpecWrite(g *gate.Gate, path string, stdout, stderr io.Writer) int {
	if path == "" {
		return 0
	}

	decision := g.CheckWrite(path)
	if decision.Allowed() {
		return 0
	}
	return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny, decision.Reason)
}

// gateSpecBash decides whether a shell command may run.
//
// It also takes the snapshot the gate-bash-after hook diffs against, but
// only while the gate is shut: that is the only time a change matters.
func gateSpecBash(payload *hookproto.Payload, g *gate.Gate, store *state.Store, root string, stdout, stderr io.Writer) int {
	command := payload.WriteInput().Command
	if command == "" {
		return 0
	}

	if g.State.Shut() && payload.ToolUseID != "" {
		snapshot := repoSnapshot{
			ToolUseID: payload.ToolUseID,
			At:        state.Now(),
			Root:      root,
			GateShut:  true,
			Files:     scanRepository(root),
		}
		if err := writeSnapshot(store, snapshot); err != nil {
			hookError(stderr, err)
		}
	}

	decision := g.CheckBash(command)
	if decision.Allowed() {
		return 0
	}
	return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny, decision.Reason)
}

// hookGateBashAfter is the PostToolUse hook that catches a write the gate
// did not see.
//
// The gate refuses a command it knows writes. This hook catches the rest: it
// diffs the repository against the snapshot taken before the call, and
// reports a source or test file that changed while the gate was shut.
func hookGateBashAfter(payload *hookproto.Payload, stdout, stderr io.Writer) int {
	if hooksDisabled() {
		return 0
	}

	if payload.ToolUseID == "" {
		return 0
	}

	store, root := hookStore(payload)

	snapshot, ok := readSnapshot(store, payload.ToolUseID)
	if !ok {
		// No snapshot: nothing to compare against. The hook allows.
		return 0
	}
	if !snapshot.GateShut {
		// The gate was open during the call, so a change was the
		// developer's business.
		return 0
	}

	changed := diffSnapshots(snapshot.Files, scanRepository(root))
	governed := gateKindsOf(changed)
	if len(governed) == 0 {
		return 0
	}

	reason := fmt.Sprintf(
		"A file changed while the spec gate was shut: %s.\n"+
			"The gate is shut because the spec of this route is not approved, so no source or\n"+
			"test file may change until the developer approves it.\n"+
			"Restore recipe: git restore -- %s\n"+
			"Restore the file before the session stops.",
		formatPaths(governed), formatPaths(governed))

	_ = store.AddViolation(state.Violation{
		ToolUseID: payload.ToolUseID,
		Command:   payload.WriteInput().Command,
		Paths:     governed,
		At:        state.Now(),
	})

	return hookproto.WriteDecision(stdout, stderr, hookproto.EventPostToolUse, hookproto.Report, reason)
}
