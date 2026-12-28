package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// newHost returns a host repository with a store, and a spec that is waiting
// for an approval.
func newHost(t *testing.T) (string, *state.Store) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	store := state.New(root)
	if err := store.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	return root, store
}

// writeSpec writes a spec.md and points ACTIVE at it.
func writeTheSpec(t *testing.T, store *state.Store, route string) (string, string) {
	t.Helper()
	name := "2026-01-01-test"
	dir := filepath.Join(store.SpecsDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	content := "# SPEC: Test\n\nKey: TST · Route: " + route + " · Risk: low\n\n" +
		"## Acceptance criteria\n\n" +
		"| ID | Criterion | Class | Failure it catches |\n|---|---|---|---|\n" +
		"| TST-1 | WHEN the page opens THEN it SHALL show the list. | BUSINESS RULE | an empty page |\n"

	path := filepath.Join(dir, "spec.md")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.SetActiveSpec(name); err != nil {
		t.Fatal(err)
	}
	return name, path
}

// approveSpec records the developer's approval of the spec.
func approveTheSpec(t *testing.T, store *state.Store, name, specPath string) {
	t.Helper()
	if err := store.ApproveSpec(name, state.FileDigest(specPath), ""); err != nil {
		t.Fatal(err)
	}
}

// writePayload builds a hook payload.
func writePayload(root, tool string, fields map[string]string) *hookproto.Payload {
	input := map[string]string{}
	for key, value := range fields {
		input[key] = value
	}
	data, _ := json.Marshal(input)

	return &hookproto.Payload{
		SessionID:     "session-1",
		ToolName:      tool,
		ToolInput:     data,
		CWD:           root,
		HookEventName: hookproto.EventPreToolUse,
	}
}

// runHook runs a hook and returns its exit code and its output.
func runTheHook(t *testing.T, fn hookFunc, payload *hookproto.Payload) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := fn(payload, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// TestGateSpecDeniesASourceWrite is the no-false-allow direction: no source
// file is written before the spec is approved.
func TestGateSpecDeniesASourceWrite(t *testing.T) {
	root, store := newHost(t)
	name, specPath := writeTheSpec(t, store, "task")
	approveTheSpec(t, store, name, specPath)

	// The spec is approved, so the source gate is open.
	code, _, _ := runTheHook(t, hookGateSpec, writePayload(root, "Write", map[string]string{
		"file_path": filepath.Join(root, "src", "Button.tsx"),
	}))
	if code != 0 {
		t.Errorf("the write was refused after the approval: %d", code)
	}

	// Take the approval away again.
	if err := os.WriteFile(specPath, append(readFile(t, specPath), []byte("\nchanged\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runTheHook(t, hookGateSpec, writePayload(root, "Write", map[string]string{
		"file_path": filepath.Join(root, "src", "Button.tsx"),
	}))
	if code != 2 {
		t.Errorf("the write was allowed while the gate was shut: %d", code)
	}
	if !strings.Contains(stdout, "permissionDecision") && !strings.Contains(stderr, "gate is shut") {
		t.Errorf("the refusal says nothing: stdout=%q stderr=%q", stdout, stderr)
	}
}

// TestGateSpecDeniesATestWrite checks the second gate: a test file waits for
// the scenarios approval.
func TestGateSpecDeniesATestWrite(t *testing.T) {
	root, store := newHost(t)
	name, specPath := writeTheSpec(t, store, "task")
	approveTheSpec(t, store, name, specPath)

	code, _, _ := runTheHook(t, hookGateSpec, writePayload(root, "Write", map[string]string{
		"file_path": filepath.Join(root, "tests", "Button.test.ts"),
	}))
	if code != 2 {
		t.Errorf("the test file was allowed before the scenarios approval: %d", code)
	}
}

// TestGateSpecAllowsTheSpecFile checks that the agent can write the spec:
// otherwise there would be no spec to approve.
func TestGateSpecAllowsTheSpecFile(t *testing.T) {
	root, store := newHost(t)
	writeTheSpec(t, store, "task")

	code, _, stderr := runTheHook(t, hookGateSpec, writePayload(root, "Write", map[string]string{
		"file_path": filepath.Join(root, ".claude", "fe", "specs", "2026-01-01-test", "spec.md"),
	}))
	if code != 0 {
		t.Errorf("the spec file was refused: %d %s", code, stderr)
	}
}

// TestGateSpecBash checks the shell path of the gate: a read-only command is
// allowed, a write is refused.
func TestGateSpecBash(t *testing.T) {
	root, store := newHost(t)
	writeTheSpec(t, store, "task")

	allowed := []string{"npm test", "git status", "ls -la", "cat package.json"}
	for _, command := range allowed {
		t.Run("allowed: "+command, func(t *testing.T) {
			code, _, stderr := runTheHook(t, hookGateSpec, writePayload(root, "Bash", map[string]string{
				"command": command,
			}))
			if code != 0 {
				t.Errorf("the command was refused: %d %s", code, stderr)
			}
		})
	}

	refused := []string{
		"rm src/Button.tsx",
		"echo x > src/Button.tsx",
		"sed -i 's/a/b/' src/Button.tsx",
		"npm install",
	}
	for _, command := range refused {
		t.Run("refused: "+command, func(t *testing.T) {
			code, _, _ := runTheHook(t, hookGateSpec, writePayload(root, "Bash", map[string]string{
				"command": command,
			}))
			if code != 2 {
				t.Errorf("the command was allowed while the gate was shut: %d", code)
			}
		})
	}
}

// TestProtectApprovalRefusesTheApproval checks the four things the agent may
// not do.
func TestProtectApprovalRefusesTheApproval(t *testing.T) {
	root, store := newHost(t)
	writeTheSpec(t, store, "task")

	cases := []struct {
		name   string
		tool   string
		fields map[string]string
	}{
		{"the state file", "Write", map[string]string{
			"file_path": filepath.Join(root, ".claude", "fe", "state", "approval.json"),
		}},
		{"the configuration", "Write", map[string]string{
			"file_path": filepath.Join(root, ".claude", "fe", "config.json"),
		}},
		{"the settings", "Edit", map[string]string{
			"file_path": filepath.Join(root, ".claude", "settings.json"),
		}},
		{"the approval command", "Bash", map[string]string{
			"command": "frontend-craft approve",
		}},
		{"the kill switch", "Bash", map[string]string{
			"command": "CRAFT_FRONTEND_HOOKS=off frontend-craft spec status",
		}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, _, stderr := runTheHook(t, hookProtectApproval, writePayload(root, c.tool, c.fields))
			if code != 2 {
				t.Errorf("the call was allowed: %d %s", code, stderr)
			}
		})
	}
}

// TestProtectApprovalAllowsTheSpec checks that the approval hook does not
// block the work it is meant to protect.
func TestProtectApprovalAllowsTheSpec(t *testing.T) {
	root, store := newHost(t)
	writeTheSpec(t, store, "task")

	allowed := []struct {
		tool   string
		fields map[string]string
	}{
		{"Write", map[string]string{
			"file_path": filepath.Join(root, ".claude", "fe", "specs", "2026-01-01-test", "spec.md"),
		}},
		{"Write", map[string]string{
			"file_path": filepath.Join(root, "src", "Button.tsx"),
		}},
		{"Bash", map[string]string{"command": "npm test"}},
		{"Bash", map[string]string{"command": "frontend-craft spec status"}},
	}

	for _, c := range allowed {
		code, _, stderr := runTheHook(t, hookProtectApproval, writePayload(root, c.tool, c.fields))
		if code != 0 {
			t.Errorf("the call was refused: %d %s", code, stderr)
		}
	}
}

// TestProtectHumanOwnedRefusesTheFile checks the human-owned rule and the
// fragment it reports.
func TestProtectHumanOwnedRefusesTheFile(t *testing.T) {
	root, _ := newHost(t)

	path := filepath.Join(root, "standards", "accessibility_standards.human.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "# Accessibility\n\n## Focus order\n\nThe focus order follows the DOM.\n\n## Names\n\nEvery control has a name.\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runTheHook(t, hookProtectHumanOwned, writePayload(root, "Edit", map[string]string{
		"file_path": path,
	}))
	if code != 2 {
		t.Errorf("the edit was allowed: %d %s", code, stderr)
	}
	for _, want := range []string{"human-owned", "Focus order", "Names"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("the refusal does not mention %q:\n%s", want, stderr)
		}
	}

	// An ordinary file is not protected.
	code, _, _ = runTheHook(t, hookProtectHumanOwned, writePayload(root, "Edit", map[string]string{
		"file_path": filepath.Join(root, "standards", "accessibility_standards.ai.md"),
	}))
	if code != 0 {
		t.Errorf("an ordinary standards file was refused: %d", code)
	}
}

