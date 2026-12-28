// Package hookproto is the contract between Claude Code and this binary.
//
// A hook is invoked as a subprocess: Claude Code writes a JSON payload to stdin
// and reads stdout, stderr and the exit code. The three-channel decision table
// is in PLAN.md §6.2; it is copied from craft-workflow because it is Claude
// Code's contract, not ours.
//
// Phase 0 ships the registry only, so the doctor can say which hooks are wired
// and which of those the binary can actually run. The protocol itself lands in
// Phase 2.
package hookproto

// Name identifies one hook.
type Name string

// The ten hooks the plugin wires. See PLAN.md §6.3 for the seven base hooks
// and §9.2 for the two frontend-specific ones.
const (
	GateSpec          Name = "gate-spec"
	GateBashAfter     Name = "gate-bash-after"
	ProtectApproval   Name = "protect-approval"
	ProtectHumanOwned Name = "protect-human-owned"
	AgentGate         Name = "agent-gate"
	AgentGateComplete Name = "agent-gate-completion"
	VerifyGates       Name = "verify-gates"
	SessionContext    Name = "session-context"
	ComponentGate     Name = "component-gate"
	A11yStatic        Name = "a11y-static"
)

// All is every hook the plugin wires, in the order the wiring lists them.
var All = []Name{
	GateSpec,
	ProtectApproval,
	ProtectHumanOwned,
	GateBashAfter,
	AgentGate,
	AgentGateComplete,
	VerifyGates,
	SessionContext,
	ComponentGate,
	A11yStatic,
}

// implemented records the hooks this binary can actually run. A hook that is
// wired but not implemented is reported by the doctor as SKIP, not as a
// failure: the wiring is correct, the implementation is a later phase.
var implemented = map[Name]bool{}

// Implemented reports whether the binary can run the named hook.
func Implemented(n Name) bool { return implemented[n] }

// ImplementedNames lists the implemented hooks in wiring order.
func ImplementedNames() []Name {
	names := make([]Name, 0, len(implemented))
	for _, n := range All {
		if implemented[n] {
			names = append(names, n)
		}
	}
	return names
}

// MarkImplemented registers a hook as runnable. Each hook calls it from its
// own init, so the registry cannot drift from the code: a hook that exists is
// a hook the binary runs.
func MarkImplemented(n Name) { implemented[n] = true }
