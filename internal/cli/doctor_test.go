package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fixture builds a complete plugin directory on disk and returns its root.
//
// The fixture mirrors a released plugin: a manifest, a marketplace, the hook
// wiring, the shim, and the binary for the platform the test runs on.
func fixture(t *testing.T, binaryVersion string) string {
	t.Helper()

	root := t.TempDir()

	write := func(rel, content string, mode os.FileMode) {
		t.Helper()
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	write(".claude-plugin/plugin.json", `{
  "name": "frontend-craft",
  "version": "0.1.0",
  "hooks": "./hooks/hooks.json"
}`, 0o644)

	write(".claude-plugin/marketplace.json", `{
  "name": "craft",
  "owner": {"name": "Amirhossein Talebian"},
  "plugins": [
    {"name": "frontend-craft", "source": "./"},
    {"name": "craft-workflow", "source": {"source": "github", "repo": "amirtlbyn/craft-workflow"}}
  ]
}`, 0o644)

	write("hooks/hooks.json", `{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Write|Edit",
        "hooks": [
          {"type": "command", "command": "\"${CLAUDE_PLUGIN_ROOT}\"/bin/frontend-craft hook gate-spec", "timeout": 10},
          {"type": "command", "command": "\"${CLAUDE_PLUGIN_ROOT}\"/bin/frontend-craft hook component-gate", "timeout": 10}
        ]
      },
      {
        "matcher": "Agent|Task",
        "hooks": [
          {"type": "command", "command": "\"${CLAUDE_PLUGIN_ROOT}\"/bin/frontend-craft hook agent-gate", "timeout": 10}
        ]
      }
    ]
  }
}`, 0o644)

	write("bin/frontend-craft", "#!/bin/sh\nexit 0\n", 0o755)
	write("bin/frontend-craft-"+runtime.GOOS+"-"+runtime.GOARCH,
		"#!/bin/sh\necho \""+binaryVersion+" (none, unknown)\"\n", 0o755)

	write("go.mod", "module github.com/amirtlbyn/frontend-craft\n\ngo 1.24\n", 0o644)

	return root
}

// doctorOn runs the doctor against a root and returns the parsed report.
func doctorOn(t *testing.T, root string) Report {
	t.Helper()

	var buf bytes.Buffer
	code := runDoctor([]string{"--json", "--root=" + root}, &buf, &buf)
	if code != 0 && code != 1 {
		t.Fatalf("runDoctor exited %d: %s", code, buf.String())
	}

	var report Report
	if err := json.Unmarshal(buf.Bytes(), &report); err != nil {
		t.Fatalf("the doctor did not print JSON: %v\n%s", err, buf.String())
	}
	if report.ExitCode != code {
		t.Errorf("the report says exit %d, the process returned %d", report.ExitCode, code)
	}
	return report
}

// find returns the first check with the given name.
func find(report Report, name string) (Check, bool) {
	for _, c := range report.Checks {
		if c.Name == name {
			return c, true
		}
	}
	return Check{}, false
}

// TestDoctorOnAFullyWiredPlugin is the happy path: nothing fails.
func TestDoctorOnAFullyWiredPlugin(t *testing.T) {
	report := doctorOn(t, fixture(t, "0.1.0"))

	if report.Failed != 0 {
		for _, c := range report.Checks {
			if c.Status == StatusFail {
				t.Errorf("unexpected FAIL %s: %s", c.Name, c.Detail)
			}
		}
	}
	if report.ExitCode != 0 {
		t.Errorf("a fully wired plugin should exit 0, got %d", report.ExitCode)
	}

	if c, ok := find(report, "plugin.json parses"); !ok || c.Status != StatusPass {
		t.Errorf("the manifest should parse and pass, got %+v", c)
	}
	if c, ok := find(report, "frontend-craft is listed"); !ok || c.Status != StatusPass {
		t.Errorf("frontend-craft should be listed in the marketplace, got %+v", c)
	}
	if c, ok := find(report, "committed binary matches the manifest"); !ok || c.Status != StatusPass {
		t.Errorf("the committed binary should match the manifest, got %+v", c)
	}
}

// TestDoctorFailsOnAVersionMismatch covers the stale-binary case: the plan
// calls it out in §15.2, and a plugin that ships a binary older than its
// manifest is exactly the failure a developer would not notice.
func TestDoctorFailsOnAVersionMismatch(t *testing.T) {
	report := doctorOn(t, fixture(t, "9.9.9"))

	c, ok := find(report, "committed binary matches the manifest")
	if !ok {
		t.Fatal("the doctor did not report the binary version")
	}
	if c.Status != StatusFail {
		t.Errorf("a mismatched binary should FAIL, got %s (%s)", c.Status, c.Detail)
	}
	if report.ExitCode != 1 {
		t.Errorf("a FAIL should set the exit code to 1, got %d", report.ExitCode)
	}
}

// TestDoctorFailsOnAMissingBinary covers the platform binary the shim needs.
func TestDoctorFailsOnAMissingBinary(t *testing.T) {
	root := fixture(t, "0.1.0")
	path := filepath.Join(root, "bin", "frontend-craft-"+runtime.GOOS+"-"+runtime.GOARCH)
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove the fixture binary: %v", err)
	}

	report := doctorOn(t, root)

	c, ok := find(report, "binary frontend-craft-"+runtime.GOOS+"-"+runtime.GOARCH)
	if !ok {
		t.Fatal("the doctor did not report the missing binary")
	}
	if c.Status != StatusFail {
		t.Errorf("the binary for this platform should FAIL when it is missing, got %s", c.Status)
	}
}

