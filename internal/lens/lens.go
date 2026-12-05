// Package lens computes the lens floor of a diff.
//
// The lens floor is the set of review lenses a diff earns (PLAN.md §9). Each
// changed path is matched against the detected pack's paths map, and the
// lenses of the groups it matches are required. `Risk: high` adds `logic` and
// `security` unconditionally.
//
// The reviewer may go below the floor never, and may add a lens the diff
// earns. The floor is computed from the committed, the uncommitted and the
// untracked paths, because a file the agent wrote but never committed is
// exactly the file that gets forgotten.
//
// The package never fails on a missing repository, a malformed pack or an
// unavailable git: it reports the problem as an issue and carries on. A gate
// that locks a developer out of their editor because a tool is missing gets
// uninstalled.
package lens

import (
	"sort"
	"strings"
)

// Name is one review lens.
type Name string

// The eight lenses. The order of All is the order they are reported in, and
// it never changes: two runs over the same diff produce the same list.
const (
	// Spec: every criterion implemented and tested, nothing extra, non-goals
	// held.
	Spec Name = "spec"
	// Style: naming, the shape of a component's props, developer English, the
	// idiom of the stack.
	Style Name = "style"
	// Component: the props contract, controlled vs. uncontrolled, key
	// stability, composition, render cost.
	Component Name = "component"
	// Accessibility: roles and names, focus order, keyboard reachability,
	// contrast, form labels, live regions.
	Accessibility Name = "accessibility"
	// State: where state lives, derived vs. duplicated state, stale closures,
	// the server/client split, hydration-safe initialisation.
	State Name = "state"
	// Performance: re-render breadth, list virtualisation, bundle growth, lazy
	// boundaries, image sizing, layout shift.
	Performance Name = "performance"
	// Security: v-html and dangerouslySetInnerHTML, client-exposed secrets,
	// NEXT_PUBLIC_, open redirects, postMessage, unsafe URL construction, SSR
	// data leakage.
	Security Name = "security"
	// Logic: state transitions, form validation, money maths, error and empty
	// paths, race conditions in async UI.
	Logic Name = "logic"
)

// All is every lens, in the order they are reported.
var All = []Name{Spec, Style, Component, Accessibility, State, Performance, Security, Logic}

// Severity is how bad a finding may be.
type Severity string

// The four severities, from worst to least.
const (
	SeverityCritical Severity = "critical"
	SeverityHigh     Severity = "high"
	SeverityMedium   Severity = "medium"
	SeverityLow      Severity = "low"
)

// ceilings is the severity ceiling of each lens (PLAN.md §9).
//
// The ceiling is what a lens may report. A lens may not report a severity
// above its ceiling, so the `style` lens cannot call something critical and
// a `component` lens can.
var ceilings = map[Name]Severity{
	Spec:          SeverityHigh,
	Style:         SeverityMedium,
	Component:     SeverityCritical,
	Accessibility: SeverityCritical,
	State:         SeverityHigh,
	Performance:   SeverityHigh,
	Security:      SeverityCritical,
	Logic:         SeverityCritical,
}

// coverage is what each lens covers (PLAN.md §9). The text is the contract
// the lens file and the reviewer both work from.
var coverage = map[Name]string{
	Spec:          "Every criterion implemented and tested; nothing extra; non-goals held",
	Style:         "Naming, component props shape, developer English, idiom of the stack",
	Component:     "Props contract, controlled vs. uncontrolled, key stability, composition, render cost",
	Accessibility: "Roles and names, focus order, keyboard reachability, contrast, form labels, live regions",
	State:         "Where state lives, derived vs. duplicated state, stale closures, server/client state split, hydration-safe initialisation",
	Performance:   "Re-render breadth, list virtualisation, bundle growth, lazy boundaries, image sizing, layout shift",
	Security:      "v-html/dangerouslySetInnerHTML, client-exposed secrets, NEXT_PUBLIC_, open redirects, postMessage, unsafe URL construction, SSR data leakage",
	Logic:         "State transitions, form validation, money maths, error and empty paths, race conditions in async UI",
}

// Ceiling returns the severity ceiling of the lens.
func (n Name) Ceiling() Severity {
	if ceiling, ok := ceilings[n]; ok {
		return ceiling
	}
	return SeverityLow
}

// Covers returns the coverage definition of the lens.
func (n Name) Covers() string { return coverage[n] }

// Known reports whether the name is one of the eight lenses.
func Known(n Name) bool {
	_, ok := ceilings[n]
	return ok
}

// ParseName reads a lens name.
//
// The second return value is false for a name that is not a lens, so a
// malformed recording is reported rather than silently accepted.
func ParseName(text string) (Name, bool) {
	name := Name(strings.ToLower(strings.TrimSpace(text)))
	if Known(name) {
		return name, true
	}
	return "", false
}

// Sort returns the names in the canonical order, without duplicates.
//
// The order is fixed so a floor, a review round and a report all read the
// same way twice.
func Sort(names []Name) []Name {
	seen := map[Name]bool{}
	result := make([]Name, 0, len(names))
	for _, name := range names {
		if !Known(name) || seen[name] {
			continue
		}
		seen[name] = true
		result = append(result, name)
	}
	sort.Slice(result, func(i, j int) bool { return order(result[i]) < order(result[j]) })
	return result
}

// order is the position of a lens in All.
func order(name Name) int {
	for index, candidate := range All {
		if candidate == name {
			return index
		}
	}
	return len(All)
}

// Names returns the names as strings, in the canonical order.
func Names(names []Name) []string {
	result := make([]string, 0, len(names))
	for _, name := range names {
		result = append(result, string(name))
	}
	return result
}

// SeverityRank orders the severities, worst first.
func SeverityRank(s Severity) int {
	switch s {
	case SeverityCritical:
		return 0
	case SeverityHigh:
		return 1
	case SeverityMedium:
		return 2
	case SeverityLow:
		return 3
	}
	return 4
}
