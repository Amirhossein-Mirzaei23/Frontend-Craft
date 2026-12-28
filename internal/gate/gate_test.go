package gate

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/amirtlbyn/frontend-craft/internal/lens"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// newRepo returns a store in a temporary host repository.
func newRepo(t *testing.T) (*state.Store, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	store := state.New(root)
	if err := store.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	return store, root
}

// writeSpec writes a spec.md with a route, and returns its path.
func writeSpec(t *testing.T, store *state.Store, name, route string) string {
	t.Helper()
	dir := filepath.Join(store.SpecsDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf(`# SPEC: Test

Key: TST · Route: %s · Risk: low

## Problem

A test.

## Acceptance criteria

| ID | Criterion | Class | Failure it catches |
|---|---|---|---|
| TST-1 | WHEN the page opens THEN it SHALL show the list. | BUSINESS RULE | an empty page |
`, route)

	path := filepath.Join(dir, "spec.md")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeScenarios writes a scenarios.md and returns its path.
func writeScenarios(t *testing.T, store *state.Store, name string) string {
	t.Helper()
	path := filepath.Join(store.SpecsDir(), name, "scenarios.md")
	content := "## TST-1\n\nGiven a page\nWhen it opens\nThen it shows the list\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// approveSpec records the developer's approval of the spec.
func approveSpec(t *testing.T, store *state.Store, name, specPath string) {
	t.Helper()
	if err := store.ApproveSpec(name, state.FileDigest(specPath), ""); err != nil {
		t.Fatal(err)
	}
}

// approveScenarios records the developer's approval of the scenarios.
func approveScenarios(t *testing.T, store *state.Store, name, scenariosPath, specPath string) {
	t.Helper()
	if err := store.ApproveScenarios(name, state.FileDigest(scenariosPath), state.FileDigest(specPath), ""); err != nil {
		t.Fatal(err)
	}
}

// TestGateIsShutWithoutAnApproval is the no-false-allow direction: a spec
// that nobody approved closes the gate.
func TestGateIsShutWithoutAnApproval(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	writeSpec(t, store, name, RouteTask)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}

	gate := Open(store, root)

	if !gate.State.SourceShut() {
		t.Error("the source gate is open, want shut: the spec is not approved")
	}
	if !gate.State.TestShut() {
		t.Error("the test gate is open, want shut: the scenarios are not approved")
	}
}

// TestGateIsOpenWithoutASpec checks the other side: a repository with no
// spec has no gate, so ordinary work is not blocked.
func TestGateIsOpenWithoutASpec(t *testing.T) {
	store, root := newRepo(t)

	gate := Open(store, root)

	if gate.State.Shut() {
		t.Errorf("the gate is shut, want open: there is no spec to enforce")
	}
	if gate.State.HasSpec {
		t.Error("the state says there is a spec, want none")
	}
}

// TestApprovedSpecOpensTheSourceGate checks that the approval opens the
// source gate and only the source gate.
func TestApprovedSpecOpensTheSourceGate(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	specPath := writeSpec(t, store, name, RouteTask)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}
	approveSpec(t, store, name, specPath)

	gate := Open(store, root)

	if gate.State.SourceShut() {
		t.Error("the source gate is shut, want open: the spec is approved")
	}
	if !gate.State.TestShut() {
		t.Error("the test gate is open, want shut: the scenarios are not approved")
	}
}

// TestApprovedScenariosOpenTheTestGate checks the second approval.
func TestApprovedScenariosOpenTheTestGate(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	specPath := writeSpec(t, store, name, RouteTask)
	scenariosPath := writeScenarios(t, store, name)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}
	approveSpec(t, store, name, specPath)
	approveScenarios(t, store, name, scenariosPath, specPath)

	gate := Open(store, root)

	if gate.State.Shut() {
		t.Error("the gate is shut, want open: both approvals are in")
	}
}

