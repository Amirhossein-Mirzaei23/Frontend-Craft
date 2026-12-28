package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// gateFixture is a repository with an approved spec and a changed file.
//
// It is the smallest session the gates have something to say about: a Next.js
// repository, an approved task spec, and an untracked component.
type gateFixture struct {
	root     string
	store    *state.Store
	specName string
}

// newGateFixture builds the fixture and records everything a green session
// needs.
func newGateFixture(t *testing.T) *gateFixture {
	t.Helper()

	root := gitInit(t)
	store := state.New(root)
	if err := store.EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	writeFixtureFile(t, root, "package.json", `{
  "name": "app",
  "scripts": {"test": "vitest run", "typecheck": "tsc --noEmit"},
  "dependencies": {"next": "15.0.0"},
  "devDependencies": {"eslint": "9.0.0", "prettier": "3.0.0"}
}`)
	writeFixtureFile(t, root, "package-lock.json", "{}")
	writeFixtureFile(t, root, "next.config.js", "export default {}\n")
	writeFixtureFile(t, root, "components/ui/Button.tsx", "export const Button = () => null\n")

	name, specPath := writeTheSpecWithRisk(t, store, "task", "low")
	approveTheSpec(t, store, name, specPath)
	approveTheScenarios(t, store, name)

	if err := store.WriteSession(state.Session{
		Route:             "task",
		SessionID:         "session-1",
		StartedAt:         state.Now(),
		CheckpointCommand: "npm test",
	}); err != nil {
		t.Fatal(err)
	}

	fixture := &gateFixture{root: root, store: store, specName: name}
	fixture.recordChecks()
	fixture.recordTrace()
	fixture.recordReview()
	return fixture
}

// recordChecks records the required checks of the pack, green.
func (f *gateFixture) recordChecks() {
	for _, check := range []struct{ label, command string }{
		{"tests", "npm test"},
		{"types", "npm run typecheck"},
		{"lint", "npm exec eslint ."},
		{"format", "npm exec prettier --check ."},
		{"checkpoint", "npm test"},
	} {
		if err := f.store.RecordCheck(check.command, 0, check.label); err != nil {
			panic(err)
		}
	}
}

// recordTrace records a green criterion trace.
func (f *gateFixture) recordTrace() {
	if err := f.store.WriteTrace(state.TraceSnapshot{
		Spec:     f.specName,
		Scope:    "all criteria",
		At:       state.Now(),
		Criteria: map[string][]string{"TST-1": {"tests/Button.test.tsx"}},
	}); err != nil {
		panic(err)
	}
}

// recordReview records a reviewer spawn and the round it produced.
func (f *gateFixture) recordReview() {
	if err := f.store.AddSpawn(state.Spawn{
		ID: "call-1", Agent: "reviewer", Model: "sonnet", SessionID: "session-1",
		At: state.Now(), Completed: true, ResultID: "result-1", CompletedAt: state.Now(),
		TranscriptSHA256: "transcript-hash", ReviewContentSHA256: state.ReviewContentDigest([]string{"spec", "style", "component", "accessibility"}, nil, ""),
	}); err != nil {
		panic(err)
	}
	floor, err := computeLensFloor(f.root)
	if err != nil {
		panic(err)
	}
	binding := currentReviewBinding(f.root, f.store, floor)
	if err := f.store.AddReview(state.Review{
		SessionID: "session-1", Agent: "reviewer",
		Lenses: []string{"spec", "style", "component", "accessibility"}, At: state.Now(),
		SpawnID: "call-1", ResultID: "result-1", TranscriptSHA256: "transcript-hash",
		ReviewContentSHA256: state.ReviewContentDigest([]string{"spec", "style", "component", "accessibility"}, nil, ""), Spec: binding.Spec,
		SpecDigest: binding.SpecDigest, ScenariosDigest: binding.ScenariosDigest,
		Base: binding.Base, FloorDigest: binding.FloorDigest, WorkDigest: binding.WorkDigest,
	}); err != nil {
		panic(err)
	}
}

// approveTheScenarios records the developer's approval of the scenarios.
func approveTheScenarios(t *testing.T, store *state.Store, name string) {
	t.Helper()
	dir := filepath.Join(store.SpecsDir(), name)
	scenarios := state.FileDigest(filepath.Join(dir, "scenarios.md"))
	spec := state.FileDigest(filepath.Join(dir, "spec.md"))
	if err := store.ApproveScenarios(name, scenarios, spec, ""); err != nil {
		t.Fatal(err)
	}
}

