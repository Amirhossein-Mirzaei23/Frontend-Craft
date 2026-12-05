package stack

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func writeFixtureFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fixturePack(t *testing.T, id string, priority int, detect string) Pack {
	t.Helper()
	packDir := t.TempDir()
	writeFixtureFile(t, packDir, "lenses.md", "# "+id+"\n")
	writeFixtureFile(t, packDir, "stack.json", `{"schema_version":2,"id":"`+id+`","label":"`+id+`","priority":`+itoa(priority)+`,"detect":`+detect+`,"source_extensions":[".ts"],"exclude_paths":[],"tests":{"globs":[],"extensions":[".ts"],"e2e_globs":[],"id_rule":""},"checks":{"tests":[{"run":"{pm} test"}]},"paths":{},"skills":[],"standards":[],"lenses":"lenses.md"}`)
	pack, err := LoadPack(packDir)
	if err != nil {
		t.Fatal(err)
	}
	return pack
}

func itoa(value int) string {
	return strconv.Itoa(value)
}

func TestLoadPacksRejectsMalformedConfiguration(t *testing.T) {
	root := t.TempDir()
	packDir := filepath.Join(root, "stacks", "broken")
	writeFixtureFile(t, packDir, "stack.json", `{ "schema_version": 1 }`)
	writeFixtureFile(t, packDir, "lenses.md", "# broken\n")
	_, err := LoadPacks(root)
	if err == nil || !strings.Contains(err.Error(), "schema_version must be 2") {
		t.Fatalf("LoadPacks error = %v", err)
	}
}

func TestDetectsDependenciesAtTwoLevelsAndRetainsSecondary(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "package.json", `{"dependencies":{"next":"16","react":"19"}}`)
	writeFixtureFile(t, root, "package-lock.json", "{}")
	writeFixtureFile(t, root, "apps/web/package.json", `{"dependencies":{"vue":"3"}}`)
	writeFixtureFile(t, root, "apps/web/pnpm-lock.yaml", "lockfileVersion: 9")
	writeFixtureFile(t, root, "apps/web/src/Button.tsx", "export {}")
	packs := []Pack{
		fixturePack(t, "next", 85, `{"any_dependency":["next"]}`),
		fixturePack(t, "react", 70, `{"any_dependency":["react"]}`),
		fixturePack(t, "vue", 75, `{"any_dependency":["vue"]}`),
	}
	result, err := DetectRepository(root, packs)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Directories) != 2 {
		t.Fatalf("detected directories = %d, want 2", len(result.Directories))
	}
	owner, ok := result.Owner(filepath.Join(root, "apps", "web", "src", "Button.tsx"))
	if !ok || owner.PackID != "vue" {
		t.Fatalf("nested owner = %#v, %v", owner, ok)
	}
	rootOwner, ok := result.Owner(filepath.Join(root, "components", "Card.tsx"))
	if !ok || rootOwner.PackID != "next" {
		t.Fatalf("root owner = %#v, %v", rootOwner, ok)
	}
	if len(result.Directories[0].Matches) != 2 {
		t.Fatalf("root matches = %d, want primary and secondary", len(result.Directories[0].Matches))
	}
	if pm := ResolvePackageManager(root, root); pm.Name != "npm" {
		t.Fatalf("root package manager = %#v", pm)
	}
	if pm := ResolvePackageManager(root, filepath.Join(root, "apps", "web")); pm.Name != "pnpm" {
		t.Fatalf("nested package manager = %#v", pm)
	}
}

func TestResolvePackageManagerReportsAmbiguity(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "pnpm-lock.yaml", "")
	writeFixtureFile(t, root, "yarn.lock", "")
	pm := ResolvePackageManager(root, root)
	if !pm.Ambiguous || pm.Name != "" || !strings.Contains(pm.Reason, "ambiguous") {
		t.Fatalf("package manager = %#v", pm)
	}
}

func TestResolveChecksUsesFirstMatchingRuleAndExplainsIt(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "package.json", `{"scripts":{"test":"vitest run"},"dependencies":{"vitest":"3","eslint":"9"}}`)
	writeFixtureFile(t, root, "pnpm-lock.yaml", "")
	pack := fixturePack(t, "next", 85, `{"any_dependency":["next"]}`)
	pack.Checks = map[string][]CheckRule{
		"tests": {{WhenScript: "test", Run: "{pm} test"}, {WhenDependency: "vitest", Run: "{pm} exec vitest run"}},
		"lint":  {{WhenDependency: "eslint", Run: "{pm} exec eslint ."}},
	}
	result, err := DetectRepository(root, []Pack{pack})
	if err != nil {
		t.Fatal(err)
	}
	// The fixture pack detects through a dependency; add it after detection so
	// the test focuses on resolution precedence.
	writeFixtureFile(t, root, "package.json", `{"scripts":{"test":"vitest run"},"dependencies":{"next":"16","vitest":"3","eslint":"9"}}`)
	result, err = DetectRepository(root, []Pack{pack})
	if err != nil || len(result.Directories) != 1 {
		t.Fatalf("detect = %#v, %v", result, err)
	}
	checks := ResolveChecks(root, result.Directories[0])
	if checks[0].Command != "pnpm test" || !strings.Contains(checks[0].Reason, "script test exists") {
		t.Fatalf("test check = %#v", checks[0])
	}
}

