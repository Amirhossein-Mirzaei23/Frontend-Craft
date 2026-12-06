package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
)

func frontendPayload(root, tool, path, content string) *hookproto.Payload {
	return writePayload(root, tool, map[string]string{
		"file_path": path,
		"content":   content,
	})
}

func withFrontendPlugin(t *testing.T) {
	t.Helper()
	old, had := os.LookupEnv("CLAUDE_PLUGIN_ROOT")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Setenv("CLAUDE_PLUGIN_ROOT", cwd); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if had {
			_ = os.Setenv("CLAUDE_PLUGIN_ROOT", old)
		} else {
			_ = os.Unsetenv("CLAUDE_PLUGIN_ROOT")
		}
	})
}

func frontendJSONPayload(root, tool, path string, input map[string]any) *hookproto.Payload {
	data, _ := json.Marshal(input)
	return &hookproto.Payload{ToolName: tool, ToolInput: data, CWD: root, HookEventName: hookproto.EventPreToolUse}
}

func newReactComponentHost(t *testing.T, name, content string) (string, string) {
	t.Helper()
	root, _ := newHost(t)
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"dependencies":{"react":"18"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "src", "components", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	return root, path
}

func TestComponentGateRulesAndNonFiringCases(t *testing.T) {
	withFrontendPlugin(t)
	cases := []struct {
		name, bad, good, want string
	}{
		{"raw hex", `<div className="text-[#fff]" />`, `<div className="text-primary" />`, "raw hex colour"},
		{"inline layout", `<div style={{ display: 'flex' }} />`, `<div className="flex" />`, "inline layout style"},
		{"unnamed button", `<button />`, `<button>Save</button>`, "accessible name"},
		{"unreviewed html", `<div dangerouslySetInnerHTML={{__html: html}} />`, `{/* security review: sanitized */}<div dangerouslySetInnerHTML={{__html: html}} />`, "review note"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, path := newReactComponentHost(t, strings.ReplaceAll(tc.name, " ", "")+".tsx", "")
			bad := frontendPayload(root, "Write", path, "export function Example() { return ("+tc.bad+") }\n")
			if code, _, stderr := runTheHook(t, hookComponentGate, bad); code != 2 || !strings.Contains(stderr, tc.want) {
				t.Fatalf("bad case allowed or unclear: code=%d stderr=%q", code, stderr)
			}
			good := frontendPayload(root, "Write", path, "export function Example() { return ("+tc.good+") }\n")
			if code, _, stderr := runTheHook(t, hookComponentGate, good); code != 0 {
				t.Fatalf("legitimate case denied: code=%d stderr=%q", code, stderr)
			}
		})
	}
}

