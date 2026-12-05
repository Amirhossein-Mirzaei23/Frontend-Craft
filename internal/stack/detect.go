package stack

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Repository is the result of stack detection at the repository root and two
// directory levels below it.
type Repository struct {
	Root        string               `json:"root"`
	Directories []DirectoryDetection `json:"directories"`
	Issues      []DetectionIssue     `json:"issues,omitempty"`
}

type DetectionIssue struct {
	Directory string `json:"directory"`
	Message   string `json:"message"`
}

type DirectoryDetection struct {
	Path     string  `json:"path"`
	Relative string  `json:"relative"`
	Depth    int     `json:"depth"`
	Matches  []Match `json:"matches"`
	manifest packageManifest
}

type Match struct {
	PackID   string   `json:"pack_id"`
	Label    string   `json:"label"`
	Priority int      `json:"priority"`
	Evidence []string `json:"evidence"`
	Pack     Pack     `json:"-"`
}

type packageManifest struct {
	Scripts      map[string]string
	Dependencies map[string]bool
}

type packageJSON struct {
	Scripts              map[string]string `json:"scripts"`
	Dependencies         map[string]string `json:"dependencies"`
	DevDependencies      map[string]string `json:"devDependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
}

// PackageManager is the package manager selected for a detected directory.
type PackageManager struct {
	Name      string `json:"name"`
	Reason    string `json:"reason"`
	Ambiguous bool   `json:"ambiguous,omitempty"`
}

type ResolvedCheck struct {
	PackID   string `json:"pack_id"`
	Group    string `json:"group"`
	Command  string `json:"command"`
	Reason   string `json:"reason"`
	Resolved bool   `json:"resolved"`
}

var lockfileManagers = map[string]string{
	"pnpm-lock.yaml":    "pnpm",
	"yarn.lock":         "yarn",
	"bun.lock":          "bun",
	"bun.lockb":         "bun",
	"package-lock.json": "npm",
}

var skippedDetectionDirs = map[string]bool{
	".git": true, "node_modules": true, ".next": true, ".nuxt": true,
	".output": true, "dist": true, "build": true, "out": true,
	"coverage": true, "storybook-static": true,
}

// DetectRepository detects all packs in a repository. A malformed package.json
// is reported as an issue and cannot contribute dependency evidence.
func DetectRepository(root string, packs []Pack) (Repository, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return Repository{}, fmt.Errorf("detect stack: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return Repository{}, fmt.Errorf("detect stack: %w", err)
	}
	if !info.IsDir() {
		return Repository{}, fmt.Errorf("detect stack: %s is not a directory", root)
	}

	dirs, err := detectionDirectories(root)
	if err != nil {
		return Repository{}, fmt.Errorf("detect stack: %w", err)
	}
	result := Repository{Root: root}
	for _, candidate := range dirs {
		detection := DirectoryDetection{
			Path:     candidate.path,
			Relative: candidate.relative,
			Depth:    candidate.depth,
		}
		manifest, issue := readManifest(candidate.path)
		detection.manifest = manifest
		if issue != "" {
			result.Issues = append(result.Issues, DetectionIssue{Directory: candidate.relative, Message: issue})
		}
		for _, pack := range packs {
			evidence := detectPack(candidate.path, manifest, pack)
			if len(evidence) == 0 {
				continue
			}
			detection.Matches = append(detection.Matches, Match{
				PackID: pack.ID, Label: pack.Label, Priority: pack.Priority,
				Evidence: evidence, Pack: pack,
			})
		}
		sort.SliceStable(detection.Matches, func(i, j int) bool {
			if detection.Matches[i].Priority != detection.Matches[j].Priority {
				return detection.Matches[i].Priority > detection.Matches[j].Priority
			}
			return detection.Matches[i].PackID < detection.Matches[j].PackID
		})
		if len(detection.Matches) > 0 {
			result.Directories = append(result.Directories, detection)
		}
	}
	return result, nil
}

type candidateDirectory struct {
	path, relative string
	depth          int
}

func detectionDirectories(root string) ([]candidateDirectory, error) {
	result := []candidateDirectory{{path: root, relative: ".", depth: 0}}
	current := []candidateDirectory{{path: root, relative: ".", depth: 0}}
	for depth := 1; depth <= 2; depth++ {
		var next []candidateDirectory
		for _, parent := range current {
			entries, err := os.ReadDir(parent.path)
			if err != nil {
				return nil, err
			}
			for _, entry := range entries {
				if !entry.IsDir() || skippedDetectionDirs[entry.Name()] {
					continue
				}
				path := filepath.Join(parent.path, entry.Name())
				relative, err := filepath.Rel(root, path)
				if err != nil {
					return nil, err
				}
				dir := candidateDirectory{path: path, relative: filepath.ToSlash(relative), depth: depth}
				next = append(next, dir)
				result = append(result, dir)
			}
		}
		current = next
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].depth != result[j].depth {
			return result[i].depth < result[j].depth
		}
		return result[i].relative < result[j].relative
	})
	return result, nil
}

func readManifest(dir string) (packageManifest, string) {
	path := filepath.Join(dir, "package.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return packageManifest{}, ""
	}
	if err != nil {
		return packageManifest{}, fmt.Sprintf("cannot read package.json: %v", err)
	}
	var raw packageJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return packageManifest{}, fmt.Sprintf("malformed package.json: %v", err)
	}
	manifest := packageManifest{Scripts: map[string]string{}, Dependencies: map[string]bool{}}
	for key, value := range raw.Scripts {
		manifest.Scripts[key] = value
	}
	for _, deps := range []map[string]string{raw.Dependencies, raw.DevDependencies, raw.PeerDependencies, raw.OptionalDependencies} {
		for key := range deps {
			manifest.Dependencies[key] = true
		}
	}
	return manifest, ""
}

func detectPack(dir string, manifest packageManifest, pack Pack) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			files = append(files, entry.Name())
		}
	}
	var evidence []string
	for _, wanted := range pack.Detect.AnyFile {
		for _, file := range files {
			matched, _ := filepath.Match(wanted, file)
			if wanted == file || matched {
				evidence = append(evidence, "file "+file)
				break
			}
		}
	}
	for _, dependency := range pack.Detect.AnyDependency {
		if manifest.Dependencies[dependency] {
			evidence = append(evidence, "dependency "+dependency)
		}
	}
	return uniqueStrings(evidence)
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

// Owner returns the primary pack for the nearest detected ancestor of path.
func (r Repository) Owner(path string) (Match, bool) {
	path, err := filepath.Abs(path)
	if err != nil {
		return Match{}, false
	}
	var owner Match
	bestDepth := -1
	for _, detection := range r.Directories {
		relative, err := filepath.Rel(detection.Path, path)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			continue
		}
		if detection.Depth > bestDepth && len(detection.Matches) > 0 {
			owner = detection.Matches[0]
			bestDepth = detection.Depth
		}
	}
	return owner, bestDepth >= 0
}

// OwnerDirectory returns the nearest detected ancestor of path.
//
// It is the directory that owns the path, not the pack: the checks of a
// directory are resolved from the directory the pack was detected in.
func (r Repository) OwnerDirectory(path string) (DirectoryDetection, bool) {
	path, err := filepath.Abs(path)
	if err != nil {
		return DirectoryDetection{}, false
	}
	var owner DirectoryDetection
	bestDepth := -1
	for _, detection := range r.Directories {
		relative, err := filepath.Rel(detection.Path, path)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			continue
		}
		if len(detection.Matches) == 0 {
			continue
		}
		if detection.Depth > bestDepth {
			owner = detection
			bestDepth = detection.Depth
		}
	}
	return owner, bestDepth >= 0
}

// ResolvePackageManager chooses the nearest unambiguous lockfile at dir or an
// ancestor up to repository root. No lockfile means commands using {pm} stay
// unresolved rather than guessing npm.
func ResolvePackageManager(repoRoot, dir string) PackageManager {
	root, err := filepath.Abs(repoRoot)
	if err != nil {
		return PackageManager{Reason: "repository root is not an absolute path"}
	}
	current, err := filepath.Abs(dir)
	if err != nil {
		return PackageManager{Reason: "directory is not an absolute path"}
	}
	for {
		managers := map[string][]string{}
		for lockfile, manager := range lockfileManagers {
			if _, err := os.Stat(filepath.Join(current, lockfile)); err == nil {
				managers[manager] = append(managers[manager], lockfile)
			}
		}
		if len(managers) > 1 {
			var found []string
			for manager, lockfiles := range managers {
				sort.Strings(lockfiles)
				found = append(found, manager+" ("+strings.Join(lockfiles, ", ")+")")
			}
			sort.Strings(found)
			return PackageManager{Reason: "ambiguous lockfiles at " + current + ": " + strings.Join(found, ", "), Ambiguous: true}
		}
		if len(managers) == 1 {
			for manager, lockfiles := range managers {
				sort.Strings(lockfiles)
				return PackageManager{Name: manager, Reason: "selected " + strings.Join(lockfiles, ", ") + " from " + current}
			}
		}
		if current == root {
			break
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	return PackageManager{Reason: "no supported lockfile found from " + dir + " to " + repoRoot}
}

// ResolveChecks resolves every declared check for a detected directory.
func ResolveChecks(repoRoot string, detection DirectoryDetection) []ResolvedCheck {
	if len(detection.Matches) == 0 {
		return nil
	}
	pack := detection.Matches[0].Pack
	pm := ResolvePackageManager(repoRoot, detection.Path)
	groups := orderedCheckGroups(pack.Checks)
	result := make([]ResolvedCheck, 0, len(groups))
	for _, group := range groups {
		check := ResolvedCheck{PackID: pack.ID, Group: group}
		if pack.ID == "angular" && group == "tests" {
			command, reason, ok := resolveAngularTests(detection.Path)
			check.Command, check.Reason, check.Resolved = command, reason, ok
			result = append(result, check)
			continue
		}
		for index, rule := range pack.Checks[group] {
			matched, reason := ruleMatches(detection.Path, detection.manifest, rule)
			if !matched {
				continue
			}
			if pack.ID == "next" && group == "lint" && strings.Contains(rule.Run, "next lint") {
				continue
			}
			command := strings.ReplaceAll(rule.Run, "{pm}", pm.Name)
			if strings.Contains(rule.Run, "{pm}") && pm.Name == "" {
				check.Reason = fmt.Sprintf("rule %d matched (%s), but {pm} is unresolved: %s", index+1, reason, pm.Reason)
				break
			}
			check.Command = command
			check.Reason = fmt.Sprintf("rule %d matched (%s); %s", index+1, reason, pm.Reason)
			check.Resolved = true
			break
		}
		if !check.Resolved && check.Reason == "" {
			check.Reason = "no declared rule matched the detected files, scripts, or dependencies"
		}
		result = append(result, check)
	}
	return result
}

func orderedCheckGroups(checks map[string][]CheckRule) []string {
	preferred := []string{"tests", "types", "lint", "format", "build", "e2e"}
	seen := map[string]bool{}
	var result []string
	for _, group := range preferred {
		if _, ok := checks[group]; ok {
			result = append(result, group)
			seen[group] = true
		}
	}
	var rest []string
	for group := range checks {
		if !seen[group] {
			rest = append(rest, group)
		}
	}
	sort.Strings(rest)
	return append(result, rest...)
}

func ruleMatches(dir string, manifest packageManifest, rule CheckRule) (bool, string) {
	switch {
	case rule.WhenScript != "":
		if _, ok := manifest.Scripts[rule.WhenScript]; ok {
			return true, "script " + rule.WhenScript + " exists"
		}
	case rule.WhenDependency != "":
		if manifest.Dependencies[rule.WhenDependency] {
			return true, "dependency " + rule.WhenDependency + " exists"
		}
	case rule.WhenFile != "":
		if _, err := os.Stat(filepath.Join(dir, rule.WhenFile)); err == nil {
			return true, "file " + rule.WhenFile + " exists"
		}
	default:
		return true, "unconditional rule"
	}
	return false, ""
}

func resolveAngularTests(dir string) (string, string, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "angular.json"))
	if err != nil {
		return "", "cannot read angular.json: " + err.Error(), false
	}
	var raw struct {
		Projects map[string]struct {
			Architect map[string]struct {
				Builder string `json:"builder"`
			} `json:"architect"`
			Targets map[string]struct {
				Builder string `json:"builder"`
			} `json:"targets"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", "malformed angular.json: " + err.Error(), false
	}
	builders := map[string]bool{}
	for _, project := range raw.Projects {
		if test, ok := project.Architect["test"]; ok && test.Builder != "" {
			builders[test.Builder] = true
		}
		if test, ok := project.Targets["test"]; ok && test.Builder != "" {
			builders[test.Builder] = true
		}
	}
	if len(builders) == 0 {
		return "", "angular.json has no projects.*.architect.test.builder", false
	}
	runner := ""
	for builder := range builders {
		candidate := ""
		switch {
		case strings.Contains(builder, "karma"):
			candidate = "karma"
		case strings.Contains(builder, "unit-test"):
			candidate = "vitest"
		default:
			return "", "unsupported Angular test builder " + builder, false
		}
		if runner != "" && runner != candidate {
			return "", "Angular projects use mixed test runners", false
		}
		runner = candidate
	}
	command := "ng test --no-watch --no-progress"
	if runner == "karma" {
		command += " --test-runner=karma"
	}
	return command, "Angular test builder resolves to " + runner, true
}
