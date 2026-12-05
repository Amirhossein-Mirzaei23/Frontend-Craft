package lens

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/stack"
)

// RiskHigh is the risk that adds the logic and security lenses whatever the
// diff touches.
const RiskHigh = "high"

// Options are the inputs of a floor computation.
type Options struct {
	// RepoRoot is the root of the repository under review.
	RepoRoot string
	// Packs are the loaded stack packs.
	Packs []stack.Pack
	// Repository is the detection result: who owns which directory.
	Repository stack.Repository
	// Risk is the risk of the active spec: "low" or "high".
	Risk string
	// Base is the commit the diff is measured against. Empty means "work it
	// out from the repository".
	Base string
	// Runner runs git. Empty means git in RepoRoot.
	Runner GitRunner
	// Exclude are extra path prefixes to leave out of the floor.
	Exclude []string
}

// Floor is the computed lens floor of a diff.
type Floor struct {
	// Lenses are the lenses the diff earns, in the canonical order.
	Lenses []Name `json:"lenses"`
	// Paths are the changed paths and the lenses each of them earns.
	Paths []PathChange `json:"paths"`
	// Risk is the risk the floor was computed at.
	Risk string `json:"risk"`
	// HighRisk is true when the spec carries `Risk: high`.
	HighRisk bool `json:"high_risk"`
	// Base is the commit the diff was measured against.
	Base string `json:"base,omitempty"`
	// Issues are the problems that did not stop the computation.
	Issues []string `json:"issues,omitempty"`
	// PackID is the pack the diff was routed through.
	PackID string `json:"pack_id,omitempty"`
}

// Covers reports whether the lenses that ran cover the floor.
//
// The reviewer cannot go below the floor. It may add a lens the diff earns,
// and a lens that is not in the floor is not a failure.
func (f *Floor) Covers(lenses []Name) bool {
	return len(f.Missing(lenses)) == 0
}

// Missing returns the floor lenses the given lenses do not cover.
func (f *Floor) Missing(lenses []Name) []Name {
	have := map[Name]bool{}
	for _, name := range lenses {
		have[name] = true
	}
	var missing []Name
	for _, name := range f.Lenses {
		if !have[name] {
			missing = append(missing, name)
		}
	}
	return missing
}

// LensNames returns the floor lenses as strings.
func (f *Floor) LensNames() []string { return Names(f.Lenses) }

// noiseDirectories are the directories that are never part of a diff under
// review: build output and dependencies.
var noiseDirectories = []string{
	"node_modules/", "dist/", "build/", "out/", "coverage/", "storybook-static/",
	".next/", ".nuxt/", ".output/", ".svelte-kit/", ".turbo/", ".cache/",
}

// Compute computes the lens floor of a repository.
//
// It never fails on a missing repository, a broken pack or an unavailable
// git: the problem becomes an issue, and the floor is computed from what
// could be read.
func Compute(opts Options) (*Floor, error) {
	floor := &Floor{Risk: strings.ToLower(strings.TrimSpace(opts.Risk))}
	floor.HighRisk = floor.Risk == RiskHigh

	runner := opts.Runner
	if runner == nil {
		runner = ExecGit{Root: opts.RepoRoot}
	}

	base, issues := ResolveBase(runner, opts.Base)
	floor.Base = base
	floor.Issues = append(floor.Issues, issues...)

	changes, changeIssues, err := CollectChanges(runner, base)
	floor.Issues = append(floor.Issues, changeIssues...)
	if err != nil {
		floor.Issues = append(floor.Issues, err.Error())
	}

	matchers := map[string]*PackMatcher{}
	for _, pack := range opts.Packs {
		matcher := NewPackMatcher(pack)
		for _, problem := range matcher.Problems() {
			floor.Issues = append(floor.Issues, pack.ID+": "+problem.Error())
		}
		matchers[pack.ID] = matcher
	}

	var lenses []Name
	seen := map[string]bool{}

	for _, change := range changes {
		if excluded(change.Path, opts.Exclude) {
			continue
		}

		pack, relative, ok := ownerPack(opts, change.Path)
		if !ok {
			// No pack owns the path: it is listed, but it earns nothing.
			floor.Paths = append(floor.Paths, change)
			continue
		}
		if floor.PackID == "" {
			floor.PackID = pack.ID
		}
		if excludedByPack(change.Path, pack) {
			continue
		}

		matcher, ok := matchers[pack.ID]
		if !ok {
			matcher = NewPackMatcher(pack)
			matchers[pack.ID] = matcher
		}

		routed := matcher.Route(relative, change.Status)
		routed.Path = change.Path
		floor.Paths = append(floor.Paths, routed)

		for _, name := range routed.Lenses {
			if seen[string(name)] {
				continue
			}
			seen[string(name)] = true
			lenses = append(lenses, name)
		}
	}

	if floor.HighRisk {
		// Risk: high adds logic and security unconditionally (PLAN.md §9).
		for _, name := range []Name{Logic, Security} {
			if seen[string(name)] {
				continue
			}
			seen[string(name)] = true
			lenses = append(lenses, name)
		}
	}

	sort.Slice(floor.Paths, func(i, j int) bool {
		if floor.Paths[i].Path != floor.Paths[j].Path {
			return floor.Paths[i].Path < floor.Paths[j].Path
		}
		return floor.Paths[i].Status < floor.Paths[j].Status
	})

	floor.Paths = mergePaths(floor.Paths)
	floor.Lenses = Sort(lenses)
	return floor, nil
}