func TestA11yStaticRulesAndNonFiringCases(t *testing.T) {
	withFrontendPlugin(t)
	cases := []struct{ name, bad, good string }{
		{"button", `<button />`, `<button aria-label="Save" />`},
		{"anchor", `<a href="/home" />`, `<a href="/home">Home</a>`},
		{"input", `<input />`, `<input aria-label="Search" />`},
		{"role", `<div role="button" />`, `<div role="button">Open</div>`},
		{"click", `<div onClick={save} />`, `<div onClick={save}>Save</div>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, path := newReactComponentHost(t, tc.name+".tsx", "")
			bad := frontendPayload(root, "Write", path, "export function Example() { return ("+tc.bad+") }\n")
			if code, _, stderr := runTheHook(t, hookA11yStatic, bad); code != 2 || !strings.Contains(stderr, "accessible name") {
				t.Fatalf("bad case allowed or unclear: code=%d stderr=%q", code, stderr)
			}
			good := frontendPayload(root, "Write", path, "export function Example() { return ("+tc.good+") }\n")
			if code, _, stderr := runTheHook(t, hookA11yStatic, good); code != 0 {
				t.Fatalf("legitimate case denied: code=%d stderr=%q", code, stderr)
			}
		})
	}
}

func TestFrontendHooksReconstructValidNewFilePayloads(t *testing.T) {
	withFrontendPlugin(t)
	cases := []struct {
		name, tool string
		input      map[string]any
	}{
		{"edit", "Edit", map[string]any{"file_path": "src/components/Edit.tsx", "old_string": "", "new_string": "export function Edit() { return <button>Save</button> }"}},
		{"multi-edit", "MultiEdit", map[string]any{"file_path": "src/components/Multi.tsx", "edits": []map[string]string{{"old_string": "", "new_string": "export function Multi() { return <button>Save</button> }"}}}},
		{"notebook", "NotebookEdit", map[string]any{"notebook_path": "src/components/Notebook.tsx", "new_source": "export function Notebook() { return <button>Save</button> }"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := newReactComponentHost(t, "unused.tsx", "")
			payload := frontendJSONPayload(root, tc.tool, "", tc.input)
			if code, _, stderr := runTheHook(t, hookComponentGate, payload); code != 0 {
				t.Fatalf("valid reconstructed file denied: code=%d stderr=%q", code, stderr)
			}
		})
	}
}

func TestFrontendHooksAllowWhenPostEditCannotBeEvaluated(t *testing.T) {
	withFrontendPlugin(t)
	root, path := newReactComponentHost(t, "Existing.tsx", "export function Existing() { return <button>Old</button> }")
	cases := []*hookproto.Payload{
		frontendJSONPayload(root, "Edit", "", map[string]any{"file_path": path + "-missing.tsx", "old_string": "not-present", "new_string": "<button />"}),
		frontendJSONPayload(root, "MultiEdit", "", map[string]any{"file_path": path + "-unsupported.tsx", "edits": []map[string]string{{"old_string": "not-empty", "new_string": "<button />"}, {"old_string": "", "new_string": "<div />"}}}),
		frontendJSONPayload(root, "NotebookEdit", "", map[string]any{"notebook_path": path + "-missing-source.tsx"}),
	}
	for _, payload := range cases {
		if code, _, stderr := runTheHook(t, hookA11yStatic, payload); code != 0 {
			t.Errorf("unreconstructable payload denied: code=%d stderr=%q", code, stderr)
		}
	}
	unknownRoot, _ := newHost(t)
	payload := frontendPayload(unknownRoot, "Write", filepath.Join(unknownRoot, "src", "components", "Unknown.tsx"), "<button />")
	if code, _, stderr := runTheHook(t, hookA11yStatic, payload); code != 0 {
		t.Fatalf("unresolved stack denied: code=%d stderr=%q", code, stderr)
	}
}

func TestFrontendHooksSkipExistingMalformedAndKillSwitch(t *testing.T) {
	withFrontendPlugin(t)
	root, path := newReactComponentHost(t, "Existing.tsx", "export function Existing() { return <button>Old</button> }\n")
	if code, _, stderr := runTheHook(t, hookComponentGate, frontendPayload(root, "Edit", path, `<button />`)); code != 0 {
		t.Fatalf("existing edit denied: code=%d stderr=%q", code, stderr)
	}
	if code, _, _ := runTheHook(t, hookA11yStatic, frontendPayload(root, "Write", path+"-new.tsx", "<button />")); code != 2 {
		t.Fatalf("new component should be checked: %d", code)
	}
	old := os.Getenv("CRAFT_FRONTEND_HOOKS")
	defer os.Setenv("CRAFT_FRONTEND_HOOKS", old)
	_ = os.Setenv("CRAFT_FRONTEND_HOOKS", "off")
	if code, _, _ := runTheHook(t, hookA11yStatic, frontendPayload(root, "Write", path+"-off.tsx", "<button />")); code != 0 {
		t.Fatalf("kill switch did not allow: %d", code)
	}
	malformed := &hookproto.Payload{ToolName: "Write", CWD: root}
	if code, _, _ := runTheHook(t, hookComponentGate, malformed); code != 0 {
		t.Fatalf("malformed payload did not fail open: %d", code)
	}
}
