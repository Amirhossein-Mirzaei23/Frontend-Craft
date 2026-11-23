package spec

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// TestFile is one test file, with its lines.
type TestFile struct {
	// Path is the path relative to the repository root.
	Path string
	// Lines are the file's lines, without their terminators.
	Lines []string
}

// Trace is the criterion-to-test mapping.
type Trace struct {
	// Criteria maps a criterion ID to the tests that name it, as
	// "path::test name".
	Criteria map[string][]string `json:"criteria"`
	// Missing lists the criteria no test names.
	Missing []string `json:"missing"`
	// Doubled lists the criteria more than one test names.
	Doubled []string `json:"more_than_one"`
	// Orphans lists references to IDs with a known prefix that this spec does
	// not define.
	Orphans []string `json:"orphans"`
}

// The ID pattern, and the boundaries a reference must respect.
//
// craft-workflow writes this as `(?<![\w-])((?:PREFIX)-\d+)(?!\d)`. Go's
// regexp has no lookbehind, so the boundaries are checked by hand.
var criterionReference = regexp.MustCompile(`[A-Z][A-Z0-9]*-\d+`)

// leadingLine matches a comment or annotation line.
var leadingLine = regexp.MustCompile(`^\s*(//|#|/\*|\*|@)`)

// lookaheadLines is how far ahead a comment may sit and still belong to the
// test that follows it.
const lookaheadLines = 4

// definition is one test declaration in a file.
type definition struct {
	position int
	name     string
}

// testDefinitionPatterns are the test declarations, per language. The order
// matters: the first pattern that matches a line wins.
var testDefinitionPatterns = map[string][]*regexp.Regexp{
	".py": {
		regexp.MustCompile(`^\s*(?:async\s+)?def\s+(test\w*)\s*\(`),
	},
	".go": {
		regexp.MustCompile(`^\s*func\s+(Test\w*|Fuzz\w*|Benchmark\w*|Example\w*)\s*\(`),
		regexp.MustCompile(`\bt\.Run\(\s*"([^"]+)"`),
	},
	".java": {
		regexp.MustCompile(`^\s*(?:public\s+|protected\s+|private\s+)?(?:static\s+)?void\s+(\w+)\s*\(`),
	},
	".kt": {
		regexp.MustCompile(`^\s*fun\s+(?:` + "`" + `([^` + "`" + `]+)` + "`" + `|(\w+))\s*\(`),
	},
	".php": {
		regexp.MustCompile(`^\s*(?:it|test)(?:\.(?:only|skip))?\s*\(\s*['"](.+?)['"]`),
		regexp.MustCompile(`^\s*(?:public\s+|protected\s+|private\s+)?(?:static\s+)?function\s+(\w+)\s*\(`),
	},
	// JavaScript and TypeScript, and the Vue single-file component.
	"js": {
		regexp.MustCompile(`^\s*(?:it|test)(?:\.(?:only|skip|concurrent)|\.each\([^)]*\))?\s*\(\s*['"` + "`" + `](.+?)['"` + "`" + `]`),
	},
}

// TraceCriteria maps every criterion to the tests that name it.
//
// Every criterion must have exactly one test. A criterion with none is
// missing; a criterion with more than one is doubled, which is a warning: a
// criterion that needs two tests is usually two criteria.
func TraceCriteria(files []TestFile, ids []string) *Trace {
	tr := &Trace{Criteria: map[string][]string{}}
	for _, id := range ids {
		tr.Criteria[id] = nil
	}
	if len(ids) == 0 {
		return tr
	}

	prefixes := map[string]bool{}
	for _, id := range ids {
		prefixes[prefixOf(id)] = true
	}

	for _, file := range files {
		defs := testDefinitions(file)
		for index, line := range file.Lines {
			for _, reference := range referencesIn(line, prefixes) {
				where := file.Path + "::" + owningTest(defs, index, line)
				if _, known := tr.Criteria[reference]; known {
					if !contains(tr.Criteria[reference], where) {
						tr.Criteria[reference] = append(tr.Criteria[reference], where)
					}
					continue
				}
				orphan := where + " (" + reference + ")"
				if !contains(tr.Orphans, orphan) {
					tr.Orphans = append(tr.Orphans, orphan)
				}
			}
		}
	}

	for _, id := range ids {
		switch len(tr.Criteria[id]) {
		case 0:
			tr.Missing = append(tr.Missing, id)
		case 1:
		default:
			tr.Doubled = append(tr.Doubled, id)
		}
	}

	return tr
}

// OK reports whether every criterion has exactly one test.
func (t *Trace) OK() bool { return t != nil && len(t.Missing) == 0 }

// prefixOf returns the part of an ID before its number: "CUI-12" -> "CUI".
func prefixOf(id string) string {
	if i := strings.LastIndex(id, "-"); i > 0 {
		return id[:i]
	}
	return id
}

