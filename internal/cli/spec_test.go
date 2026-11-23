package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repo makes a temporary host repository and returns its path.
func repo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

// run executes a command line against a repository and returns its output.
func run(t *testing.T, root string, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append(args, "--cwd="+root), &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

// aValidSpec is a spec.md with one criterion and no open question.
const aValidSpec = `# SPEC: Add a health check page

Key: HCP · Route: task · Risk: low
Created: 2026-11-23

## Problem

There is no page that says whether the app is alive.

## Acceptance criteria

| ID | Criterion | Class | Failure it catches |
|---|---|---|---|
| HCP-1 | WHEN the app is healthy, THE HealthPage SHALL render "ok". | BUSINESS RULE | A blank page. |

## Open questions

| Question | Options | Decision |
|---|---|---|
`

// specWithAQuestion is the same spec with an unanswered question.
const specWithAQuestion = `# SPEC: Add a health check page

Key: HCP · Route: task · Risk: low

## Acceptance criteria

| ID | Criterion | Class | Failure it catches |
|---|---|---|---|
| HCP-1 | WHEN the app is healthy, THE HealthPage SHALL render "ok". | BUSINESS RULE | A blank page. |

## Open questions

| Question | Options | Decision |
|---|---|---|
| Which checks does the page show? | all, or one |  |
`

// activeSpecPath returns the path of the active spec.md.
func activeSpecPath(t *testing.T, root string) string {
	t.Helper()
	store, _ := hostStore(root)
	dir := store.ActiveSpecDir()
	if dir == "" {
		t.Fatal("there is no active spec")
	}
	return filepath.Join(dir, "spec.md")
}

func TestSpecNewCreatesTheSpecFiles(t *testing.T) {
	root := repo(t)

	stdout, stderr, code := run(t, root, "spec", "new", "health-check")
	if code != 0 {
		t.Fatalf("spec new exited %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "spec:") {
		t.Errorf("the output does not name the spec: %q", stdout)
	}

	store, _ := hostStore(root)
	dir := store.ActiveSpecDir()
	if dir == "" {
		t.Fatal("no active spec was set")
	}
	for _, name := range []string{"spec.md", "scenarios.md", "tasks.md", "log.md"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s was not created: %v", name, err)
		}
	}

	specText, err := os.ReadFile(filepath.Join(dir, "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(specText), "# SPEC: health check") {
		t.Errorf("the template was not filled in: %q", string(specText))
	}
	if !strings.Contains(string(specText), "| HEA-1 |") {
		t.Errorf("the template has no criterion row: %q", string(specText))
	}
}

func TestSpecNewWritesOnlyInsideTheNamespace(t *testing.T) {
	root := repo(t)

	if _, stderr, code := run(t, root, "spec", "new", "health-check"); code != 0 {
		t.Fatalf("spec new exited %d: %s", code, stderr)
	}

	// Fill the spec in and approve it, so the state files are written too.
	specPath := activeSpecPath(t, root)
	if err := os.WriteFile(specPath, []byte(aValidSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := run(t, root, "approve"); code != 0 {
		t.Fatalf("approve exited %d: %s", code, stderr)
	}

	// Every file the plugin wrote must live under .claude/fe.
	var outside []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if strings.HasPrefix(relative, ".git") {
			return nil
		}
		if !strings.HasPrefix(relative, filepath.Join(".claude", "fe")) {
			outside = append(outside, relative)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(outside) > 0 {
		t.Errorf("the plugin wrote outside its namespace: %v", outside)
	}
}

func TestApproveRecordsTheDevelopersApproval(t *testing.T) {
	root := repo(t)

	if _, stderr, code := run(t, root, "spec", "new", "health-check"); code != 0 {
		t.Fatalf("spec new exited %d: %s", code, stderr)
	}
	specPath := activeSpecPath(t, root)
	if err := os.WriteFile(specPath, []byte(aValidSpec), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := run(t, root, "approve")
	if code != 0 {
		t.Fatalf("approve exited %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "approved:") {
		t.Errorf("the output does not confirm the approval: %q", stdout)
	}

	store, _ := hostStore(root)
	approvals := store.Approvals()
	if len(approvals) != 1 {
		t.Fatalf("got %d approvals, want 1", len(approvals))
	}
	if approvals[0].ApprovedBy != "developer" {
		t.Errorf("the approval was made by %q, want developer", approvals[0].ApprovedBy)
	}
	if approvals[0].Kind != "spec" {
		t.Errorf("the kind is %q", approvals[0].Kind)
	}
	if approvals[0].SHA256 == "" {
		t.Error("the approval carries no digest")
	}

	// The status must now say the spec is approved.
	status, _, _ := run(t, root, "spec", "status")
	if !strings.Contains(status, "approved") {
		t.Errorf("the status does not say approved: %q", status)
	}
}

func TestApproveRefusesASpecWithAnOpenQuestion(t *testing.T) {
	root := repo(t)

	if _, stderr, code := run(t, root, "spec", "new", "health-check"); code != 0 {
		t.Fatalf("spec new exited %d: %s", code, stderr)
	}
	specPath := activeSpecPath(t, root)
	if err := os.WriteFile(specPath, []byte(specWithAQuestion), 0o644); err != nil {
		t.Fatal(err)
	}

	_, stderr, code := run(t, root, "approve")
	if code == 0 {
		t.Fatal("a spec with an open question must not be approved")
	}
	if !strings.Contains(stderr, "Which checks does the page show?") {
		t.Errorf("the error does not name the question: %q", stderr)
	}

	store, _ := hostStore(root)
	if len(store.Approvals()) != 0 {
		t.Error("a refused approval must not be recorded")
	}
}

func TestChangingTheSpecAfterTheApprovalMakesItStale(t *testing.T) {
	root := repo(t)

	if _, stderr, code := run(t, root, "spec", "new", "health-check"); code != 0 {
		t.Fatalf("spec new exited %d: %s", code, stderr)
	}
	specPath := activeSpecPath(t, root)
	if err := os.WriteFile(specPath, []byte(aValidSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := run(t, root, "approve"); code != 0 {
		t.Fatalf("approve exited %d: %s", code, stderr)
	}

	// The developer edits the spec after approving it.
	if err := os.WriteFile(specPath, []byte(aValidSpec+"\nOne more line.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	status, _, _ := run(t, root, "spec", "status")
	if !strings.Contains(status, "stale") {
		t.Errorf("the status does not say stale: %q", status)
	}
	if !strings.Contains(status, "the gate is shut") {
		t.Errorf("the status does not say the gate is shut: %q", status)
	}
}

func TestApproveScenariosNeedsTheSpecApproved(t *testing.T) {
	root := repo(t)

	if _, stderr, code := run(t, root, "spec", "new", "health-check"); code != 0 {
		t.Fatalf("spec new exited %d: %s", code, stderr)
	}

	_, stderr, code := run(t, root, "approve", "--scenarios")
	if code == 0 {
		t.Fatal("the scenarios must not be approved before the spec is")
	}
	if !strings.Contains(stderr, "not approved") {
		t.Errorf("the error does not explain why: %q", stderr)
	}
}

func TestApproveScenariosAfterTheSpec(t *testing.T) {
	root := repo(t)

	if _, stderr, code := run(t, root, "spec", "new", "health-check"); code != 0 {
		t.Fatalf("spec new exited %d: %s", code, stderr)
	}
	specPath := activeSpecPath(t, root)
	if err := os.WriteFile(specPath, []byte(aValidSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := run(t, root, "approve"); code != 0 {
		t.Fatalf("approve exited %d: %s", code, stderr)
	}

	store, _ := hostStore(root)
	scenariosPath := filepath.Join(store.ActiveSpecDir(), "scenarios.md")
	if err := os.WriteFile(scenariosPath, []byte("## HCP-1\n\n- Given ok, when loaded, then ok.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := run(t, root, "approve", "--scenarios")
	if code != 0 {
		t.Fatalf("approve --scenarios exited %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "scenarios") {
		t.Errorf("the output does not name the scenarios: %q", stdout)
	}

	approvals := store.Approvals()
	if len(approvals) != 2 {
		t.Fatalf("got %d approvals, want 2", len(approvals))
	}
	if approvals[1].Kind != "scenarios" {
		t.Errorf("the second approval is %q", approvals[1].Kind)
	}
	if approvals[1].SpecSHA256 == "" {
		t.Error("the scenarios approval carries no spec digest")
	}
}

func TestTraceFindsTheTestThatNamesTheCriterion(t *testing.T) {
	root := repo(t)

	if _, stderr, code := run(t, root, "spec", "new", "health-check"); code != 0 {
		t.Fatalf("spec new exited %d: %s", code, stderr)
	}
	specPath := activeSpecPath(t, root)
	if err := os.WriteFile(specPath, []byte(aValidSpec), 0o644); err != nil {
		t.Fatal(err)
	}

	testPath := filepath.Join(root, "e2e", "health.spec.ts")
	if err := os.MkdirAll(filepath.Dir(testPath), 0o755); err != nil {
		t.Fatal(err)
	}
	test := `import { it, expect } from "vitest"

it("HCP-1: renders ok when the service is healthy", () => {
  expect(true).toBe(true)
})
`
	if err := os.WriteFile(testPath, []byte(test), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := run(t, root, "spec", "trace")
	if code != 0 {
		t.Fatalf("spec trace exited %d: %s\n%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "OK") || !strings.Contains(stdout, "HCP-1") {
		t.Errorf("the trace does not report the criterion: %q", stdout)
	}
	if !strings.Contains(stdout, "PASS") {
		t.Errorf("the trace is not green: %q", stdout)
	}
}

func TestTraceFailsWhenACriterionHasNoTest(t *testing.T) {
	root := repo(t)

	if _, stderr, code := run(t, root, "spec", "new", "health-check"); code != 0 {
		t.Fatalf("spec new exited %d: %s", code, stderr)
	}
	specPath := activeSpecPath(t, root)
	if err := os.WriteFile(specPath, []byte(aValidSpec), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := run(t, root, "spec", "trace")
	if code != 1 {
		t.Fatalf("the trace should fail, got exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "MISSING") {
		t.Errorf("the trace does not report the missing test: %q", stdout)
	}
}

func TestTraceRecordsTheCheck(t *testing.T) {
	root := repo(t)

	if _, stderr, code := run(t, root, "spec", "new", "health-check"); code != 0 {
		t.Fatalf("spec new exited %d: %s", code, stderr)
	}
	specPath := activeSpecPath(t, root)
	if err := os.WriteFile(specPath, []byte(aValidSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, code := run(t, root, "spec", "trace"); code != 1 {
		t.Fatalf("the trace should fail, got exit %d", code)
	}

	store, _ := hostStore(root)
	session := store.ReadSession()
	if len(session.Checks) != 1 {
		t.Fatalf("got %d recorded checks, want 1", len(session.Checks))
	}
	if session.Checks[0].Label != "trace" {
		t.Errorf("the check is labelled %q", session.Checks[0].Label)
	}
	if session.Checks[0].ExitCode != 1 {
		t.Errorf("the failed check recorded exit %d", session.Checks[0].ExitCode)
	}
}
