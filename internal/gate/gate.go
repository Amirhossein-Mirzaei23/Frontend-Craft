// Package gate computes whether the spec gate is shut, and decides what a
// write is allowed to do.
//
// The gate is the plugin's enforcement (PLAN.md §12). Two gates, in order:
//
//	spec gate      no source file is written until spec.md is approved
//	scenarios gate no test file is written until scenarios.md is approved
//
// The gates apply on the `task` and `project` routes. A `quick` request
// carries no rule, so it has no spec and no gate.
//
// The gate is shut when the approval is missing, and it shuts again when the
// approved file changes: the approval covered the bytes on disk, not the idea
// behind them.
package gate

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/spec"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// The routes. A route says how much ceremony the work needs.
const (
	RouteQuick   = "quick"
	RouteTask    = "task"
	RouteProject = "project"
)

// State is the computed gate state of a repository.
type State struct {
	// Route is the route of the active spec: quick, task or project.
	Route string `json:"route"`
	// HasSpec is true when the repository holds a spec, approved or not.
	// It is the difference between "nothing to enforce" and "a spec is
	// waiting for an approval".
	HasSpec bool `json:"has_spec"`
	// SpecApproved is true when spec.md is approved and unchanged.
	SpecApproved bool `json:"spec_approved"`
	// ScenariosApproved is true when scenarios.md is approved and the spec
	// it was written against is unchanged.
	ScenariosApproved bool `json:"scenarios_approved"`
}

// SourceShut reports whether source files are blocked.
//
// The route comes from the session, or from an approved spec. An unapproved
// spec's route is not trusted: the agent wrote that file, and a file the
// agent wrote must not be able to open the gate. So an unapproved spec means
// the strictest route.
func (s State) SourceShut() bool {
	return s.gated() && !s.SpecApproved
}

// TestShut reports whether test files are blocked.
func (s State) TestShut() bool {
	return s.gated() && !s.ScenariosApproved
}

// Shut reports whether either gate is shut.
//
// A command the scanner cannot read might write anything, so it is refused
// while either gate is shut.
func (s State) Shut() bool { return s.SourceShut() || s.TestShut() }

// gated reports whether the route carries gates at all.
//
// A quick request has no rule, so it has no spec and no gate. A repository
// with no spec at all is a quick repository until a spec says otherwise.
func (s State) gated() bool {
	if !s.HasSpec {
		return false
	}
	return s.Route != RouteQuick
}

// Compute reads the repository's state and returns the gate state.
//
// It never fails: a repository whose state cannot be read is a repository
// with no spec, which means no gate.
func Compute(store *state.Store) State {
	var out State

	session := store.ReadSession()
	out.Route = session.Route

	name := store.ActiveSpecName()
	if name == "" {
		// No pointer. A spec directory may still be there: removing the
		// pointer must not open the gate.
		if !hasSpecDirs(store) {
			return out
		}
		out.HasSpec = true
		out.Route = defaultRoute(out.Route)
		return out
	}

	out.HasSpec = true

	specState, _ := store.SpecStateOf(name)
	out.SpecApproved = specState == state.SpecApproved

	scenariosState, _ := store.ScenariosStateOf(name)
	out.ScenariosApproved = scenariosState == state.SpecApproved

	// The route of an approved spec is the developer's, because the
	// approval is bound to those bytes. The route of an unapproved spec is
	// the agent's, and it is not used.
	if out.Route == "" && out.SpecApproved {
		out.Route = specRoute(store, name)
	}

	out.Route = defaultRoute(out.Route)
	return out
}

// defaultRoute fills in the route when it is not known.
//
// The strictest route is the safe default: a gate that opens because the
// plugin could not read a file is a gate that does not exist.
func defaultRoute(route string) string {
	if route == "" {
		return RouteTask
	}
	return route
}

// specRoute reads the route out of an approved spec.md.
func specRoute(store *state.Store, name string) string {
	data, err := os.ReadFile(filepath.Join(store.SpecsDir(), name, "spec.md"))
	if err != nil {
		return ""
	}
	return strings.ToLower(spec.Parse(string(data)).Route)
}

// hasSpecDirs reports whether the repository holds any spec directory.
func hasSpecDirs(store *state.Store) bool {
	entries, err := os.ReadDir(store.SpecsDir())
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return true
		}
	}
	return false
}
