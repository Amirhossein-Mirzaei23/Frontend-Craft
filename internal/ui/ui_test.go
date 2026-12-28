package ui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/amirtlbyn/frontend-craft/internal/state"
)

func pluginRootForTest(t *testing.T) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(cwd, "..", ".."))
}

func TestBuildEmptyRepositoryIsNeutralAndDeterministic(t *testing.T) {
	root := t.TempDir()
	before := files(t, root)
	first, err := Build(root, pluginRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	second, err := Build(root, pluginRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("ui model changed between read-only builds")
	}
	if first.Schema != Schema || first.ActiveSpec != nil || first.CostPerAgent != nil {
		t.Fatalf("unexpected neutral model: %+v", first)
	}
	data, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Model
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if after := files(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("Build wrote files: before=%v after=%v", before, after)
	}
}

func TestBuildExposesSpecCriteriaAndTrace(t *testing.T) {
	root := t.TempDir()
	store := state.New(root)
	name := "2026-12-06-cart"
	dir := filepath.Join(store.SpecsDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(store.SpecsDir(), "ACTIVE"), name+"\n")
	write(t, filepath.Join(dir, "spec.md"), "# SPEC: Cart\n\nKey: CART\nRoute: task\nRisk: low\nCreated: 2026-12-06\n\n## Acceptance criteria\n\n| ID | Criterion | Class | Failure |\n| --- | --- | --- | --- |\n| CART-1 | The cart renders. | UI | blank |\n")
	write(t, filepath.Join(dir, "scenarios.md"), "# Scenarios\n")
	if err := store.WriteTrace(state.TraceSnapshot{Spec: name, Criteria: map[string][]string{"CART-1": {"test/cart.test.ts::CART-1"}}}); err != nil {
		t.Fatal(err)
	}
	model, err := Build(root, pluginRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	if model.ActiveSpec == nil || model.ActiveSpec.Route != "task" {
		t.Fatalf("missing spec route: %+v", model.ActiveSpec)
	}
	if len(model.ActiveSpec.Criteria) != 1 || model.ActiveSpec.Criteria[0].Trace != "passed" {
		t.Fatalf("missing criterion trace: %+v", model.ActiveSpec.Criteria)
	}
	if model.Scenarios.State != string(state.SpecNotApproved) {
		t.Fatalf("scenario state: %+v", model.Scenarios)
	}
	if model.CostPerAgent != nil {
		t.Fatal("cost should be unknown")
	}
}

func TestBuildReflectsGateEvidenceAndReviewerSpawn(t *testing.T) {
	root := t.TempDir()
	git := exec.Command("git", "init", "-q", root)
	if output, err := git.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	write(t, filepath.Join(root, "package.json"), `{"dependencies":{"react":"1","eslint":"1"},"scripts":{"test":"test","typecheck":"types","lint":"lint","format:check":"format"}}`)
	write(t, filepath.Join(root, "package-lock.json"), `{}`)
	write(t, filepath.Join(root, "src/components/Button.tsx"), "export const Button = () => null\n")
	store := state.New(root)
	name := "2026-12-06-button"
	dir := filepath.Join(store.SpecsDir(), name)
	write(t, filepath.Join(store.SpecsDir(), "ACTIVE"), name+"\n")
	write(t, filepath.Join(dir, "spec.md"), "# SPEC: Button\n\nKey: BTN\nRoute: task\nRisk: low\n\n## Acceptance criteria\n\n| ID | Criterion | Class | Failure |\n| --- | --- | --- | --- |\n| BTN-1 | The button renders. | UI | blank |\n")
	write(t, filepath.Join(dir, "scenarios.md"), "# Scenarios\n")
	at := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	if err := store.WriteTrace(state.TraceSnapshot{Spec: name, At: at, Criteria: map[string][]string{"BTN-1": {"button_test.ts::BTN-1"}}}); err != nil {
		t.Fatal(err)
	}
	checks := []state.Check{{Label: "tests", Command: "npm test", ExitCode: 0, At: at}, {Label: "types", Command: "npm run typecheck", ExitCode: 0, At: at}, {Label: "lint", Command: "npm run lint", ExitCode: 0, At: at}, {Label: "format", Command: "npm run format:check", ExitCode: 0, At: at}}
	if err := store.WriteSession(state.Session{SessionID: "s-1", Route: "task", Spec: name, Checks: checks}); err != nil {
		t.Fatal(err)
	}
	spawnAt := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	if err := store.AddSpawn(state.Spawn{ID: "spawn-1", Agent: state.AgentReviewer, SessionID: "s-1", At: spawnAt, Completed: true, ResultID: "result-1", CompletedAt: spawnAt, TranscriptSHA256: "transcript-hash", ReviewContentSHA256: state.ReviewContentDigest([]string{"spec", "style", "component", "accessibility"}, nil, "")}); err != nil {
		t.Fatal(err)
	}
	context, err := contextFor(root, pluginRootForTest(t), "low", "")
	if err != nil {
		t.Fatal(err)
	}
	binding := currentReviewBinding(root, store, state.Session{SessionID: "s-1", Spec: name}, context.floor)
	if err := store.AddReview(state.Review{SessionID: "s-1", Agent: state.AgentReviewer, At: at, Lenses: []string{"spec", "style", "component", "accessibility"}, SpawnID: "spawn-1", ResultID: "result-1", ReviewContentSHA256: state.ReviewContentDigest([]string{"spec", "style", "component", "accessibility"}, nil, ""), Spec: binding.Spec, SpecDigest: binding.SpecDigest, ScenariosDigest: binding.ScenariosDigest, Base: binding.Base, FloorDigest: binding.FloorDigest, WorkDigest: binding.WorkDigest}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddReview(state.Review{SessionID: "s-1", Agent: state.AgentReviewer, At: at, Lenses: []string{"spec"}, SpawnID: "spawn-1", ResultID: "different-result", ReviewContentSHA256: state.ReviewContentDigest([]string{"spec"}, nil, ""), Spec: binding.Spec, SpecDigest: binding.SpecDigest, ScenariosDigest: binding.ScenariosDigest, Base: binding.Base, FloorDigest: binding.FloorDigest, WorkDigest: binding.WorkDigest}); err != nil {
		t.Fatal(err)
	}
	model, err := Build(root, pluginRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	if model.GateA.Status != "passed" || len(model.GateA.Checks) != 4 {
		t.Fatalf("gate A evidence: %+v", model.GateA)
	}
	if model.GateB.Status != "passed" || len(model.GateB.ReviewerSpawns) != 1 {
		t.Fatalf("gate B evidence: %+v", model.GateB)
	}
	if len(model.GateB.ReviewRounds) != 2 || model.GateB.ReviewRounds[0].Status != "passed" || model.GateB.ReviewRounds[1].Status != "stale" {
		t.Fatalf("review round statuses: %+v", model.GateB.ReviewRounds)
	}
	if err := store.UpsertFinding(state.Finding{ID: "F-1", Lens: "component", Severity: state.SeverityHigh, Status: state.FindingConfirmed, Title: "broken button contract"}); err != nil {
		t.Fatal(err)
	}
	model, err = Build(root, pluginRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(model.GateB.BlockingFindings) != 1 || model.GateB.Status != "blocked" {
		t.Fatalf("blocking finding evidence: %+v", model.GateB)
	}
	if err := os.Remove(store.StatePath(state.SpawnsFile)); err != nil {
		t.Fatal(err)
	}
	model, err = Build(root, pluginRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	if model.GateB.Status != "blocked" || !strings.Contains(strings.Join(model.GateB.Reasons, "\n"), "no reviewer subagent") {
		t.Fatalf("missing reviewer spawn was not blocked: %+v", model.GateB)
	}
	if err := store.WriteSession(state.Session{SessionID: "s-1", Route: "task", Spec: name, Checks: append(checks[:3], state.Check{Label: "format", Command: "npm run format:check", ExitCode: 1, At: at})}); err != nil {
		t.Fatal(err)
	}
	model, err = Build(root, pluginRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	if model.GateA.Checks[3].Status != "failed" || model.GateA.Status != "blocked" {
		t.Fatalf("failed check evidence: %+v", model.GateA)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
func files(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			rel, _ := filepath.Rel(root, path)
			out = append(out, rel)
		}
		return nil
	})
	return out
}
