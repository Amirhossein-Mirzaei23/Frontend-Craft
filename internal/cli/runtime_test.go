package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestRuntimeCheckAllowsMalformedInput(t *testing.T) {
	old := os.Stdin
	defer func() { os.Stdin = old }()
	file, err := os.CreateTemp(t.TempDir(), "input")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.WriteString("not-json")
	_, _ = file.Seek(0, 0)
	os.Stdin = file
	var out, stderr bytes.Buffer
	if code := runRuntimeCheck([]string{"check"}, &out, &stderr); code != 0 {
		t.Fatalf("code=%d", code)
	}
	var response map[string]any
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response["action"] != "allow" {
		t.Fatalf("response=%s", out.String())
	}
}

func TestRuntimeCheckUsesExistingWriteGate(t *testing.T) {
	root := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	input := `{"version":1,"event":"pre_tool","cwd":"` + root + `","tool_name":"Write","tool_arguments":{"file_path":"src/App.tsx","content":"x"}}`
	stdin, err := os.CreateTemp(root, "input")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = stdin.WriteString(input)
	_, _ = stdin.Seek(0, 0)
	oldStdin := os.Stdin
	os.Stdin = stdin
	defer func() { os.Stdin = oldStdin }()
	var out, stderr bytes.Buffer
	_ = runRuntimeCheck([]string{"check"}, &out, &stderr)
	if !strings.Contains(out.String(), `"action":"allow"`) {
		t.Fatalf("response=%s stderr=%s", out.String(), stderr.String())
	}
}

func TestRuntimeCheckRecordsAgentCompletion(t *testing.T) {
	root, store := newHost(t)
	admission := agentPayload(root, "reviewer", "")
	if code, _, stderr := runTheHook(t, hookAgentGate, admission); code != 0 {
		t.Fatalf("admission refused: %d %s", code, stderr)
	}
	request := `{"version":1,"event":"post_tool","session_id":"session-1","cwd":"` + root + `","tool_name":"Task","tool_use_id":"call-1","tool_result":{"success":true,"result_id":"result-1","review":{"lenses":["spec"],"findings":[]}}}`
	stdin, err := os.CreateTemp(root, "input")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = stdin.WriteString(request)
	_, _ = stdin.Seek(0, 0)
	oldStdin := os.Stdin
	os.Stdin = stdin
	defer func() { os.Stdin = oldStdin }()
	var out, stderr bytes.Buffer
	if code := runRuntimeCheck([]string{"check"}, &out, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if !store.Spawns()[0].Completed {
		t.Fatalf("runtime did not record completion: %+v", store.Spawns()[0])
	}
}