// writeFixtureFile writes a file, making its directories.
func writeFixtureFile(t *testing.T, root, path, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// stopPayload builds the payload of a Stop event.
func stopPayload(root string) *hookproto.Payload {
	return &hookproto.Payload{
		SessionID:     "session-1",
		ToolName:      "",
		ToolInput:     json.RawMessage("{}"),
		CWD:           root,
		HookEventName: hookproto.EventStop,
	}
}

// TestVerifyGatesAllowsAGreenSession is the passing case: the checks are
// recorded, the trace is green, the review covered the floor, and no finding
// is waiting for a ruling.
func TestVerifyGatesAllowsAGreenSession(t *testing.T) {
	fixture := newGateFixture(t)

	code, stdout, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 0 {
		t.Fatalf("the session was refused:\nstdout=%s\nstderr=%s", stdout, stderr)
	}
}

// TestVerifyGatesRefusesAMissingReview checks the first requirement of Gate
// B: a review round has to exist.
func TestVerifyGatesRefusesAMissingReview(t *testing.T) {
	fixture := newGateFixture(t)
	if err := state.WriteJSON(fixture.store.StatePath(state.ReviewsFile), []state.Review{}); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 2 {
		t.Fatalf("the session was allowed without a review: %d", code)
	}
	if !strings.Contains(stderr, "no review round is recorded") {
		t.Errorf("the refusal does not name the missing review:\n%s", stderr)
	}
}

// TestVerifyGatesRefusesAnUnrecordedReviewer checks that Gate B cannot be
// faked: a round with no reviewer behind it is not evidence.
func TestVerifyGatesRefusesAnUnrecordedReviewer(t *testing.T) {
	fixture := newGateFixture(t)
	if err := state.WriteJSON(fixture.store.StatePath(state.SpawnsFile), map[string][]state.Spawn{}); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 2 {
		t.Fatalf("the session was allowed with an unrecorded reviewer: %d", code)
	}
	if !strings.Contains(stderr, "no successfully completed reviewer") {
		t.Errorf("the refusal does not name the missing reviewer:\n%s", stderr)
	}
}

// TestVerifyGatesRefusesAnIncompleteLensCoverage checks the second
// requirement: the lenses that ran have to cover the floor.
func TestVerifyGatesRefusesAnIncompleteLensCoverage(t *testing.T) {
	fixture := newGateFixture(t)
	if err := state.WriteJSON(fixture.store.StatePath(state.ReviewsFile), []state.Review{
		{SessionID: "session-1", Agent: "reviewer", Lenses: []string{"spec"}, At: state.Now()},
	}); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 2 {
		t.Fatalf("the session was allowed with an incomplete review: %d", code)
	}
	if !strings.Contains(stderr, "lens floor") {
		t.Errorf("the refusal does not name the lens floor:\n%s", stderr)
	}
	for _, want := range []string{"accessibility", "component", "style"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("the refusal does not name the missing lens %q:\n%s", want, stderr)
		}
	}
}

// TestVerifyGatesRefusesAMissingTrace checks the criterion trace: the
// evidence that every criterion has a test.
func TestVerifyGatesRefusesAMissingTrace(t *testing.T) {
	fixture := newGateFixture(t)
	if err := os.Remove(fixture.store.StatePath(state.TraceFile)); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 2 {
		t.Fatalf("the session was allowed without a trace: %d", code)
	}
	if !strings.Contains(stderr, "criterion trace is not recorded") {
		t.Errorf("the refusal does not name the missing trace:\n%s", stderr)
	}
}

// TestVerifyGatesRefusesAMissingChecks checks the recorded checks: a check
// that was not run is a check that did not happen.
func TestVerifyGatesRefusesAMissingChecks(t *testing.T) {
	fixture := newGateFixture(t)
	if err := fixture.store.WriteSession(state.Session{
		Route:             "task",
		SessionID:         "session-1",
		StartedAt:         state.Now(),
		CheckpointCommand: "npm test",
	}); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 2 {
		t.Fatalf("the session was allowed without the checks: %d", code)
	}
	if !strings.Contains(stderr, "the tests check is not recorded") {
		t.Errorf("the refusal does not name the missing check:\n%s", stderr)
	}
	if !strings.Contains(stderr, "frontend-craft check") {
		t.Errorf("the refusal does not say what to do:\n%s", stderr)
	}
}

// TestVerifyGatesRefusesAnOpenHighFinding checks the third requirement of
// Gate B: a confirmed finding of high severity waits for the developer.
func TestVerifyGatesRefusesAnOpenHighFinding(t *testing.T) {
	fixture := newGateFixture(t)
	finding := state.Finding{ID: "F-1", SessionID: "session-1", Lens: "logic", Severity: state.SeverityHigh, Status: state.FindingConfirmed, Title: "the total is rounded twice"}
	if err := fixture.store.UpsertFinding(finding); err != nil {
		t.Fatal(err)
	}
	reviews := fixture.store.Reviews()
	reviews[0].Findings = []state.Finding{finding}
	if err := state.WriteJSON(fixture.store.StatePath(state.ReviewsFile), reviews); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 2 {
		t.Fatalf("the session was allowed with an open finding: %d", code)
	}
	if !strings.Contains(stderr, "F-1") {
		t.Errorf("the refusal does not name the finding:\n%s", stderr)
	}
	if !strings.Contains(stderr, "not adjudicated") {
		t.Errorf("the refusal does not say what is missing:\n%s", stderr)
	}
	if !strings.Contains(stderr, "review adjudicate") {
		t.Errorf("the refusal does not say what to do:\n%s", stderr)
	}
}

