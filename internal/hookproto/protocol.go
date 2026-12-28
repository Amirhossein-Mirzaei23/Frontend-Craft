// Package hookproto is the contract between Claude Code and this binary.
//
// A hook is invoked as a subprocess: Claude Code writes a JSON payload to its
// stdin and reads stdout, stderr and the exit code.
//
//	decision | stdout                            | stderr | exit
//	---------|-----------------------------------|--------+------
//	allow    | (nothing — silence keeps the      | —      | 0
//	         |  normal permission system in force)|        |
//	deny     | {"hookSpecificOutput":{...}}       | reason | 2
//	block    | {"hookSpecificOutput":{...}}       | reason | 2
//	report   | {"decision":"block","reason":"…"}  | reason | 2
//	warn     | {"systemMessage":"…"}              | —      | 0
//
// Three channels on purpose: each is sufficient alone, and together they
// survive a change in any single one.
//
// Fail-open is a hard invariant. A hook that crashes, reads a malformed
// payload, or cannot find its config must allow the tool call. A gate that
// locks a developer out of their editor gets uninstalled, and the whole
// enforcement premise collapses with it.
package hookproto

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// Decision is what a hook tells Claude Code to do.
type Decision string

// The five decisions.
const (
	// Allow lets the tool call through.
	Allow Decision = "allow"
	// Deny refuses the tool call, before it happens.
	Deny Decision = "deny"
	// Block stops the session, at the Stop event.
	Block Decision = "block"
	// Report marks the tool call as failed, after it happened.
	Report Decision = "report"
	// Warn tells the developer something, and changes nothing.
	Warn Decision = "warn"
)

// The hook events the plugin answers to.
const (
	EventSessionStart       = "SessionStart"
	EventPreToolUse         = "PreToolUse"
	EventPostToolUse        = "PostToolUse"
	EventPostToolUseFailure = "PostToolUseFailure"
	EventStop               = "Stop"
)

// Payload is what Claude Code writes to a hook's stdin.
//
// Only the fields the plugin reads are named. Unknown fields are ignored, so
// a Claude Code that grows a field does not break the hook.
type Payload struct {
	SessionID      string          `json:"session_id"`
	ToolName       string          `json:"tool_name"`
	ToolInput      json.RawMessage `json:"tool_input"`
	ToolUseID      string          `json:"tool_use_id"`
	CWD            string          `json:"cwd"`
	HookEventName  string          `json:"hook_event_name"`
	TranscriptPath string          `json:"transcript_path"`
	StopHookActive bool            `json:"stop_hook_active"`
	PermissionMode string          `json:"permission_mode"`
	// ToolResult and ToolError are populated by non-Claude host adapters.
	// Claude names the successful PostToolUse value tool_response and its
	// failure text error; both aliases remain optional for older hosts.
	ToolResult   json.RawMessage `json:"tool_result,omitempty"`
	ToolResponse json.RawMessage `json:"tool_response,omitempty"`
	ToolError    string          `json:"tool_error,omitempty"`
	Error        string          `json:"error,omitempty"`
}

// ToolInput is the part of the payload that describes the tool call.
type ToolInput struct {
	// FilePath is the file the tool writes, for Write and Edit.
	FilePath string `json:"file_path"`
	// NotebookPath is the notebook the tool writes, for NotebookEdit.
	NotebookPath string `json:"notebook_path"`
	// Command is the shell command, for Bash.
	Command string `json:"command"`
	// Content is the new content, for Write.
	Content string `json:"content"`
	// NewSource is the complete notebook source, for NotebookEdit.
	NewSource string `json:"new_source"`
	// OldString and NewString are the replacement pair, for Edit.
	OldString string `json:"old_string"`
	NewString string `json:"new_string"`
	// Edits is the replacement list, for MultiEdit.
	Edits []MultiEdit `json:"edits"`
	// SubagentType is the agent that is being spawned, for Agent and Task.
	SubagentType string `json:"subagent_type"`
	// Description is the task's one-line description, for Agent and Task.
	Description string `json:"description"`
	// Prompt is the task's prompt, for Agent and Task.
	Prompt string `json:"prompt"`
	// Model is the model the agent should run on, when the caller names one.
	Model string `json:"model"`
}

