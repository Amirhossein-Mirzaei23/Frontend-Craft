package lens

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amirtlbyn/frontend-craft/internal/stack"
)

// pluginRoot is the root of the plugin repository.
//
// The tests read the real packs and the real lens files, so a change that
// breaks the contract between the code and the content fails here.
func pluginRoot(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".claude-plugin", "plugin.json")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("the plugin root was not found")
		}
		dir = parent
	}
}

// packs loads the five packs of the plugin.
func packs(t *testing.T) []stack.Pack {
	t.Helper()
	loaded, err := stack.LoadPacks(pluginRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

// packByID returns one pack by its id.
func packByID(t *testing.T, id string) stack.Pack {
	t.Helper()
	for _, pack := range packs(t) {
		if pack.ID == id {
			return pack
		}
	}
	t.Fatalf("the %s pack is missing", id)
	return stack.Pack{}
}

// git runs a git command in a directory.
func git(t *testing.T, root string, args ...string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	command := exec.Command("git", args...)
	command.Dir = root
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, output)
	}
}

// writeFile writes a file, making its directories.
func writeFile(t *testing.T, root, path, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// gitRepo builds a repository with one commit on main.
func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	root := t.TempDir()
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "config", "user.email", "test@example.com")
	git(t, root, "config", "user.name", "Test")
	git(t, root, "config", "commit.gpgsign", "false")
	return root
}

// detect detects the stacks of a repository.
func detect(t *testing.T, root string) stack.Repository {
	t.Helper()
	repository, err := stack.DetectRepository(root, packs(t))
	if err != nil {
		t.Fatal(err)
	}
	return repository
}

// TestLensRoutingFollowsEveryKindOfChange is the routing contract: a
// committed change, an uncommitted change, a deletion and an untracked file
// all earn the lenses of their path, and none of them is ignored.
func TestLensRoutingFollowsEveryKindOfChange(t *testing.T) {
	root := gitRepo(t)

	writeFile(t, root, "package.json", `{"dependencies":{"next":"15.0.0"}}`)
	writeFile(t, root, "next.config.js", "export default {}\n")
	writeFile(t, root, "components/ui/Button.tsx", "export const Button = () => null\n")
	writeFile(t, root, "components/ui/Old.tsx", "export const Old = () => null\n")
	writeFile(t, root, "app/checkout/page.tsx", "export const Page = () => null\n")

	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "base")

	// The branch carries the committed change.
	git(t, root, "checkout", "-q", "-b", "feature")
	writeFile(t, root, "app/checkout/page.tsx", "export const Page = () => <div />\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "the page")

	// The working tree carries the modification, the deletion and the
	// untracked file.
	writeFile(t, root, "components/ui/Button.tsx", "export const Button = () => <button />\n")
	git(t, root, "rm", "-q", "components/ui/Old.tsx")
	writeFile(t, root, "components/ui/New.tsx", "export const New = () => null\n")

	floor, err := Compute(Options{
		RepoRoot:   root,
		Packs:      packs(t),
		Repository: detect(t, root),
	})
	if err != nil {
		t.Fatal(err)
	}

	statuses := map[string]Status{}
	for _, path := range floor.Paths {
		statuses[path.Path] = path.Status
	}

	want := map[string]Status{
		"app/checkout/page.tsx":    Committed,
		"components/ui/Button.tsx": Modified,
		"components/ui/Old.tsx":    Deleted,
		"components/ui/New.tsx":    Untracked,
	}
	for path, status := range want {
		if statuses[path] != status {
			t.Errorf("%s is %q, want %q", path, statuses[path], status)
		}
	}
	if len(floor.Paths) != len(want) {
		t.Errorf("the floor saw %d paths, want %d: %+v", len(floor.Paths), len(want), floor.Paths)
	}

	// The component file earns the component lenses; the checkout page earns
	// the routes and the payments lenses.
	for _, path := range floor.Paths {
		switch path.Path {
		case "components/ui/Button.tsx", "components/ui/Old.tsx", "components/ui/New.tsx":
			if !sameLenses(path.Lenses, []Name{Spec, Style, Component, Accessibility}) {
				t.Errorf("%s earns %v, want spec, style, component, accessibility", path.Path, path.Lenses)
			}
		case "app/checkout/page.tsx":
			if !sameLenses(path.Lenses, []Name{Spec, Style, Component, State, Security, Logic}) {
				t.Errorf("%s earns %v, want spec, style, component, state, security, logic", path.Path, path.Lenses)
			}
		}
	}
}