// TestVerifyGatesAllowsAnAdjudicatedFinding is the other direction: once the
// developer has ruled on the finding, the session may end.
func TestVerifyGatesAllowsAnAdjudicatedFinding(t *testing.T) {
	fixture := newGateFixture(t)
	if err := fixture.store.UpsertFinding(state.Finding{
		ID:       "F-1",
		Lens:     "logic",
		Severity: state.SeverityHigh,
		Status:   state.FindingConfirmed,
		Title:    "the total is rounded twice",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.store.Adjudicate("F-1", "accepted", "known rounding rule"); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 0 {
		t.Fatalf("the session was refused after the ruling:\n%s", stderr)
	}
}

// TestVerifyGatesAllowsAnUnapprovedSpec checks that the gate does not block
// the session that is waiting for the developer: with no approved spec, no
// work may legitimately have happened.
func TestVerifyGatesAllowsAnUnapprovedSpec(t *testing.T) {
	fixture := newGateFixture(t)
	if err := os.Remove(fixture.store.StatePath(state.ApprovalFile)); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 0 {
		t.Fatalf("the session was refused while the spec was unapproved: %d %s", code, stderr)
	}
}

// TestVerifyGatesAllowsWhenNothingChanged checks the quiet case: a diff
// with nothing in it has nothing to review, so no review round is required.
func TestVerifyGatesAllowsWhenNothingChanged(t *testing.T) {
	fixture := newGateFixture(t)

	for _, path := range []string{
		"components/ui/Button.tsx", "package.json", "package-lock.json", "next.config.js",
	} {
		if err := os.Remove(filepath.Join(fixture.root, filepath.FromSlash(path))); err != nil {
			t.Fatal(err)
		}
	}

	code, _, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 0 {
		t.Fatalf("the session was refused with nothing changed: %d %s", code, stderr)
	}
}

// TestVerifyGatesAllowsWhileTheScenariosAreUnapproved checks the other
// waiting session: the agent may not write a test yet, so the trace cannot
// be green, and it has to be able to stop and ask for the approval.
func TestVerifyGatesAllowsWhileTheScenariosAreUnapproved(t *testing.T) {
	fixture := newGateFixture(t)

	if err := os.Remove(fixture.store.StatePath(state.ApprovalFile)); err != nil {
		t.Fatal(err)
	}
	name, specPath := writeTheSpecWithRisk(t, fixture.store, "task", "low")
	approveTheSpec(t, fixture.store, name, specPath)

	code, _, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 0 {
		t.Fatalf("the session was refused while the scenarios were unapproved: %d %s", code, stderr)
	}
}

// TestVerifyGatesFailsOpenOnAMalformedPayload is the hard invariant: a hook
// that cannot read its payload allows the stop.
func TestVerifyGatesFailsOpenOnAMalformedPayload(t *testing.T) {
	fixture := newGateFixture(t)

	payload := &hookproto.Payload{
		ToolName:  "",
		ToolInput: json.RawMessage("{not json"),
		CWD:       fixture.root,
	}

	code, _, _ := runTheHook(t, hookVerifyGates, payload)
	if code != 0 {
		t.Errorf("the hook refused a payload it could not read: %d", code)
	}
}

// TestVerifyGatesHonoursTheKillSwitch checks that the human's kill switch
// turns the hook off.
func TestVerifyGatesHonoursTheKillSwitch(t *testing.T) {
	fixture := newGateFixture(t)
	t.Setenv("CRAFT_FRONTEND_HOOKS", "off")

	if err := os.Remove(fixture.store.StatePath(state.TraceFile)); err != nil {
		t.Fatal(err)
	}

	code, _, _ := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 0 {
		t.Fatalf("the kill switch did not turn the hook off: %d", code)
	}
}

// TestVerifyGatesRefusesAnUnrestoredViolation keeps the promise Phase 2 made:
// a file that changed while the gate was shut must be restored before the
// session may stop.
func TestVerifyGatesRefusesAnUnrestoredViolation(t *testing.T) {
	fixture := newGateFixture(t)

	writeFixtureFile(t, fixture.root, "src/Button.tsx", "export const Button = () => null\n")

	snapshot := repoSnapshot{
		ToolUseID: "call-9",
		Root:      fixture.root,
		GateShut:  true,
		Files:     scanRepository(fixture.root),
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.store.WriteSnapshot("call-9", data); err != nil {
		t.Fatal(err)
	}

	writeFixtureFile(t, fixture.root, "src/Button.tsx", "export const Button = () => <button />\n")

	if err := fixture.store.AddViolation(state.Violation{
		ToolUseID: "call-9",
		Command:   "some-command",
		Paths:     []string{"src/Button.tsx"},
		At:        state.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runTheHook(t, hookVerifyGates, stopPayload(fixture.root))
	if code != 2 {
		t.Fatalf("the session was allowed with an unrestored violation: %d", code)
	}
	if !strings.Contains(stderr, "git restore") {
		t.Errorf("the refusal does not carry the restore recipe:\n%s", stderr)
	}
}
