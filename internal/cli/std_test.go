package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStdListsEffectiveStandardsInStableOrder(t *testing.T) {
	repo := repo(t)
	plugin := t.TempDir()
	if err := os.Mkdir(filepath.Join(plugin, "stacks"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeStdFile(t, filepath.Join(plugin, "standards", "testing_standards.ai.md"), "testing\n")
	writeStdFile(t, filepath.Join(plugin, "standards", "component_design_standards.ai.md"), "component\n")
	writeStdFile(t, filepath.Join(repo, "aidocs", "project_only.ai.md"), "project\n")
	writeStdFile(t, filepath.Join(repo, "aidocs", "team_rules.human.md"), "human\n")

	stdout, stderr, code := runStdForTest(t, repo, plugin)
	if code != 0 {
		t.Fatalf("std exited %d: %s", code, stderr)
	}
	want := "component_design_standards\tplugin\nproject_only\tproject\nteam_rules\tproject, human-owned\ntesting_standards\tplugin\n"
	if stdout != want {
		t.Fatalf("std output = %q, want %q", stdout, want)
	}
}

func TestStdPrintsEffectiveContentAndUnknownFails(t *testing.T) {
	repo := repo(t)
	plugin := t.TempDir()
	if err := os.Mkdir(filepath.Join(plugin, "stacks"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeStdFile(t, filepath.Join(plugin, "standards", "testing_standards.ai.md"), "default\n")
	writeStdFile(t, filepath.Join(repo, "aidocs", "testing_standards.ai.md"), "override\n")

	stdout, stderr, code := runStdForTest(t, repo, plugin, "testing_standards")
	if code != 0 || stdout != "override\n" {
		t.Fatalf("content: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	_, stderr, code = runStdForTest(t, repo, plugin, "missing_standard")
	if code == 0 || !strings.Contains(stderr, "unknown standard \"missing_standard\"") {
		t.Fatalf("unknown: code=%d stderr=%q", code, stderr)
	}
}

func TestStdIsReadOnly(t *testing.T) {
	repo := repo(t)
	plugin := t.TempDir()
	if err := os.Mkdir(filepath.Join(plugin, "stacks"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeStdFile(t, filepath.Join(plugin, "standards", "testing_standards.ai.md"), "testing\n")
	before := treeContents(t, repo)
	beforePlugin := treeContents(t, plugin)
	_, stderr, code := runStdForTest(t, repo, plugin)
	if code != 0 {
		t.Fatalf("std exited %d: %s", code, stderr)
	}
	if after := treeContents(t, repo); !bytes.Equal(before, after) {
		t.Fatalf("std changed repository: before=%q after=%q", before, after)
	}
	if after := treeContents(t, plugin); !bytes.Equal(beforePlugin, after) {
		t.Fatalf("std changed plugin: before=%q after=%q", beforePlugin, after)
	}
}

func runStdForTest(t *testing.T, repo, plugin string, section ...string) (string, string, int) {
	t.Helper()
	args := append([]string{}, section...)
	args = append(args, "--cwd="+repo, "--plugin-root="+plugin)
	var stdout, stderr bytes.Buffer
	code := runStd(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func writeStdFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func treeContents(t *testing.T, root string) []byte {
	t.Helper()
	var result bytes.Buffer
	if err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		result.WriteString(rel)
		result.WriteByte(0)
		result.Write(content)
		result.WriteByte(0)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return result.Bytes()
}
