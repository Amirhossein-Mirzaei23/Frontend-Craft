package hookproto

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestAllowIsSilence(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := WriteDecision(&stdout, &stderr, EventPreToolUse, Allow, "")

	if code != 0 {
		t.Errorf("allow exits %d, want 0", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("allow writes %q to stdout, want nothing", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("allow writes %q to stderr, want nothing", stderr.String())
	}
}

func TestDenyWritesThreeChannels(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := WriteDecision(&stdout, &stderr, EventPreToolUse, Deny, "the spec is not approved")

	if code != 2 {
		t.Errorf("deny exits %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "the spec is not approved") {
		t.Errorf("stderr is %q", stderr.String())
	}

	var payload map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout.String())
	}
	specific, ok := payload["hookSpecificOutput"].(map[string]any)
	if !ok {
		t.Fatalf("stdout has no hookSpecificOutput: %q", stdout.String())
	}
	if specific["hookEventName"] != EventPreToolUse {
		t.Errorf("the event is %v", specific["hookEventName"])
	}
	if specific["permissionDecision"] != "deny" {
		t.Errorf("the decision is %v", specific["permissionDecision"])
	}
	if specific["permissionDecisionReason"] != "the spec is not approved" {
		t.Errorf("the reason is %v", specific["permissionDecisionReason"])
	}
}

func TestBlockWritesThreeChannels(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := WriteDecision(&stdout, &stderr, EventStop, Block, "Gate A is not green")

	if code != 2 {
		t.Errorf("block exits %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "Gate A is not green") {
		t.Errorf("stderr is %q", stderr.String())
	}
	if !strings.Contains(stdout.String(), `"decision":"block"`) {
		t.Errorf("stdout is %q", stdout.String())
	}
}

func TestReportWritesThreeChannels(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := WriteDecision(&stdout, &stderr, EventPostToolUse, Report, "the check failed")

	if code != 2 {
		t.Errorf("report exits %d, want 2", code)
	}
	if !strings.Contains(stdout.String(), `"reason":"the check failed"`) {
		t.Errorf("stdout is %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "the check failed") {
		t.Errorf("stderr is %q", stderr.String())
	}
}

func TestWarnIsNotAStop(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := WriteDecision(&stdout, &stderr, EventPostToolUse, Warn, "the spec is stale")

	if code != 0 {
		t.Errorf("warn exits %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), `"systemMessage"`) {
		t.Errorf("stdout is %q", stdout.String())
	}
}

func TestReadPayload(t *testing.T) {
	body := `{"session_id":"abc","tool_name":"Write","cwd":"/repo","tool_input":{"file_path":"/repo/app/page.tsx","content":"x"}}`

	payload, err := ReadPayload(strings.NewReader(body))
	if err != nil {
		t.Fatalf("ReadPayload: %v", err)
	}
	if payload.SessionID != "abc" || payload.ToolName != "Write" {
		t.Errorf("the payload is %+v", payload)
	}
	if payload.WriteInput().FilePath != "/repo/app/page.tsx" {
		t.Errorf("the file path is %q", payload.WriteInput().FilePath)
	}
}

func TestReadPayloadRejectsGarbage(t *testing.T) {
	for _, body := range []string{"", "not json", "{"} {
		if _, err := ReadPayload(strings.NewReader(body)); err == nil {
			t.Errorf("%q should not parse", body)
		}
	}
}

func TestFailOpenTurnsAPanicIntoAnAllow(t *testing.T) {
	var stderr bytes.Buffer

	code := FailOpen(&stderr, func() int {
		panic("the hook went wrong")
	})

	if code != 0 {
		t.Errorf("a panic must allow the tool call, got exit %d", code)
	}
	if !strings.Contains(stderr.String(), "failed open") {
		t.Errorf("the failure was not reported: %q", stderr.String())
	}
}

func TestFailOpenStdinAllowsAMalformedPayload(t *testing.T) {
	var stderr bytes.Buffer

	code := FailOpenStdin(&stderr, strings.NewReader("not json"), func(*Payload) int {
		t.Error("the hook must not run on an unreadable payload")
		return 2
	})

	if code != 0 {
		t.Errorf("an unreadable payload must allow the tool call, got exit %d", code)
	}
}

func TestFailOpenStdinPassesAGoodPayload(t *testing.T) {
	var stderr bytes.Buffer

	code := FailOpenStdin(&stderr, strings.NewReader(`{"tool_name":"Edit"}`), func(p *Payload) int {
		if p.ToolName != "Edit" {
			t.Errorf("the tool name is %q", p.ToolName)
		}
		return 2
	})

	if code != 2 {
		t.Errorf("the hook's decision was not returned, got %d", code)
	}
}
