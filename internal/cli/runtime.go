package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	runtimeproto "github.com/amirtlbyn/frontend-craft/internal/runtime"
)

// runRuntimeCheck is the one-shot bridge used by Pi and OMP. Policy remains in
// the existing hook functions; this command only translates the stable wire
// request into the Claude-shaped payload those functions already understand.
func runRuntimeCheck(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "check" {
		fmt.Fprintln(stderr, "frontend-craft runtime: usage: runtime check")
		return 2
	}

	var request runtimeproto.Request
	data, err := io.ReadAll(os.Stdin)
	if err == nil {
		err = json.Unmarshal(data, &request)
	}
	if err != nil {
		writeRuntime(stdout, runtimeproto.Allow(""))
		fmt.Fprintf(stderr, "frontend-craft runtime: malformed request: %v\n", err)
		return 0
	}
	if err := request.Validate(); err != nil {
		fmt.Fprintln(stderr, err)
		writeRuntime(stdout, runtimeproto.Allow(request.Event))
		return 0
	}

	payload := &hookproto.Payload{
		SessionID: request.SessionID, ToolName: request.ToolName,
		ToolInput: request.ToolArguments, ToolUseID: request.ToolUseID,
		CWD: request.CWD, HookEventName: hookEvent(request.Event),
		ToolResult: request.ToolResult, ToolError: request.ToolError,
	}
	if payload.CWD == "" {
		payload.CWD, _ = os.Getwd()
	}

	var code int
	var reason string
	call := func(fn hookFunc) {
		var out, errOut bytes.Buffer
		code = hookproto.FailOpen(stderr, func() int { return fn(payload, &out, &errOut) })
		reason = errOut.String()
		if code == 0 && reason != "" {
			fmt.Fprint(stderr, reason)
		}
		if code != 0 && reason == "" {
			reason = out.String()
		}
	}

	switch request.Event {
	case "pre_tool":
		for _, fn := range runtimePreHooks(payload.ToolName) {
			call(fn)
			if code != 0 {
				break
			}
		}
	case "post_tool", "post_tool_failure":
		switch payload.ToolName {
		case "Bash":
			call(hookGateBashAfter)
		case "Agent", "Task":
			call(hookAgentGateCompletion)
		}
	case "session_stop", "agent_end":
		call(hookVerifyGates)
	case "session_start":
		// Session context is advisory in Claude and has no decision to make.
	default:
		writeRuntime(stdout, runtimeproto.Allow(request.Event))
		return 0
	}

	if code != 0 {
		writeRuntime(stdout, runtimeproto.Block(request.Event, trimReason(reason)))
	} else {
		writeRuntime(stdout, runtimeproto.Allow(request.Event))
	}
	return 0
}

func runtimePreHooks(tool string) []hookFunc {
	switch tool {
	case "Write", "Edit", "MultiEdit", "NotebookEdit":
		return []hookFunc{hookProtectHumanOwned, hookGateSpec, hookProtectApproval, hookComponentGate, hookA11yStatic}
	case "Bash":
		return []hookFunc{hookProtectApproval, hookGateSpec, hookProtectHumanOwned}
	case "Agent", "Task":
		return []hookFunc{hookAgentGate}
	default:
		return nil
	}
}

func hookEvent(event string) string {
	switch event {
	case "pre_tool":
		return hookproto.EventPreToolUse
	case "post_tool":
		return hookproto.EventPostToolUse
	case "post_tool_failure":
		return hookproto.EventPostToolUseFailure
	case "session_stop", "agent_end":
		return hookproto.EventStop
	case "session_start":
		return hookproto.EventSessionStart
	default:
		return event
	}
}

func trimReason(reason string) string {
	for len(reason) > 0 && (reason[len(reason)-1] == '\n' || reason[len(reason)-1] == '\r') {
		reason = reason[:len(reason)-1]
	}
	if reason == "" {
		return "frontend-craft runtime policy denied the call"
	}
	return reason
}

func writeRuntime(w io.Writer, response runtimeproto.Response) {
	_ = json.NewEncoder(w).Encode(response)
}