// TestDoctorReportsWiredButUnimplementedHooksAsSkip keeps the doctor honest:
// a hook that is wired but not implemented yet is not a failure, and it is not
// a pass either.
func TestDoctorReportsWiredButUnimplementedHooksAsSkip(t *testing.T) {
	report := doctorOn(t, fixture(t, "0.1.0"))

	// The Phase 4 hooks are implemented by this binary.
	implemented, ok := find(report, "PreToolUse → agent-gate")
	if !ok {
		t.Fatal("the doctor did not report the wired hook")
	}
	if implemented.Status != StatusPass {
		t.Errorf("an implemented hook should PASS, got %s (%s)", implemented.Status, implemented.Detail)
	}

	// The hooks of the later phases are wired but not implemented yet.
	pending, ok := find(report, "PreToolUse → component-gate")
	if !ok {
		t.Fatal("the doctor did not report the pending hook")
	}
	if pending.Status != StatusSkip {
		t.Errorf("a wired but unimplemented hook should SKIP, got %s (%s)", pending.Status, pending.Detail)
	}
}

// TestParseHookCommand checks the command parser the hook wiring depends on.
func TestParseHookCommand(t *testing.T) {
	tests := []struct {
		command string
		name    string
		binary  string
	}{
		{
			command: `"${CLAUDE_PLUGIN_ROOT}"/bin/frontend-craft hook gate-spec`,
			name:    "gate-spec",
			binary:  "${CLAUDE_PLUGIN_ROOT}/bin/frontend-craft",
		},
		{
			command: `/opt/frontend-craft/bin/frontend-craft hook verify-gates`,
			name:    "verify-gates",
			binary:  "/opt/frontend-craft/bin/frontend-craft",
		},
		{
			command: `some-other-binary`,
			name:    "",
			binary:  "some-other-binary",
		},
	}

	for _, tt := range tests {
		name, binary := parseHookCommand(tt.command)
		if name != tt.name {
			t.Errorf("%s: name is %q, want %q", tt.command, name, tt.name)
		}
		if binary != tt.binary {
			t.Errorf("%s: binary is %q, want %q", tt.command, binary, tt.binary)
		}
	}
}

// TestSplitFlag covers the hand-rolled flag parsing.
func TestSplitFlag(t *testing.T) {
	value, rest, found := splitFlag([]string{"--json", "--root=/tmp/x"}, "--root")
	if !found || value != "/tmp/x" {
		t.Errorf("--root= form: value is %q, found %v", value, found)
	}
	if len(rest) != 1 || rest[0] != "--json" {
		t.Errorf("the remaining flags are %v, want [--json]", rest)
	}

	value, _, found = splitFlag([]string{"--root", "/tmp/y"}, "--root")
	if !found || value != "/tmp/y" {
		t.Errorf("--root form: value is %q, found %v", value, found)
	}

	if _, _, found := splitFlag([]string{"--json"}, "--root"); found {
		t.Error("an absent flag should not be reported as found")
	}
}

// TestRunRejectsAnUnknownCommand keeps the CLI from pretending a command
// works when it does not.
func TestRunRejectsAnUnknownCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Run([]string{"frobnicate"}, &out, &errOut); code != 2 {
		t.Errorf("an unknown command should exit 2, got %d", code)
	}
	if !strings.Contains(errOut.String(), "unknown command") {
		t.Errorf("the error should name the unknown command, got %q", errOut.String())
	}
}

// TestRunHookFailsOpen proves an unimplemented hook never blocks a tool call.
func TestRunHookFailsOpen(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Run([]string{"hook", "gate-spec"}, &out, &errOut); code != 0 {
		t.Errorf("an unimplemented hook should exit 0, got %d", code)
	}
	if out.Len() != 0 {
		t.Errorf("an allow decision is silence, got %q", out.String())
	}
}