// TestEditingTheSpecShutsTheGateAgain checks the staleness rule: the
// approval covered the bytes, so a change closes the gate.
func TestEditingTheSpecShutsTheGateAgain(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	specPath := writeSpec(t, store, name, RouteTask)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}
	approveSpec(t, store, name, specPath)

	// The developer edits the spec after the approval.
	data, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, append(data, []byte("\nOne more thing.\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	gate := Open(store, root)

	if !gate.State.SourceShut() {
		t.Error("the source gate is open, want shut: the spec changed after the approval")
	}
}

// TestEditingTheSpecShutsTheScenariosGateToo checks that the scenarios
// approval carries the spec's digest.
func TestEditingTheSpecShutsTheScenariosGateToo(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	specPath := writeSpec(t, store, name, RouteTask)
	scenariosPath := writeScenarios(t, store, name)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}
	approveSpec(t, store, name, specPath)
	approveScenarios(t, store, name, scenariosPath, specPath)

	data, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, append(data, []byte("\nOne more thing.\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	gate := Open(store, root)

	if !gate.State.TestShut() {
		t.Error("the test gate is open, want shut: the scenarios were written against another spec")
	}
}

// TestQuickRouteHasNoGate checks that an approved quick spec carries no
// gate: a quick request has no rule, so it has no spec to enforce.
//
// The quick route of an *unapproved* spec is not trusted — the agent wrote
// that file — so it keeps the strict default. That is the rule
// TestUnapprovedSpecCannotOpenTheGate covers.
func TestQuickRouteHasNoGate(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	specPath := writeSpec(t, store, name, RouteQuick)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}
	approveSpec(t, store, name, specPath)

	gate := Open(store, root)

	if gate.State.Shut() {
		t.Error("the gate is shut, want open: the approved route is quick")
	}
	if gate.State.Route != RouteQuick {
		t.Errorf("the route is %q, want quick", gate.State.Route)
	}
}

// TestUnapprovedSpecCannotOpenTheGate checks that the agent cannot open the
// gate by writing the route into the spec it wrote itself.
func TestUnapprovedSpecCannotOpenTheGate(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	writeSpec(t, store, name, RouteQuick)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}

	gate := Open(store, root)

	if !gate.State.SourceShut() {
		t.Error("the source gate is open, want shut: an unapproved spec's route is not trusted")
	}
}

// TestRemovingThePointerDoesNotOpenTheGate checks that deleting ACTIVE is
// not a way out.
func TestRemovingThePointerDoesNotOpenTheGate(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	writeSpec(t, store, name, RouteTask)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(store.ActivePath()); err != nil {
		t.Fatal(err)
	}

	gate := Open(store, root)

	if !gate.State.SourceShut() {
		t.Error("the source gate is open, want shut: a spec directory is still there")
	}
}

// TestClassifyPath covers the source and test classification.
func TestClassifyPath(t *testing.T) {
	cases := []struct {
		path string
		want Kind
	}{
		{"src/components/Button.tsx", KindSource},
		{"app/pages/index.vue", KindSource},
		{"assets/styles/main.css", KindSource},
		{"src/components/Button.test.tsx", KindTest},
		{"src/components/Button.spec.ts", KindTest},
		{"tests/helpers/util.py", KindTest},
		{"e2e/health.spec.ts", KindTest},
		{"__tests__/render.tsx", KindTest},
		{"test_health.py", KindTest},
		{"README.md", KindOther},
		{"package.json", KindOther},
		{"pnpm-lock.yaml", KindOther},
		{".claude/fe/specs/2026-01-01-x/spec.md", KindPlugin},
		{".claude/fe/state/approval.json", KindPlugin},
		{"", KindOther},
	}

	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			if got := ClassifyPath(c.path); got != c.want {
				t.Errorf("%s is a %s file, want %s", c.path, got, c.want)
			}
		})
	}
}