// TestProtectHumanOwnedRefusesAShellWrite checks that the protection does
// not have a hole in the shell.
func TestProtectHumanOwnedRefusesAShellWrite(t *testing.T) {
	root, _ := newHost(t)

	path := filepath.Join(root, "standards", "accessibility_standards.human.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# Accessibility\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, _ := runTheHook(t, hookProtectHumanOwned, writePayload(root, "Bash", map[string]string{
		"command": "echo x > " + path,
	}))
	if code != 2 {
		t.Errorf("the shell write was allowed: %d", code)
	}
}

// TestGateBashAfterReportsAChange checks the backstop: a source file that
// changed while the gate was shut is reported.
func TestGateBashAfterReportsAChange(t *testing.T) {
	root, store := newHost(t)
	writeTheSpec(t, store, "task")

	source := filepath.Join(root, "src", "Button.tsx")
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("export const Button = () => null\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// The snapshot the PreToolUse hook would have taken.
	snapshot := repoSnapshot{
		ToolUseID: "call-1",
		Root:      root,
		GateShut:  true,
		Files:     scanRepository(root),
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.WriteSnapshot("call-1", data); err != nil {
		t.Fatal(err)
	}

	// The command changes the file.
	if err := os.WriteFile(source, []byte("export const Button = () => <div />\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	payload := writePayload(root, "Bash", map[string]string{"command": "some-command"})
	payload.ToolUseID = "call-1"
	payload.HookEventName = hookproto.EventPostToolUse

	code, stdout, stderr := runTheHook(t, hookGateBashAfter, payload)
	if code != 2 {
		t.Errorf("the change was not reported: %d", code)
	}
	if !strings.Contains(stdout, "decision") && !strings.Contains(stderr, "changed while the spec gate was shut") {
		t.Errorf("the report says nothing: stdout=%q stderr=%q", stdout, stderr)
	}
	if len(store.Violations()) != 1 {
		t.Errorf("the violations are %d, want 1", len(store.Violations()))
	}
}

// TestGateBashAfterAllowsWhenNothingChanged checks that the backstop does
// not cry wolf.
func TestGateBashAfterAllowsWhenNothingChanged(t *testing.T) {
	root, store := newHost(t)
	writeTheSpec(t, store, "task")

	snapshot := repoSnapshot{
		ToolUseID: "call-2",
		Root:      root,
		GateShut:  true,
		Files:     scanRepository(root),
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.WriteSnapshot("call-2", data); err != nil {
		t.Fatal(err)
	}

	payload := writePayload(root, "Bash", map[string]string{"command": "npm test"})
	payload.ToolUseID = "call-2"
	payload.HookEventName = hookproto.EventPostToolUse

	code, _, _ := runTheHook(t, hookGateBashAfter, payload)
	if code != 0 {
		t.Errorf("the hook reported a change that did not happen: %d", code)
	}
}

// TestHooksFailOpenOnAMalformedPayload checks the hard invariant: a hook
// that cannot read its payload allows the tool call.
func TestHooksFailOpenOnAMalformedPayload(t *testing.T) {
	hooks := map[string]hookFunc{
		"gate-spec":           hookGateSpec,
		"protect-approval":    hookProtectApproval,
		"protect-human-owned": hookProtectHumanOwned,
		"gate-bash-after":     hookGateBashAfter,
	}

	for name, fn := range hooks {
		t.Run(name, func(t *testing.T) {
			payload := &hookproto.Payload{
				ToolName:  "Write",
				ToolInput: json.RawMessage("{not json"),
				CWD:       t.TempDir(),
			}
			code, _, _ := runTheHook(t, fn, payload)
			if code != 0 {
				t.Errorf("the hook denied a call it could not read: %d", code)
			}
		})
	}
}

// TestHooksHonourTheKillSwitch checks that the human can turn the hooks off.
func TestHooksHonourTheKillSwitch(t *testing.T) {
	t.Setenv("CRAFT_FRONTEND_HOOKS", "off")

	root, store := newHost(t)
	writeTheSpec(t, store, "task")

	hooks := map[string]hookFunc{
		"gate-spec":        hookGateSpec,
		"protect-approval": hookProtectApproval,
	}

	for name, fn := range hooks {
		t.Run(name, func(t *testing.T) {
			code, _, _ := runTheHook(t, fn, writePayload(root, "Write", map[string]string{
				"file_path": filepath.Join(root, "src", "Button.tsx"),
			}))
			if code != 0 {
				t.Errorf("the hook denied a call while the hooks were off: %d", code)
			}
		})
	}
}

// TestRunHookAllowsAMalformedPayload checks the same thing at the entry
// point: the binary reads a broken payload and allows.
func TestRunHookAllowsAMalformedPayload(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := Run([]string{"hook", "gate-spec"}, &stdout, &stderr)
	// No payload on stdin: the hook allows.
	if code != 0 {
		t.Errorf("the hook denied a call with no payload: %d", code)
	}
}

// readFile reads a file, or fails the test.
func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestClaudeManifestWiresAgentCompletion(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "hooks", "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := string(data)
	for _, event := range []string{"\"PostToolUse\"", "\"PostToolUseFailure\""} {
		if !strings.Contains(manifest, event) {
			t.Fatalf("manifest is missing %s", event)
		}
	}
	if strings.Count(manifest, `"matcher": "Agent|Task"`) < 3 || !strings.Contains(manifest, "agent-gate-completion") {
		t.Fatalf("Agent|Task completion hooks are not wired for admission and both result events")
	}
}

func TestProtectApprovalResolvesSymlinkAliasesAndActive(t *testing.T) {
	root, store := newHost(t)
	writeTheSpec(t, store, "task")
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(filepath.Join(root, ".claude"), alias); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(alias, "settings.json"),
		filepath.Join(alias, "fe", "specs", "ACTIVE"),
	} {
		code, _, _ := runTheHook(t, hookProtectApproval, writePayload(root, "Write", map[string]string{"file_path": path}))
		if code != 2 {
			t.Errorf("protected alias %s was allowed: %d", path, code)
		}
	}
}

func TestProtectApprovalResolvesShellAliasAndRejectsOutsideSymlink(t *testing.T) {
	root, store := newHost(t)
	writeTheSpec(t, store, "task")
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(filepath.Join(root, ".claude"), alias); err != nil {
		t.Fatal(err)
	}
	code, _, _ := runTheHook(t, hookProtectApproval, writePayload(root, "Bash", map[string]string{
		"command": "echo x > " + filepath.Join(alias, "fe", "state", "new.json"),
	}))
	if code != 2 {
		t.Fatal("shell alias to a new protected path was allowed")
	}

	outside := t.TempDir()
	outsideAlias := filepath.Join(root, "outside")
	if err := os.Symlink(outside, outsideAlias); err != nil {
		t.Fatal(err)
	}
	code, _, _ = runTheHook(t, hookProtectApproval, writePayload(root, "Write", map[string]string{
		"file_path": filepath.Join(outsideAlias, "settings.json"),
	}))
	if code != 0 {
		t.Fatal("outside-root symlink was treated as an in-repository protected path")
	}
}