// referencesIn returns the criterion IDs a line names.
//
// Only IDs with one of the given prefixes count, and a reference must not be
// part of a longer word: "CUI-1" inside "XCUI-12" is not a reference.
func referencesIn(line string, prefixes map[string]bool) []string {
	var found []string

	for _, match := range criterionReference.FindAllStringIndex(line, -1) {
		start, end := match[0], match[1]
		id := line[start:end]

		if start > 0 {
			before := line[start-1]
			if isWordByte(before) || before == '-' {
				continue
			}
		}
		if end < len(line) {
			next := line[end]
			if next >= '0' && next <= '9' {
				continue
			}
		}
		if !prefixes[prefixOf(id)] {
			continue
		}
		found = append(found, id)
	}

	return found
}

// isWordByte reports whether a byte is a word character: a letter, a digit or
// an underscore.
func isWordByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9', b == '_':
		return true
	}
	return false
}

// findCriterionIDs returns every criterion ID a text names, with no prefix
// restriction.
func findCriterionIDs(text string) []string {
	var found []string
	for _, match := range criterionReference.FindAllStringIndex(text, -1) {
		start, end := match[0], match[1]
		if start > 0 {
			before := text[start-1]
			if isWordByte(before) || before == '-' {
				continue
			}
		}
		found = append(found, text[start:end])
	}
	return found
}

// testDefinitions returns the test declarations in a file.
func testDefinitions(file TestFile) []definition {
	patterns := testDefinitionPatterns[filepath.Ext(file.Path)]
	if patterns == nil {
		patterns = testDefinitionPatterns["js"]
	}

	var defs []definition
	for index, line := range file.Lines {
		for _, pattern := range patterns {
			m := pattern.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			name := ""
			for _, group := range m[1:] {
				if group != "" {
					name = group
					break
				}
			}
			if name != "" {
				defs = append(defs, definition{position: index, name: name})
			}
			break
		}
	}
	return defs
}

// owningTest returns the name of the test a reference belongs to.
//
// A reference on a comment line belongs to the test that follows it, up to
// four lines ahead: that is where a developer writes the criterion ID.
func owningTest(defs []definition, index int, line string) string {
	current := ""
	following := ""

	for _, def := range defs {
		switch {
		case def.position == index:
			return def.name
		case def.position < index:
			current = def.name
		case following == "" && def.position-index <= lookaheadLines:
			following = def.name
		}
	}

	if following != "" && leadingLine.MatchString(line) {
		return following
	}
	return current
}

// contains reports whether a list holds a value.
func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// testExtensions are the extensions a test file may have.
var testExtensions = map[string]bool{
	".ts": true, ".tsx": true, ".js": true, ".jsx": true,
	".mjs": true, ".cjs": true, ".vue": true,
	".py": true, ".go": true, ".java": true, ".kt": true, ".php": true,
}

// testFileName matches "name.test.ts" and "name.spec.tsx".
var testFileName = regexp.MustCompile(`^.+?\.(test|spec)\.[^.]+$`)

// testDirectories are the directories whose files are tests.
var testDirectories = map[string]bool{
	"test": true, "tests": true, "__tests__": true, "e2e": true, "spec": true,
}

// skipDirectories are the directories that hold no tests.
var skipDirectories = map[string]bool{
	"node_modules": true, "dist": true, "build": true, "out": true,
	".next": true, ".nuxt": true, ".output": true, ".svelte-kit": true,
	"coverage": true, "storybook-static": true, "vendor": true,
	"__pycache__": true, ".venv": true, "venv": true, "target": true,
}

// FindTestFiles returns the test files under a repository root.
//
// The patterns here are the default. Phase 3 replaces them with the globs
// the detected stack pack declares, so a Vue project finds its .vue tests and
// an Angular project finds its .spec.ts files.
func FindTestFiles(root string) ([]TestFile, error) {
	var files []TestFile

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			// A directory that cannot be read is not a reason to stop.
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		name := entry.Name()
		if entry.IsDir() {
			if path == root {
				return nil
			}
			if strings.HasPrefix(name, ".") || skipDirectories[name] {
				return filepath.SkipDir
			}
			return nil
		}

		if !testExtensions[filepath.Ext(name)] {
			return nil
		}
		if !isTestFile(root, path, name) {
			return nil
		}

		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		relative, relErr := filepath.Rel(root, path)
		if relErr != nil {
			relative = path
		}
		files = append(files, TestFile{
			Path:  filepath.ToSlash(relative),
			Lines: strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"),
		})
		return nil
	})

	if err != nil {
		return files, err
	}
	return files, nil
}

// isTestFile reports whether a file is a test file.
func isTestFile(root, path, name string) bool {
	if testFileName.MatchString(name) {
		return true
	}
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(relative), "/") {
		if testDirectories[part] {
			return true
		}
	}
	return false
}