// TestCheckWriteBothDirections is the two-sided test of the file gate: a
// source file is refused while the gate is shut and allowed once the spec is
// approved, and a test file waits for the second approval.
func TestCheckWriteBothDirections(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	specPath := writeSpec(t, store, name, RouteTask)
	scenariosPath := writeScenarios(t, store, name)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}

	gate := Open(store, root)

	if decision := gate.CheckWrite(filepath.Join(root, "src", "Button.tsx")); decision.Allowed() {
		t.Error("the source file was allowed, want refused: the spec is not approved")
	}
	if decision := gate.CheckWrite(filepath.Join(root, "tests", "Button.test.ts")); decision.Allowed() {
		t.Error("the test file was allowed, want refused: the scenarios are not approved")
	}
	if decision := gate.CheckWrite(filepath.Join(root, "README.md")); !decision.Allowed() {
		t.Errorf("the documentation was refused: %s", decision.Reason)
	}
	if decision := gate.CheckWrite(filepath.Join(root, ".claude", "fe", "specs", name, "spec.md")); !decision.Allowed() {
		t.Errorf("the spec file was refused: %s", decision.Reason)
	}

	approveSpec(t, store, name, specPath)
	gate = Open(store, root)

	if decision := gate.CheckWrite(filepath.Join(root, "src", "Button.tsx")); !decision.Allowed() {
		t.Errorf("the source file was refused after the approval: %s", decision.Reason)
	}
	if decision := gate.CheckWrite(filepath.Join(root, "tests", "Button.test.ts")); decision.Allowed() {
		t.Error("the test file was allowed, want refused: the scenarios are not approved")
	}

	approveScenarios(t, store, name, scenariosPath, specPath)
	gate = Open(store, root)

	if decision := gate.CheckWrite(filepath.Join(root, "tests", "Button.test.ts")); !decision.Allowed() {
		t.Errorf("the test file was refused after both approvals: %s", decision.Reason)
	}
}

// TestCheckBashBothDirections is the two-sided test of the shell gate.
//
// The plan's own example: "npm test must not be blocked" (PLAN.md §6.4).
func TestCheckBashBothDirections(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	writeSpec(t, store, name, RouteTask)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}

	gate := Open(store, root)

	allowed := []string{
		"npm test",
		"npm run lint",
		"ls -la",
		"git status",
		"cat package.json",
		"vitest run",
	}
	for _, command := range allowed {
		t.Run("allowed: "+command, func(t *testing.T) {
			if decision := gate.CheckBash(command); !decision.Allowed() {
				t.Errorf("the command was refused: %s", decision.Reason)
			}
		})
	}

	refused := []string{
		"rm src/Button.tsx",
		"echo x > src/Button.tsx",
		"sed -i 's/a/b/' src/Button.tsx",
		"git checkout -- src/Button.tsx",
		"npm install",
		"node -e \"require('fs').writeFileSync('src/Button.tsx', 'x')\"",
		"rm 'unclosed",
	}
	for _, command := range refused {
		t.Run("refused: "+command, func(t *testing.T) {
			if decision := gate.CheckBash(command); decision.Allowed() {
				t.Errorf("the command was allowed, want refused")
			}
		})
	}
}

// TestCheckBashAllowsWhenTheGateIsOpen checks that an open gate does not
// refuse anything: the scanner is a gate, not a linter.
func TestCheckBashAllowsWhenTheGateIsOpen(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	specPath := writeSpec(t, store, name, RouteTask)
	scenariosPath := writeScenarios(t, store, name)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}
	approveSpec(t, store, name, specPath)
	approveScenarios(t, store, name, scenariosPath, specPath)

	gate := Open(store, root)

	for _, command := range []string{"rm src/Button.tsx", "npm install", "rm 'unclosed"} {
		if decision := gate.CheckBash(command); !decision.Allowed() {
			t.Errorf("%q was refused while the gate was open: %s", command, decision.Reason)
		}
	}
}

// TestCheckBashAllowlistEscape checks the way out the plan describes: the
// developer allowlists a command in .claude/fe/config.json.
func TestCheckBashAllowlistEscape(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	writeSpec(t, store, name, RouteTask)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}

	config := filepath.Join(root, ".claude", "fe", ConfigFile)
	content := `{ "allow_commands": ["docker", "docker build"] }`
	if err := os.WriteFile(config, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	gate := Open(store, root)

	if decision := gate.CheckBash("docker build ."); !decision.Allowed() {
		t.Errorf("the allowlisted command was refused: %s", decision.Reason)
	}
	if decision := gate.CheckBash("rm src/Button.tsx"); decision.Allowed() {
		t.Error("a command that is not on the allowlist was allowed")
	}
}