// MultiEdit is one replacement in a MultiEdit tool call.
type MultiEdit struct {
	OldString string `json:"old_string"`
	NewString string `json:"new_string"`
}

// WriteInput returns the tool input of the payload.
func (p *Payload) WriteInput() ToolInput {
	var input ToolInput
	if p == nil || len(p.ToolInput) == 0 {
		return input
	}
	_ = json.Unmarshal(p.ToolInput, &input)
	return input
}

// ReadPayload reads a hook payload.
//
// It returns an error on a malformed payload. The caller must fail open on
// that error, never block.
func ReadPayload(r io.Reader) (*Payload, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("empty payload")
	}

	var payload Payload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

// hookSpecificOutput is the per-event part of a decision.
type hookSpecificOutput struct {
	HookEventName            string `json:"hookEventName"`
	PermissionDecision       string `json:"permissionDecision,omitempty"`
	PermissionDecisionReason string `json:"permissionDecisionReason,omitempty"`
	Decision                 string `json:"decision,omitempty"`
	Reason                   string `json:"reason,omitempty"`
}

// response is what a hook writes to stdout.
type response struct {
	HookSpecificOutput *hookSpecificOutput `json:"hookSpecificOutput,omitempty"`
	Decision           string              `json:"decision,omitempty"`
	Reason             string              `json:"reason,omitempty"`
	SystemMessage      string              `json:"systemMessage,omitempty"`
}

// WriteDecision writes a decision and returns the exit code.
//
// The exit code is the contract: 0 allows, 2 denies. The stdout JSON and the
// stderr reason are each sufficient on their own.
func WriteDecision(stdout, stderr io.Writer, event string, decision Decision, reason string) int {
	switch decision {
	case Deny:
		writeJSON(stdout, response{
			HookSpecificOutput: &hookSpecificOutput{
				HookEventName:            event,
				PermissionDecision:       "deny",
				PermissionDecisionReason: reason,
			},
		})
		fmt.Fprintln(stderr, reason)
		return 2

	case Block:
		writeJSON(stdout, response{
			HookSpecificOutput: &hookSpecificOutput{
				HookEventName: event,
				Decision:      "block",
				Reason:        reason,
			},
		})
		fmt.Fprintln(stderr, reason)
		return 2

	case Report:
		writeJSON(stdout, response{Decision: "block", Reason: reason})
		fmt.Fprintln(stderr, reason)
		return 2

	case Warn:
		writeJSON(stdout, response{SystemMessage: reason})
		return 0

	default:
		// Allow is silence with exit 0. Silence keeps the normal permission
		// system in force.
		return 0
	}
}

// writeJSON writes a response, ignoring a broken pipe.
func writeJSON(w io.Writer, payload response) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	fmt.Fprintln(w, string(data))
}

// FailOpen runs a hook and turns a panic into an allow.
//
// Every hook wraps its decision in this. The one deliberate exception lives
// in the shell scanner: a Bash command whose text cannot be parsed is denied
// while the gate is shut, because that command might be a write.
func FailOpen(stderr io.Writer, hook func() int) (code int) {
	defer func() {
		if r := recover(); r != nil {
			code = 0
			fmt.Fprintf(stderr, "frontend-craft: the hook failed open: %v\n", r)
		}
	}()
	return hook()
}

// FailOpenStdin runs a hook that reads a payload from stdin.
//
// A payload that cannot be read or parsed is an allow, not a deny: the hook
// cannot know what the tool call was, and a gate that guesses is worse than
// no gate.
func FailOpenStdin(stderr io.Writer, stdin io.Reader, hook func(*Payload) int) int {
	return FailOpen(stderr, func() int {
		payload, err := ReadPayload(stdin)
		if err != nil {
			fmt.Fprintf(stderr, "frontend-craft: unreadable payload, allowing: %v\n", err)
			return 0
		}
		return hook(payload)
	})
}

// Stderr is the process's standard error, for the wrappers above.
func Stderr() io.Writer { return os.Stderr }
