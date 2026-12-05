package lens

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/stack"
)

// The path groups of a pack and the lenses a change in them earns.
//
// The map is the plan's routing table (PLAN.md §9), written out:
//
//	app/checkout/page.tsx  routes + payments
//	                       → spec, style, component, state, security, logic
//	app/globals.css        styles
//	                       → style, performance
//	components/ui/Button.tsx  components
//	                       → spec, style, component, accessibility
//	e2e/checkout.spec.ts   a test file
//	                       → spec
var GroupLenses = map[string][]Name{
	"components": {Spec, Style, Component, Accessibility},
	"routes":     {Spec, Style, Component, State},
	"hooks":      {Spec, Style, State},
	"state":      {Spec, Style, State},
	"styles":     {Style, Performance},
	"api":        {Spec, Style, Security, Logic},
	"auth":       {Spec, Style, Security},
	"payments":   {Spec, Style, Security, Logic},
}

// GroupNames returns the group names in a deterministic order.
func GroupNames() []string {
	names := make([]string, 0, len(GroupLenses))
	for name := range GroupLenses {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Status is how a path changed.
type Status string

// The four ways a path can have changed.
const (
	// Committed means the change is in a commit that is not the base.
	Committed Status = "committed"
	// Modified means the file changed in the working tree.
	Modified Status = "modified"
	// Deleted means the file was removed in the working tree.
	Deleted Status = "deleted"
	// Untracked means the file is not in git at all.
	Untracked Status = "untracked"
)

// PathChange is one changed path and the lenses it earns.
type PathChange struct {
	// Path is the path relative to the repository root, with forward slashes.
	Path string `json:"path"`
	// Status is how the path changed.
	Status Status `json:"status"`
	// PackID is the pack that owns the path.
	PackID string `json:"pack_id,omitempty"`
	// Groups are the pack path groups the path matched.
	Groups []string `json:"groups,omitempty"`
	// Lenses are the lenses the path earns, in the canonical order.
	Lenses []Name `json:"lenses,omitempty"`
}

// PackMatcher matches paths against one pack.
//
// The pack's globs are compiled once, because the floor is computed over
// every changed path and a pack holds dozens of patterns.
type PackMatcher struct {
	// Pack is the pack the matcher was built from.
	Pack stack.Pack

	groups   map[string]globSet
	order    []string
	tests    globSet
	e2e      globSet
	sources  map[string]bool
	problems []error
}

// NewPackMatcher compiles a pack for matching.
//
// A malformed pattern is collected as a problem instead of an error: a pack
// with one broken glob still routes the paths its other globs match, and the
// problem is reported with the floor.
func NewPackMatcher(pack stack.Pack) *PackMatcher {
	matcher := &PackMatcher{
		Pack:    pack,
		groups:  map[string]globSet{},
		sources: map[string]bool{},
	}

	groupNames := make([]string, 0, len(pack.Paths))
	for group := range pack.Paths {
		groupNames = append(groupNames, group)
	}
	sort.Strings(groupNames)

	for _, group := range groupNames {
		set, problems := compileGlobs(pack.Paths[group])
		matcher.groups[group] = set
		matcher.problems = append(matcher.problems, problems...)
	}
	matcher.order = groupNames

	var problems []error
	matcher.tests, problems = compileGlobs(pack.Tests.Globs)
	matcher.problems = append(matcher.problems, problems...)
	matcher.e2e, problems = compileGlobs(pack.Tests.E2EGlobs)
	matcher.problems = append(matcher.problems, problems...)

	for _, extension := range pack.SourceExtensions {
		matcher.sources[strings.ToLower(extension)] = true
	}

	return matcher
}

// Problems returns the malformed patterns the pack carried.
func (m *PackMatcher) Problems() []error { return m.problems }

// Route returns the lenses one path earns under the pack.
//
// The rules, in order:
//
//  1. a test file earns the spec lens and nothing else: the test has to
//     prove the criterion, and the implementation it covers is reviewed
//     under the lenses of the implementation's own paths
//  2. the path groups it matches, through the pack's paths map
//  3. a path that matched `routes` is a page and not a reusable component,
//     so the `components` group does not apply to it
//  4. a source file the pack does not classify earns spec and style, so a
//     changed file is never silently ignored
//
// The rules reproduce the plan's routing examples exactly: a checkout page
// earns spec, style, component, state, security and logic; a global
// stylesheet earns style and performance; a button earns spec, style,
// component and accessibility; an end-to-end test earns spec.
func (m *PackMatcher) Route(path string, status Status) PathChange {
	clean := filepath.ToSlash(path)
	change := PathChange{Path: clean, Status: status, PackID: m.Pack.ID}

	if m.isTest(clean) {
		change.Lenses = []Name{Spec}
		return change
	}

	matchedRoutes := m.groups["routes"].match(clean)

	var lenses []Name
	for _, group := range m.order {
		if group == "components" && matchedRoutes {
			continue
		}
		if !m.groups[group].match(clean) {
			continue
		}
		change.Groups = append(change.Groups, group)
		lenses = append(lenses, GroupLenses[group]...)
	}

	if len(change.Groups) == 0 && m.isSource(clean) {
		lenses = append(lenses, Spec, Style)
	}

	change.Lenses = Sort(lenses)
	return change
}

// isTest reports whether the path is a test file under the pack's rules.
func (m *PackMatcher) isTest(path string) bool {
	return m.tests.match(path) || m.e2e.match(path)
}

// isSource reports whether the path has one of the pack's source extensions.
func (m *PackMatcher) isSource(path string) bool {
	return m.sources[strings.ToLower(filepath.Ext(path))]
}