// TestBrokenConfigFailsClosed checks that a configuration file that cannot
// be read does not open the gate.
func TestBrokenConfigFailsClosed(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	writeSpec(t, store, name, RouteTask)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}

	config := filepath.Join(root, ".claude", "fe", ConfigFile)
	if err := os.WriteFile(config, []byte("{ this is not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	gate := Open(store, root)

	if decision := gate.CheckBash("docker build ."); decision.Allowed() {
		t.Error("a broken configuration opened the gate")
	}
}

// TestWriteOutsideTheRepositoryIsAllowed checks that the gate governs the
// repository and not the machine.
func TestWriteOutsideTheRepositoryIsAllowed(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	writeSpec(t, store, name, RouteTask)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}

	gate := Open(store, root)

	if decision := gate.CheckWrite("/tmp/somewhere/else/Button.tsx"); !decision.Allowed() {
		t.Errorf("a file outside the repository was refused: %s", decision.Reason)
	}
	if decision := gate.CheckBash("echo x > /tmp/scratch.log"); !decision.Allowed() {
		t.Errorf("a write outside the repository was refused: %s", decision.Reason)
	}
}

// TestDenyReasonNamesTheCommandAndTheWayOut checks that the deny message is
// actionable: it names the command and says how to allow it.
func TestDenyReasonNamesTheCommandAndTheWayOut(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	writeSpec(t, store, name, RouteTask)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}

	gate := Open(store, root)

	decision := gate.CheckBash("npm install")
	if decision.Allowed() {
		t.Fatal("the command was allowed")
	}
	for _, want := range []string{"npm install", "allow_commands", "frontend-craft approve"} {
		if !contains(decision.Reason, want) {
			t.Errorf("the reason does not mention %q:\n%s", want, decision.Reason)
		}
	}
}

// contains reports whether a text holds a fragment.
func contains(text, fragment string) bool {
	return len(fragment) > 0 && len(text) >= len(fragment) &&
		(indexOf(text, fragment) >= 0)
}

// indexOf returns the place of a fragment in a text, or -1.
func indexOf(text, fragment string) int {
	for i := 0; i+len(fragment) <= len(text); i++ {
		if text[i:i+len(fragment)] == fragment {
			return i
		}
	}
	return -1
}

func TestGateBRejectsStaleWorkBinding(t *testing.T) {
	floor := &lens.Floor{Paths: []lens.PathChange{{Path: "src/App.ts"}}, Lenses: []lens.Name{lens.Style}}
	spawn := state.Spawn{ID: "call-1", Agent: state.AgentReviewer, SessionID: "session-1", Completed: true, ResultID: "result-1", At: state.Now(), CompletedAt: state.Now(), TranscriptSHA256: "transcript-hash", ReviewContentSHA256: state.ReviewContentDigest([]string{"style"}, nil, "")}
	review := state.Review{SessionID: "session-1", SpawnID: "call-1", ResultID: "result-1", ReviewContentSHA256: state.ReviewContentDigest([]string{"style"}, nil, ""), Lenses: []string{"style"}, Spec: "spec", SpecDigest: "spec-a", ScenariosDigest: "sc-a", Base: "base", FloorDigest: "floor", WorkDigest: "work-a", At: state.Now()}
	binding := ReviewBinding{SessionID: "session-1", Spec: "spec", SpecDigest: "spec-a", ScenariosDigest: "sc-a", Base: "base", FloorDigest: "floor", WorkDigest: "work-b"}
	result := EvaluateGateB(floor, []state.Review{review}, []state.Spawn{spawn}, nil, "session-1", binding)
	if result.OK {
		t.Fatal("stale work binding made Gate B pass")
	}
	if result.Rounds != 0 {
		t.Fatalf("stale review counted as current: %d rounds", result.Rounds)
	}
}

func TestCheckWriteResolvesSymlinkAlias(t *testing.T) {
	store, root := newRepo(t)
	name := "2026-01-01-test"
	_ = writeSpec(t, store, name, RouteTask)
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}
	aliasDir := filepath.Join(root, "alias")
	if err := os.Symlink(root, aliasDir); err != nil {
		t.Fatal(err)
	}
	gate := Open(store, root)
	if decision := gate.CheckWrite(filepath.Join(aliasDir, "src", "App.tsx")); decision.Allowed() {
		t.Fatal("symlink alias to source was allowed while the gate was shut")
	}
}
