package tests

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/amirtlbyn/frontend-craft/internal/cli"
	"github.com/amirtlbyn/frontend-craft/internal/gate"
	"github.com/amirtlbyn/frontend-craft/internal/lens"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

func runInRepo(t *testing.T, root string, args ...string) int {
	t.Helper()
	var out, errOut bytes.Buffer
	args = append(args, "--cwd", root)
	return cli.Run(args, &out, &errOut)
}

// TestSyntheticTaskWorkflow proves the evidence chain rather than only testing
// individual parsers: the source/test gates, check recorder, trace, reviewer
// spawn, lens coverage, and both gate evaluators must agree.
func TestSyntheticTaskWorkflow(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code := runInRepo(t, root, "spec", "new", "health-page"); code != 0 {
		t.Fatalf("spec new: %d", code)
	}
	store := state.New(root)
	dir := store.ActiveSpecDir()
	specText := "# SPEC: Health page\n\nKey: HLP · Route: task · Risk: low\n\n## Acceptance criteria\n\n| ID | Criterion | Class | Failure it catches |\n|---|---|---|---|\n| HLP-1 | WHEN healthy THE page SHALL render ok. | BUSINESS RULE | blank page |\n\n## Open questions\n\n| Question | Options | Decision |\n|---|---|---|\n"
	if err := os.WriteFile(filepath.Join(dir, "spec.md"), []byte(specText), 0o644); err != nil {
		t.Fatal(err)
	}
	before := gate.Open(store, root)
	if d := before.CheckWrite("src/page.tsx"); !d.Deny {
		t.Fatal("source write was allowed before spec approval")
	}
	if code := runInRepo(t, root, "approve"); code != 0 {
		t.Fatalf("approve: %d", code)
	}
	if err := os.WriteFile(filepath.Join(dir, "scenarios.md"), []byte("# Scenarios\n\n## HLP-1\n\nGiven health\nWhen loaded\nThen ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	afterSpec := gate.Open(store, root)
	if d := afterSpec.CheckWrite("tests/page_test.ts"); !d.Deny {
		t.Fatal("test write was allowed before scenarios approval")
	}
	if code := runInRepo(t, root, "approve", "--scenarios"); code != 0 {
		t.Fatalf("approve scenarios: %d", code)
	}
	if d := gate.Open(store, root).CheckWrite("src/page.tsx"); d.Deny {
		t.Fatalf("source remained blocked: %s", d.Reason)
	}
	if d := gate.Open(store, root).CheckWrite("tests/page_test.ts"); d.Deny {
		t.Fatalf("test remained blocked: %s", d.Reason)
	}

	if err := os.MkdirAll(filepath.Join(root, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tests", "page_test.ts"), []byte("it('HLP-1: renders ok', () => {})\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runInRepo(t, root, "spec", "trace"); code != 0 {
		t.Fatalf("trace: %d", code)
	}
	for _, label := range []string{"tests", "types", "lint", "format"} {
		if code := runInRepo(t, root, "check", "--label", label, "--", "true"); code != 0 {
			t.Fatalf("check %s: %d", label, code)
		}
	}
	sessionForWork := store.ReadSession()
	sessionForWork.Route, sessionForWork.Spec, sessionForWork.SessionID = "task", store.ActiveSpecName(), "synthetic"
	sessionForWork.StartedAt = state.Now()
	if err := store.WriteSession(sessionForWork); err != nil {
		t.Fatal(err)
	}
	completedAt := state.Now()
	contentDigest := state.ReviewContentDigest([]string{"spec"}, nil, "")
	floor := &lens.Floor{Paths: []lens.PathChange{{Path: "src/page.tsx"}}, Lenses: []lens.Name{lens.Spec}}
	floorBytes, _ := json.Marshal(floor)
	binding := gate.ReviewBinding{
		SessionID: "synthetic", Spec: store.ActiveSpecName(),
		SpecDigest:      state.FileDigest(filepath.Join(store.SpecsDir(), store.ActiveSpecName(), "spec.md")),
		ScenariosDigest: state.FileDigest(filepath.Join(store.SpecsDir(), store.ActiveSpecName(), "scenarios.md")),
		FloorDigest:     state.Digest(floorBytes), WorkDigest: state.CurrentWorkDigest(root, ""),
	}
	if err := store.AddSpawn(state.Spawn{ID: "review-1", Agent: state.AgentReviewer, SessionID: "synthetic", At: completedAt, Completed: true, CompletedAt: completedAt, ResultID: "result-1", TranscriptSHA256: "transcript-hash", ReviewContentSHA256: contentDigest}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddReview(state.Review{SessionID: "synthetic", Agent: state.AgentReviewer, Lenses: []string{"spec"}, At: state.Now(), SpawnID: "review-1", ResultID: "result-1", TranscriptSHA256: "transcript-hash", ReviewContentSHA256: contentDigest, Spec: binding.Spec, SpecDigest: binding.SpecDigest, ScenariosDigest: binding.ScenariosDigest, Base: binding.Base, FloorDigest: binding.FloorDigest, WorkDigest: binding.WorkDigest}); err != nil {
		t.Fatal(err)
	}
	trace, ok := store.ReadTrace()
	if !ok || len(trace.Missing) != 0 {
		t.Fatalf("trace evidence missing: %#v", trace)
	}
	session := store.ReadSession()
	required := []gate.RequiredCheck{}
	for _, label := range []string{"tests", "types", "lint", "format"} {
		required = append(required, gate.RequiredCheck{Group: label, Command: "true", Resolved: true})
	}
	withoutEvidence := session
	withoutEvidence.Checks = nil
	if result := gate.EvaluateGateA(withoutEvidence, store.ActiveSpecName(), trace, true, required, time.Now().Add(-time.Hour)); result.OK {
		t.Fatal("Gate A became green without recorded checks")
	}
	gateA := gate.EvaluateGateA(session, store.ActiveSpecName(), trace, true, required, time.Now().Add(-time.Hour))
	if !gateA.OK {
		t.Fatalf("Gate A did not become green: %#v", gateA.Reasons)
	}
	if result := gate.EvaluateGateB(floor, nil, nil, nil, "synthetic"); result.OK {
		t.Fatal("Gate B became green without a review or reviewer spawn")
	}
	gateB := gate.EvaluateGateB(floor, store.Reviews(), store.Spawns(), nil, "synthetic", binding)
	if !gateB.OK {
		t.Fatalf("Gate B did not become green: %#v", gateB.Reasons)
	}
}
