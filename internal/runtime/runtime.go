// Package runtime defines the host-neutral request and response for runtime enforcement.
package runtime

import (
	"encoding/json"
	"fmt"
)

const ProtocolVersion = 1

type Request struct {
	Version       int             `json:"version"`
	Event         string          `json:"event"`
	SessionID     string          `json:"session_id,omitempty"`
	CWD           string          `json:"cwd,omitempty"`
	PluginRoot    string          `json:"plugin_root,omitempty"`
	ToolName      string          `json:"tool_name,omitempty"`
	ToolUseID     string          `json:"tool_use_id,omitempty"`
	ToolArguments json.RawMessage `json:"tool_arguments,omitempty"`
	ToolResult    json.RawMessage `json:"tool_result,omitempty"`
	ToolError     string          `json:"tool_error,omitempty"`
}

type Response struct {
	Version int               `json:"version"`
	Action  string            `json:"action"`
	Reason  string            `json:"reason,omitempty"`
	Event   string            `json:"event,omitempty"`
	State   map[string]string `json:"state,omitempty"`
}

func (r Request) Validate() error {
	if r.Version != ProtocolVersion {
		return fmt.Errorf("unsupported runtime protocol version %d", r.Version)
	}
	if r.Event == "" {
		return fmt.Errorf("event is required")
	}
	return nil
}

func Allow(event string) Response {
	return Response{Version: ProtocolVersion, Action: "allow", Event: event}
}

func Block(event, reason string) Response {
	return Response{Version: ProtocolVersion, Action: "block", Event: event, Reason: reason}
}