func TestNextLintNeverResolvesNextLint(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "package.json", `{"dependencies":{"next":"16","eslint":"9"},"scripts":{"lint":"next lint"}}`)
	writeFixtureFile(t, root, "package-lock.json", "")
	pack := fixturePack(t, "next", 85, `{"any_dependency":["next"]}`)
	pack.Checks = map[string][]CheckRule{"lint": {{WhenScript: "lint", Run: "next lint"}, {WhenDependency: "eslint", Run: "{pm} exec eslint ."}}}
	result, err := DetectRepository(root, []Pack{pack})
	if err != nil {
		t.Fatal(err)
	}
	checks := ResolveChecks(root, result.Directories[0])
	if checks[0].Command != "npm exec eslint ." {
		t.Fatalf("lint check = %#v", checks[0])
	}
}

func TestAngularTestRunnerResolution(t *testing.T) {
	for _, test := range []struct {
		name, builder, suffix string
	}{
		{"vitest", "@angular/build:unit-test", ""},
		{"karma", "@angular-devkit/build-angular:karma", " --test-runner=karma"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeFixtureFile(t, root, "package.json", `{"dependencies":{"@angular/core":"21"}}`)
			writeFixtureFile(t, root, "package-lock.json", "")
			writeFixtureFile(t, root, "angular.json", `{"projects":{"app":{"architect":{"test":{"builder":"`+test.builder+`"}}}}}`)
			pack := fixturePack(t, "angular", 80, `{"any_file":["angular.json"]}`)
			pack.Checks = map[string][]CheckRule{"tests": {{WhenFile: "angular.json", Run: "ng test --no-watch --no-progress"}}}
			result, err := DetectRepository(root, []Pack{pack})
			if err != nil {
				t.Fatal(err)
			}
			checks := ResolveChecks(root, result.Directories[0])
			if !checks[0].Resolved || checks[0].Command != "ng test --no-watch --no-progress"+test.suffix {
				t.Fatalf("check = %#v", checks[0])
			}
		})
	}
}

func TestSupportedPackFixtures(t *testing.T) {
	pluginRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	packs, err := LoadPacks(pluginRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(packs) != 5 {
		t.Fatalf("loaded %d packs, want 5", len(packs))
	}
	fixtures := []struct {
		id, packageJSON, lockfile, marker string
	}{
		{"next", `{"dependencies":{"next":"16","react":"19","eslint":"9"}}`, "package-lock.json", "next.config.ts"},
		{"nuxt", `{"dependencies":{"nuxt":"4","vue":"3","vitest":"3","@nuxt/test-utils":"3"}}`, "pnpm-lock.yaml", "nuxt.config.ts"},
		{"vue", `{"dependencies":{"vue":"3","vite":"7","vitest":"3","vue-tsc":"3","eslint":"9"}}`, "yarn.lock", "vite.config.ts"},
		{"react", `{"dependencies":{"react":"19","vite":"7","vitest":"3"}}`, "bun.lock", ""},
		{"angular", `{"dependencies":{"@angular/core":"21"}}`, "package-lock.json", "angular.json"},
	}
	for _, fixture := range fixtures {
		t.Run(fixture.id, func(t *testing.T) {
			root := t.TempDir()
			writeFixtureFile(t, root, "package.json", fixture.packageJSON)
			writeFixtureFile(t, root, fixture.lockfile, "")
			if fixture.marker != "" {
				content := "{}"
				if fixture.marker == "angular.json" {
					content = `{"projects":{"app":{"architect":{"test":{"builder":"@angular/build:unit-test"}}}}}`
				}
				writeFixtureFile(t, root, fixture.marker, content)
			}
			result, err := DetectRepository(root, packs)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Directories) != 1 || result.Directories[0].Matches[0].PackID != fixture.id {
				t.Fatalf("detection = %#v", result)
			}
		})
	}
}

func TestMalformedManifestIsReportedWithoutGuessingDependencies(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "package.json", "{not json")
	writeFixtureFile(t, root, "package-lock.json", "")
	pack := fixturePack(t, "react", 70, `{"any_dependency":["react"]}`)
	result, err := DetectRepository(root, []Pack{pack})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Directories) != 0 || len(result.Issues) != 1 {
		t.Fatalf("detection = %#v", result)
	}
	if !strings.Contains(result.Issues[0].Message, "malformed package.json") {
		t.Fatalf("issue = %#v", result.Issues[0])
	}
}

func TestPackageManagerLockfileMappings(t *testing.T) {
	for _, test := range []struct {
		lockfile, want string
	}{
		{"pnpm-lock.yaml", "pnpm"},
		{"yarn.lock", "yarn"},
		{"bun.lock", "bun"},
		{"bun.lockb", "bun"},
		{"package-lock.json", "npm"},
	} {
		t.Run(test.lockfile, func(t *testing.T) {
			root := t.TempDir()
			writeFixtureFile(t, root, test.lockfile, "")
			manager := ResolvePackageManager(root, root)
			if manager.Name != test.want {
				t.Fatalf("manager = %#v, want %s", manager, test.want)
			}
		})
	}
}