// mergePaths folds a path that changed in more than one way into one entry.
//
// A file that was committed and then edited is one changed file, not two. The
// status it keeps is the one that describes the working tree now.
func mergePaths(paths []PathChange) []PathChange {
	var result []PathChange
	index := map[string]int{}

	for _, path := range paths {
		at, ok := index[path.Path]
		if !ok {
			index[path.Path] = len(result)
			result = append(result, path)
			continue
		}
		existing := &result[at]
		existing.Lenses = Sort(append(existing.Lenses, path.Lenses...))
		if statusRank(path.Status) < statusRank(existing.Status) {
			existing.Status = path.Status
		}
	}

	return result
}

// statusRank orders the change kinds: the one that describes the working
// tree now comes first.
func statusRank(status Status) int {
	switch status {
	case Untracked:
		return 0
	case Deleted:
		return 1
	case Modified:
		return 2
	case Committed:
		return 3
	}
	return 4
}

// ownerPack returns the pack that owns a path, and the path relative to the
// directory that owns it.
//
// The nearest owning stack directory wins (PLAN.md §8.2): a plain Vue
// sub-directory inside a Nuxt repository is routed with the Vue pack's paths
// map, not the Nuxt one. The paths map is written relative to the directory
// the pack was detected in, so the path is matched relative to it too.
func ownerPack(opts Options, path string) (stack.Pack, string, bool) {
	absolute := filepath.Join(opts.RepoRoot, filepath.FromSlash(path))

	if detection, ok := opts.Repository.OwnerDirectory(absolute); ok && len(detection.Matches) > 0 {
		relative, err := filepath.Rel(detection.Path, absolute)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return detection.Matches[0].Pack, filepath.ToSlash(relative), true
		}
	}

	if fallback := fallbackPack(opts.Repository); fallback.ID != "" {
		return fallback, path, true
	}
	return stack.Pack{}, "", false
}

// fallbackPack returns the pack that owns the repository root.
func fallbackPack(repository stack.Repository) stack.Pack {
	for _, detection := range repository.Directories {
		if len(detection.Matches) == 0 {
			continue
		}
		if detection.Relative == "." {
			return detection.Matches[0].Pack
		}
	}
	return stack.Pack{}
}

// excluded reports whether a path is out of the floor's scope.
//
// The plugin's own namespace is out of scope: the spec and the state files
// are the workflow's bookkeeping, not the developer's code.
func excluded(path string, extra []string) bool {
	clean := filepath.ToSlash(path)
	if clean == ".claude" || strings.HasPrefix(clean, ".claude/") {
		return true
	}
	for _, prefix := range extra {
		if prefix == "" {
			continue
		}
		if clean == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(clean, prefix) {
			return true
		}
	}
	for _, directory := range noiseDirectories {
		if strings.HasPrefix(clean, directory) {
			return true
		}
	}
	return false
}

// excludedByPack reports whether the pack excludes the path.
func excludedByPack(path string, pack stack.Pack) bool {
	clean := filepath.ToSlash(path)
	for _, prefix := range pack.ExcludePaths {
		if prefix == "" {
			continue
		}
		if clean == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(clean, prefix) {
			return true
		}
	}
	return false
}