// TestLensFloorCoversTheWholeDiff checks the union: the floor is every lens
// the diff earns, in the canonical order.
func TestLensFloorCoversTheWholeDiff(t *testing.T) {
	root := gitRepo(t)

	writeFile(t, root, "package.json", `{"dependencies":{"next":"15.0.0"}}`)
	writeFile(t, root, "next.config.js", "export default {}\n")
	writeFile(t, root, "components/ui/Button.tsx", "export const Button = () => null\n")
	writeFile(t, root, "app/globals.css", "body {}\n")
	writeFile(t, root, "e2e/checkout.spec.ts", "it('works', () => {})\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "base")

	writeFile(t, root, "components/ui/Button.tsx", "export const Button = () => <button />\n")
	writeFile(t, root, "app/globals.css", "body { margin: 0 }\n")
	writeFile(t, root, "e2e/checkout.spec.ts", "it('works', () => { expect(1).toBe(1) })\n")

	floor, err := Compute(Options{
		RepoRoot:   root,
		Packs:      packs(t),
		Repository: detect(t, root),
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []Name{Spec, Style, Component, Accessibility, Performance}
	if !sameLenses(floor.Lenses, want) {
		t.Errorf("the floor is %v, want %v", floor.Lenses, want)
	}
}

// TestNearestNestedPackOwnsItsPaths is the ownership rule: a directory with
// its own pack is routed with that pack's paths map, not the root's.
func TestNearestNestedPackOwnsItsPaths(t *testing.T) {
	root := gitRepo(t)

	writeFile(t, root, "package.json", `{"dependencies":{"react":"19.0.0"}}`)
	writeFile(t, root, "src/components/Root.tsx", "export const Root = () => null\n")
	writeFile(t, root, "app/package.json", `{"dependencies":{"vue":"3.5.0"}}`)
	writeFile(t, root, "app/src/components/Widget.vue", "<template><div /></template>\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "base")

	writeFile(t, root, "app/src/components/Widget.vue", "<template><span /></template>\n")

	floor, err := Compute(Options{
		RepoRoot:   root,
		Packs:      packs(t),
		Repository: detect(t, root),
	})
	if err != nil {
		t.Fatal(err)
	}

	var found bool
	for _, path := range floor.Paths {
		if path.Path != "app/src/components/Widget.vue" {
			continue
		}
		found = true
		if path.PackID != "vue" {
			t.Errorf("the nested file is owned by %q, want vue", path.PackID)
		}
		if !sameLenses(path.Lenses, []Name{Spec, Style, Component, Accessibility}) {
			t.Errorf("the nested file earns %v, want the vue component lenses", path.Lenses)
		}
	}
	if !found {
		t.Fatalf("the nested file is not in the floor: %+v", floor.Paths)
	}
}

// TestRiskHighAddsLogicAndSecurity checks the unconditional pair: a
// high-risk change is reviewed under the logic and the security lenses
// whatever it touches.
func TestRiskHighAddsLogicAndSecurity(t *testing.T) {
	root := gitRepo(t)

	writeFile(t, root, "package.json", `{"dependencies":{"next":"15.0.0"}}`)
	writeFile(t, root, "next.config.js", "export default {}\n")
	writeFile(t, root, "app/globals.css", "body {}\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "base")

	writeFile(t, root, "app/globals.css", "body { margin: 0 }\n")

	repository := detect(t, root)

	low, err := Compute(Options{RepoRoot: root, Packs: packs(t), Repository: repository, Risk: "low"})
	if err != nil {
		t.Fatal(err)
	}
	if contains(low.Lenses, Logic) || contains(low.Lenses, Security) {
		t.Errorf("a low-risk stylesheet earns the logic and the security lenses: %v", low.Lenses)
	}

	high, err := Compute(Options{RepoRoot: root, Packs: packs(t), Repository: repository, Risk: "high"})
	if err != nil {
		t.Fatal(err)
	}
	if !contains(high.Lenses, Logic) || !contains(high.Lenses, Security) {
		t.Errorf("a high-risk stylesheet must earn the logic and the security lenses: %v", high.Lenses)
	}
}

// TestEveryPackUsesTheSameLensMapping checks the five packs against the one
// routing table: a group means the same lenses in every pack.
func TestEveryPackUsesTheSameLensMapping(t *testing.T) {
	expected := map[string][]Name{
		"components": {Spec, Style, Component, Accessibility},
		"routes":     {Spec, Style, Component, State},
		"hooks":      {Spec, Style, State},
		"state":      {Spec, Style, State},
		"styles":     {Style, Performance},
		"api":        {Spec, Style, Security, Logic},
		"auth":       {Spec, Style, Security},
		"payments":   {Spec, Style, Security, Logic},
	}

	loaded := packs(t)
	if len(loaded) != 5 {
		t.Fatalf("the plugin ships %d packs, want 5", len(loaded))
	}

	for _, pack := range loaded {
		t.Run(pack.ID, func(t *testing.T) {
			for group, want := range expected {
				if _, ok := pack.Paths[group]; !ok {
					t.Errorf("the %s pack has no %s group", pack.ID, group)
					continue
				}
				if !sameLenses(GroupLenses[group], want) {
					t.Errorf("the %s group earns %v, want %v", group, GroupLenses[group], want)
				}
			}
			for group := range pack.Paths {
				if _, ok := GroupLenses[group]; !ok {
					t.Errorf("the %s pack has the %s group, and the routing table has no lenses for it", pack.ID, group)
				}
			}
		})
	}
}

// TestLensFilesCarryTheCeilingsAndTheCoverage checks the content against the
// code: the lens file and the Go constant must say the same thing.
func TestLensFilesCarryTheCeilingsAndTheCoverage(t *testing.T) {
	root := pluginRoot(t)

	for _, name := range All {
		path := filepath.Join(root, "lenses", string(name)+".md")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("the %s lens file is missing: %v", name, err)
			continue
		}
		text := string(data)

		if !strings.Contains(text, string(name.Ceiling())) {
			t.Errorf("the %s lens file does not name its ceiling (%s)", name, name.Ceiling())
		}
		if !strings.Contains(text, "Severity ceiling") {
			t.Errorf("the %s lens file does not state its severity ceiling", name)
		}
		if !strings.Contains(text, name.Covers()) {
			t.Errorf("the %s lens file does not state its coverage: %q", name, name.Covers())
		}
	}
}

// TestTheFloorIsDeterministic checks that the same diff produces the same
// floor twice, in the same order.
func TestTheFloorIsDeterministic(t *testing.T) {
	root := gitRepo(t)

	writeFile(t, root, "package.json", `{"dependencies":{"next":"15.0.0"}}`)
	writeFile(t, root, "next.config.js", "export default {}\n")
	writeFile(t, root, "components/ui/Button.tsx", "export const Button = () => null\n")
	writeFile(t, root, "app/checkout/page.tsx", "export const Page = () => null\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "base")

	writeFile(t, root, "components/ui/Button.tsx", "export const Button = () => <button />\n")
	writeFile(t, root, "app/checkout/page.tsx", "export const Page = () => <div />\n")

	repository := detect(t, root)

	first, err := Compute(Options{RepoRoot: root, Packs: packs(t), Repository: repository})
	if err != nil {
		t.Fatal(err)
	}
	second, err := Compute(Options{RepoRoot: root, Packs: packs(t), Repository: repository})
	if err != nil {
		t.Fatal(err)
	}

	if !sameLenses(first.Lenses, second.Lenses) {
		t.Errorf("the floor is not deterministic: %v then %v", first.Lenses, second.Lenses)
	}
	for index, path := range first.Paths {
		if second.Paths[index].Path != path.Path {
			t.Errorf("the path order is not deterministic: %s then %s", path.Path, second.Paths[index].Path)
		}
	}
}

// TestTheFloorSurvivesMissingState checks the safe paths: a repository
// without git, a pack that cannot be read, a spec with no risk. None of them
// may panic, and each of them is reported.
func TestTheFloorSurvivesMissingState(t *testing.T) {
	root := t.TempDir()

	floor, err := Compute(Options{RepoRoot: root, Packs: packs(t)})
	if err != nil {
		t.Fatalf("the floor failed on a repository without git: %v", err)
	}
	if len(floor.Lenses) != 0 {
		t.Errorf("a repository without git earns %v, want nothing", floor.Lenses)
	}

	broken := stack.Pack{ID: "broken", Paths: map[string][]string{"components": {"[unclosed"}}}
	matcher := NewPackMatcher(broken)
	if len(matcher.Problems()) == 0 {
		t.Error("a malformed glob was not reported")
	}
}

// sameLenses reports whether two lens lists hold the same lenses.
func sameLenses(got, want []Name) bool {
	if len(got) != len(want) {
		return false
	}
	for index, name := range got {
		if want[index] != name {
			return false
		}
	}
	return true
}

// contains reports whether the list holds the name.
func contains(names []Name, name Name) bool {
	for _, candidate := range names {
		if candidate == name {
			return true
		}
	}
	return false
}
