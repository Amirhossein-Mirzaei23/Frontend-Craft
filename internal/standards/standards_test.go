package standards

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeStandard(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveLayersDefaultsOverridesAndHumanOwnedFiles(t *testing.T) {
	plugin := t.TempDir()
	repo := t.TempDir()
	writeStandard(t, filepath.Join(plugin, "standards"), "component_design_standards.ai.md", "default component\n")
	writeStandard(t, filepath.Join(plugin, "standards"), "testing_standards.ai.md", "default testing\n")
	writeStandard(t, filepath.Join(repo, "aidocs"), "component_design_standards.ai.md", "project component\n")
	writeStandard(t, filepath.Join(repo, "aidocs"), "team_rules.human.md", "human rule\n")
	writeStandard(t, filepath.Join(repo, "aidocs"), "project_only.ai.md", "project only\n")

	got, err := Resolve(plugin, repo)
	if err != nil {
		t.Fatal(err)
	}
	if names := standardNames(got); !reflect.DeepEqual(names, []string{
		"component_design_standards", "project_only", "team_rules", "testing_standards",
	}) {
		t.Fatalf("names = %#v", names)
	}
	byName := map[string]Standard{}
	for _, standard := range got {
		byName[standard.Name] = standard
	}
	if byName["component_design_standards"].Content != "project component\n" || byName["component_design_standards"].Layer != "project" {
		t.Fatalf("override = %#v", byName["component_design_standards"])
	}
	if byName["testing_standards"].Layer != "plugin" {
		t.Fatalf("default = %#v", byName["testing_standards"])
	}
	if !byName["team_rules"].HumanOwned || byName["team_rules"].Content != "human rule\n" {
		t.Fatalf("human rule = %#v", byName["team_rules"])
	}
}

func TestResolveMissingProjectLayer(t *testing.T) {
	plugin := t.TempDir()
	writeStandard(t, filepath.Join(plugin, "standards"), "testing_standards.ai.md", "testing\n")
	got, err := Resolve(plugin, filepath.Join(t.TempDir(), "missing-repo"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "testing_standards" {
		t.Fatalf("standards = %#v", got)
	}
}

func standardNames(items []Standard) []string {
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item.Name
	}
	return names
}
