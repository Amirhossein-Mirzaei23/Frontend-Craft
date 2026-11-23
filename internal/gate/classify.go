package gate

import (
	"path"
	"regexp"
	"strings"
)

// Kind is what a path is, for the gate.
//
// The gate asks one question of a file: is it a source file, a test file, or
// neither? The answer decides which gate applies.
type Kind int

// The four kinds.
const (
	// KindOther is a file the gate does not govern: documentation, a
	// lockfile, a configuration file.
	KindOther Kind = iota
	// KindSource is a source file: the code the spec is about.
	KindSource
	// KindTest is a test file: the code that proves the criteria.
	KindTest
	// KindPlugin is a file in the plugin's own namespace, .claude/fe/.
	// The agent must be able to write the spec, and the approval hook
	// guards the state files inside it.
	KindPlugin
)

// String names a kind.
func (k Kind) String() string {
	switch k {
	case KindSource:
		return "source"
	case KindTest:
		return "test"
	case KindPlugin:
		return "plugin"
	default:
		return "other"
	}
}

// PluginDir is the plugin's namespace in the host repository.
const PluginDir = ".claude/fe"

// sourceExtensions are the extensions of a source file.
//
// The list is the default. Phase 3 replaces it with the extensions the
// detected stack pack declares, so a Vue project knows a .vue file is source
// and a Go project knows a .go file is.
var sourceExtensions = map[string]bool{
	".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true,
	".cjs": true, ".vue": true, ".svelte": true, ".astro": true,
	".css": true, ".scss": true, ".sass": true, ".less": true, ".styl": true,
	".html": true, ".py": true, ".go": true, ".rb": true, ".java": true,
	".kt": true, ".php": true, ".cs": true, ".cpp": true, ".h": true,
	".sql": true, ".graphql": true, ".gql": true,
}

// testFileName matches "name.test.ts" and "name.spec.tsx".
var testFileName = regexp.MustCompile(`^.+?\.(test|spec)\.[^.]+$`)

// testDirectories are the directories whose files are tests.
var testDirectories = map[string]bool{
	"test": true, "tests": true, "__tests__": true, "e2e": true,
	"spec": true, "specs": true, "__test__": true,
}

// ClassifyPath decides what a repository-relative path is.
//
// The path is relative to the repository root and uses forward slashes. A
// path outside the repository is not the gate's business: ClassifyPath
// returns KindOther for it.
func ClassifyPath(rel string) Kind {
	clean := normalizePath(rel)
	if clean == "" {
		return KindOther
	}

	if clean == PluginDir || strings.HasPrefix(clean, PluginDir+"/") {
		return KindPlugin
	}

	base := path.Base(clean)
	ext := path.Ext(base)

	if testFileName.MatchString(base) {
		return KindTest
	}
	if strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.go") {
		return KindTest
	}

	for _, segment := range strings.Split(clean, "/") {
		if testDirectories[segment] {
			// A directory of tests holds tests, whatever is in it.
			return KindTest
		}
	}

	if sourceExtensions[ext] {
		return KindSource
	}

	return KindOther
}

// normalizePath turns a path into a clean, slash-separated, relative path.
//
// It drops a leading "./", turns backslashes into slashes, and removes any
// climb out of the repository: a path that climbs out is not a file in the
// repository, and the gate does not govern it.
func normalizePath(rel string) string {
	clean := strings.TrimSpace(rel)
	clean = strings.ReplaceAll(clean, "\\", "/")
	clean = strings.TrimPrefix(clean, "./")

	parts := strings.Split(clean, "/")
	var kept []string
	for _, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			// A path that climbs out of the repository is not in it.
			if len(kept) == 0 {
				return ""
			}
			kept = kept[:len(kept)-1]
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, "/")
}
