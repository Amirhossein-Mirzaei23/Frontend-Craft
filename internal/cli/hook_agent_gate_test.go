package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// agentPayload builds the payload of an agent spawn.
func agentPayload(root, agent, model string) *hookproto.Payload {
	input := map[string]string{
		"subagent_type": agent,
		"description":   "review the diff",
	}
	if model != "" {
		input["model"] = model
	}
	data, _ := json.Marshal(input)

	return &hookproto.Payload{
		SessionID:     "session-1",
		ToolName:      "Task",
		ToolInput:     data,
		ToolUseID:     "call-1",
		CWD:           root,
		HookEventName: hookproto.EventPreToolUse,
	}
}

// writeTheSpecWithRisk writes a spec.md with a risk of the caller's choosing.
//
// It writes the scenarios too: the scenarios gate is the second gate, and a
// session that is waiting for its approval may not be stopped.
func writeTheSpecWithRisk(t *testing.T, store *state.Store, route, risk string) (string, string) {
	t.Helper()
	name := "2026-01-01-test"
	dir := filepath.Join(store.SpecsDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	content := "# SPEC: Test\n\nKey: TST · Route: " + route + " · Risk: " + risk + "\n\n" +
		"## Acceptance criteria\n\n" +
		"| ID | Criterion | Class | Failure it catches |\n|---|---|---|---|\n" +
		"| TST-1 | WHEN the page opens THEN it SHALL show the list. | BUSINESS RULE | an empty page |\n"

	path := filepath.Join(dir, "spec.md")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	scenarios := "# Scenarios\n\n## TST-1\n\n- GIVEN the list is empty WHEN the page opens THEN it SHALL show the empty state.\n"
	if err := os.WriteFile(filepath.Join(dir, "scenarios.md"), []byte(scenarios), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}
	return name, path
}

// TestAgentGateRecordsTheSpawn is the first half of Gate B's honesty: a
// reviewer that ran is recorded, and the record is what a review round is
// checked against.
func TestAgentGateRecordsTheSpawn(t *testing.T) {
	root, store := newHost(t)

	code, _, stderr := runTheHook(t, hookAgentGate, agentPayload(root, "reviewer", ""))
	if code != 0 {
		t.Fatalf("the spawn was refused: %d %s", code, stderr)
	}

	spawns := store.Spawns()
	if len(spawns) != 1 {
		t.Fatalf("the spawns are %d, want 1", len(spawns))
	}
	if spawns[0].Agent != "reviewer" {
		t.Errorf("the recorded agent is %q, want reviewer", spawns[0].Agent)
	}
	if spawns[0].ID != "call-1" {
		t.Errorf("the recorded call is %q, want call-1", spawns[0].ID)
	}
	if !state.IsReviewer(spawns[0].Agent) {
		t.Errorf("%q is not a reviewer", spawns[0].Agent)
	}
}

func TestAgentGateCompletionRequiresSuccessfulCorrelatedResult(t *testing.T) {
	root, store := newHost(t)
	admission := agentPayload(root, "reviewer", "")
	if code, _, stderr := runTheHook(t, hookAgentGate, admission); code != 0 {
		t.Fatalf("admission refused: %d %s", code, stderr)
	}

	failed := *admission
	failed.HookEventName = hookproto.EventPostToolUseFailure
	failed.ToolError = "cancelled"
	if code, _, stderr := runTheHook(t, hookAgentGateCompletion, &failed); code != 0 {
		t.Fatalf("failed completion denied: %d %s", code, stderr)
	}
	if store.Spawns()[0].Completed {
		t.Fatal("failed completion became evidence")
	}

	success := *admission
	success.HookEventName = hookproto.EventPostToolUse
	success.ToolResult = json.RawMessage(`{"success":true,"result_id":"result-1","review":{"lenses":["spec"],"findings":[]}}`)
	if code, _, stderr := runTheHook(t, hookAgentGateCompletion, &success); code != 0 {
		t.Fatalf("successful completion denied: %d %s", code, stderr)
	}
	spawn := store.Spawns()[0]
	if !spawn.Completed || spawn.ResultID != "result-1" || spawn.TranscriptSHA256 == "" || spawn.ReviewContentSHA256 == "" {
		t.Fatalf("successful completion receipt not recorded: %+v", spawn)
	}
}

// TestAgentGateRecordsTheModelOfTheAgentDefinition checks that the hook
// knows what a spawn would really run on, even when the caller names no
// model.
func TestAgentGateCompletionAcceptsClaudeToolResponse(t *testing.T) {
	root, store := newHost(t)
	admission := agentPayload(root, "reviewer", "")
	if code, _, stderr := runTheHook(t, hookAgentGate, admission); code != 0 {
		t.Fatalf("admission refused: %d %s", code, stderr)
	}
	completion := *admission
	completion.HookEventName = hookproto.EventPostToolUse
	completion.ToolResult = nil
	completion.ToolResponse = json.RawMessage(`{"success":true,"result_id":"claude-result","review":{"lenses":["spec"],"findings":[]}}`)
	if code, _, stderr := runTheHook(t, hookAgentGateCompletion, &completion); code != 0 {
		t.Fatalf("Claude completion denied: %d %s", code, stderr)
	}
	if !store.Spawns()[0].Completed || store.Spawns()[0].ResultID != "claude-result" {
		t.Fatalf("Claude result was not recorded: %+v", store.Spawns()[0])
	}
}

func TestAgentGateCompletionAcceptsCompletedClaudeStatus(t *testing.T) {
	root, store := newHost(t)
	admission := agentPayload(root, "reviewer", "")
	if code, _, stderr := runTheHook(t, hookAgentGate, admission); code != 0 {
		t.Fatalf("admission refused: %d %s", code, stderr)
	}
	completion := *admission
	completion.HookEventName = hookproto.EventPostToolUse
	completion.ToolResult = nil
	completion.ToolResponse = json.RawMessage(`{"status":"completed","result_id":"claude-completed","review":{"lenses":["spec"],"findings":[]}}`)
	if code, _, stderr := runTheHook(t, hookAgentGateCompletion, &completion); code != 0 {
		t.Fatalf("completed Claude result denied: %d %s", code, stderr)
	}
	spawn := store.Spawns()[0]
	if !spawn.Completed || spawn.ResultID != "claude-completed" {
		t.Fatalf("completed Claude result was not recorded: %+v", spawn)
	}
}

func TestAgentGateRejectsClaudeFailurePayload(t *testing.T) {
	root, store := newHost(t)
	admission := agentPayload(root, "reviewer", "")
	if code, _, stderr := runTheHook(t, hookAgentGate, admission); code != 0 {
		t.Fatalf("admission refused: %d %s", code, stderr)
	}
	failure := *admission
	failure.HookEventName = hookproto.EventPostToolUseFailure
	failure.Error = "cancelled"
	failure.ToolResponse = json.RawMessage(`{"success":true,"result_id":"should-not-complete","review":{"lenses":["spec"],"findings":[]}}`)
	if code, _, stderr := runTheHook(t, hookAgentGateCompletion, &failure); code != 0 {
		t.Fatalf("Claude failure was denied: %d %s", code, stderr)
	}
	if store.Spawns()[0].Completed {
		t.Fatal("Claude failure became completion evidence")
	}
}

// A completion without an explicit result is not evidence.
func TestAgentGateCompletionFallsBackToCurrentSession(t *testing.T) {
	root, store := newHost(t)
	if err := store.WriteSession(state.Session{SessionID: "session-1"}); err != nil {
		t.Fatal(err)
	}
	admission := agentPayload(root, "reviewer", "")
	if code, _, stderr := runTheHook(t, hookAgentGate, admission); code != 0 {
		t.Fatalf("admission refused: %d %s", code, stderr)
	}
	completion := *admission
	completion.SessionID = ""
	completion.HookEventName = hookproto.EventPostToolUse
	completion.ToolResult = json.RawMessage(`{"success":true,"result_id":"result-1","review":{"lenses":["spec"],"findings":[]}}`)
	if code, _, stderr := runTheHook(t, hookAgentGateCompletion, &completion); code != 0 {
		t.Fatalf("completion denied: %d %s", code, stderr)
	}
	if !store.Spawns()[0].Completed {
		t.Fatal("omitted session did not use the current host session")
	}
}

func TestAgentGateCompletionRejectsWrongSessionAndMissingReceipt(t *testing.T) {
	root, store := newHost(t)
	admission := agentPayload(root, "reviewer", "")
	if code, _, stderr := runTheHook(t, hookAgentGate, admission); code != 0 {
		t.Fatalf("admission refused: %d %s", code, stderr)
	}
	wrongSession := *admission
	wrongSession.SessionID = "other-session"
	wrongSession.HookEventName = hookproto.EventPostToolUse
	wrongSession.ToolResult = json.RawMessage(`{"success":true,"result_id":"result-1","review":{"lenses":["spec"],"findings":[]}}`)
	if code, _, stderr := runTheHook(t, hookAgentGateCompletion, &wrongSession); code != 0 {
		t.Fatalf("wrong-session completion denied: %d %s", code, stderr)
	}
	if store.Spawns()[0].Completed {
		t.Fatal("wrong-session completion became evidence")
	}
	missingReceipt := *admission
	missingReceipt.HookEventName = hookproto.EventPostToolUse
	missingReceipt.ToolResult = json.RawMessage(`{"success":true,"result_id":"result-2"}`)
	if code, _, stderr := runTheHook(t, hookAgentGateCompletion, &missingReceipt); code != 0 {
		t.Fatalf("missing receipt completion denied: %d %s", code, stderr)
	}
	if store.Spawns()[0].Completed {
		t.Fatal("completion without structured review became evidence")
	}
}

// TestAgentGateRecordsTheModelOfTheAgentDefinition checks that the hook
func TestAgentGateRecordsTheModelOfTheAgentDefinition(t *testing.T) {
	root, store := newHost(t)

	code, _, stderr := runTheHook(t, hookAgentGate, agentPayload(root, "coder", ""))
	if code != 0 {
		t.Fatalf("the spawn was refused: %d %s", code, stderr)
	}

	spawns := store.Spawns()
	if len(spawns) != 1 {
		t.Fatalf("the spawns are %d, want 1", len(spawns))
	}
	if spawns[0].Model != "sonnet" {
		t.Errorf("the recorded model is %q, want the one from agents/coder.md (sonnet)", spawns[0].Model)
	}
}

// TestAgentGateRefusesACheapModelForACoderOnHighRisk is the high-risk rule:
// the coder may not run on a cheap model when the spec says the change is
// risky.
func TestAgentGateRefusesACheapModelForACoderOnHighRisk(t *testing.T) {
	root, store := newHost(t)
	name, specPath := writeTheSpecWithRisk(t, store, "task", "high")
	approveTheSpec(t, store, name, specPath)

	code, stdout, stderr := runTheHook(t, hookAgentGate, agentPayload(root, "coder", "claude-3-5-haiku"))
	if code != 2 {
		t.Fatalf("the cheap coder was allowed: %d", code)
	}
	if !strings.Contains(stderr, "Risk: high") {
		t.Errorf("the refusal does not name the risk:\n%s", stderr)
	}
	if !strings.Contains(stdout, "permissionDecision") {
		t.Errorf("the refusal says nothing on stdout:\n%s", stdout)
	}
	if len(store.Spawns()) != 0 {
		t.Errorf("a refused spawn was recorded: %+v", store.Spawns())
	}
}

// TestAgentGateAllowsACheapModelForACoderOnLowRisk is the other direction:
// the rule is about high-risk work, and it must not block ordinary work.
func TestAgentGateAllowsACheapModelForACoderOnLowRisk(t *testing.T) {
	root, store := newHost(t)
	name, specPath := writeTheSpecWithRisk(t, store, "task", "low")
	approveTheSpec(t, store, name, specPath)

	code, _, stderr := runTheHook(t, hookAgentGate, agentPayload(root, "coder", "claude-3-5-haiku"))
	if code != 0 {
		t.Fatalf("the coder was refused on a low-risk spec: %d %s", code, stderr)
	}
	if len(store.Spawns()) != 1 {
		t.Errorf("the spawns are %d, want 1", len(store.Spawns()))
	}
}

// TestAgentGateAllowsACheapModelForAReviewer checks that the rule is about
// the coder: the reviewer runs on whatever model the plugin names.
func TestAgentGateAllowsACheapModelForAReviewer(t *testing.T) {
	root, store := newHost(t)
	name, specPath := writeTheSpecWithRisk(t, store, "task", "high")
	approveTheSpec(t, store, name, specPath)

	code, _, stderr := runTheHook(t, hookAgentGate, agentPayload(root, "reviewer", "claude-3-5-haiku"))
	if code != 0 {
		t.Fatalf("the reviewer was refused: %d %s", code, stderr)
	}
}

// TestAgentGateIgnoresOtherTools checks that the hook only speaks about the
// agent tools.
func TestAgentGateIgnoresOtherTools(t *testing.T) {
	root, store := newHost(t)

	payload := agentPayload(root, "coder", "claude-3-5-haiku")
	payload.ToolName = "Write"

	code, _, _ := runTheHook(t, hookAgentGate, payload)
	if code != 0 {
		t.Fatalf("a write was refused: %d", code)
	}
	if len(store.Spawns()) != 0 {
		t.Errorf("a write was recorded as a spawn: %+v", store.Spawns())
	}
}

// TestAgentGateFailsOpenOnAMalformedPayload is the hard invariant: a hook
// that cannot read its payload allows the call.
func TestAgentGateFailsOpenOnAMalformedPayload(t *testing.T) {
	root, _ := newHost(t)

	payload := &hookproto.Payload{
		ToolName:  "Task",
		ToolInput: json.RawMessage("{not json"),
		CWD:       root,
	}

	code, _, _ := runTheHook(t, hookAgentGate, payload)
	if code != 0 {
		t.Errorf("the hook refused a payload it could not read: %d", code)
	}
}

// TestAgentGateHonoursTheKillSwitch checks that the human's kill switch
// turns the hook off, and that nothing is recorded while it is off.
func TestAgentGateHonoursTheKillSwitch(t *testing.T) {
	root, store := newHost(t)
	t.Setenv("CRAFT_FRONTEND_HOOKS", "off")

	code, _, _ := runTheHook(t, hookAgentGate, agentPayload(root, "coder", "claude-3-5-haiku"))
	if code != 0 {
		t.Fatalf("the kill switch did not turn the hook off: %d", code)
	}
	if len(store.Spawns()) != 0 {
		t.Errorf("a spawn was recorded while the hooks were off: %+v", store.Spawns())
	}
}

// gitInit builds a repository with git in it.
//
// The lens floor is computed from git, so a test that needs a floor needs a
// real repository.
func gitInit(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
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

	run("init", "-q", "-b", "main")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	run("config", "commit.gpgsign", "false")
	return root
}
