package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/hookproto"
	"github.com/amirtlbyn/frontend-craft/internal/lens"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// hookAgentGate is the PreToolUse hook that watches the agent spawns.
//
// It does two things (PLAN.md §6.3):
//
//	records the spawn, so Gate B cannot be faked by a review round that
//	nobody performed
//	refuses a cheap model for a coder when the spec carries `Risk: high`
//
// The admission is written before the agent runs; completion evidence is
// added only by hookAgentGateCompletion after a successful result.
func hookAgentGate(payload *hookproto.Payload, stdout, stderr io.Writer) int {
	if hooksDisabled() || payload == nil || payload.HookEventName != hookproto.EventPreToolUse {
		return 0
	}

	switch payload.ToolName {
	case "Agent", "Task":
	default:
		return 0
	}

	input := payload.WriteInput()
	agent := strings.TrimSpace(input.SubagentType)
	if agent == "" {
		// A spawn the plugin cannot name is a spawn it cannot rule on. It is
		// allowed: the gate that cannot read the call is not a gate.
		return 0
	}

	store, root := hookStore(payload)

	model := strings.TrimSpace(input.Model)
	if model == "" {
		model = agentModel(agent)
	}

	risk := activeRisk(root)
	if isCoderAgent(agent) && risk == lens.RiskHigh && cheapModel(model) {
		reason := fmt.Sprintf(
			"The active spec carries `Risk: high`, and the coder would run on the cheap model %q.\n"+
				"A high-risk change needs a capable model: the money maths, the state transitions and\n"+
				"the security boundary are exactly what a cheap model gets wrong.\n"+
				"Action: spawn the coder on a capable model, e.g. `model: sonnet` in the agent's\n"+
				"definition, or name a capable model in the task.\n"+
				"Nothing was spawned.",
			model)
		return hookproto.WriteDecision(stdout, stderr, hookproto.EventPreToolUse, hookproto.Deny, reason)
	}

	spawn := state.Spawn{
		ID:          payload.ToolUseID,
		Agent:       agent,
		Model:       model,
		SessionID:   payload.SessionID,
		Description: input.Description,
		At:          state.Now(),
	}
	if spawn.SessionID == "" {
		spawn.SessionID = store.CurrentSessionID()
	}
	if err := store.AddSpawn(spawn); err != nil {
		hookError(stderr, err)
	}

	return 0
}

// hookAgentGateCompletion turns only a successful correlated Agent/Task result
// into spawn evidence. Admission and completion are separate events so a
// cancelled or timed-out reviewer cannot satisfy Gate B.
func hookAgentGateCompletion(payload *hookproto.Payload, stdout, stderr io.Writer) int {
	if hooksDisabled() || payload == nil || (payload.ToolName != "Agent" && payload.ToolName != "Task") {
		return 0
	}
	if payload.HookEventName != hookproto.EventPostToolUse && payload.HookEventName != hookproto.EventPostToolUseFailure {
		return 0
	}
	if payload.HookEventName == hookproto.EventPostToolUseFailure || strings.TrimSpace(payload.ToolError) != "" || strings.TrimSpace(payload.Error) != "" {
		return 0
	}
	completion, success := agentResult(payload)
	if !success {
		return 0
	}
	store, _ := hookStore(payload)
	sessionID := payload.SessionID
	if sessionID == "" {
		sessionID = store.CurrentSessionID()
	}
	_, err := store.CompleteSpawn(payload.ToolUseID, sessionID, completion.ResultID, completion.TranscriptSHA256, completion.ReviewContentSHA256)
	if err != nil {
		hookError(stderr, err)
	}
	return 0
}

type agentCompletion struct {
	ResultID            string
	TranscriptSHA256    string
	ReviewContentSHA256 string
}

func agentResult(payload *hookproto.Payload) (agentCompletion, bool) {
	raw := payload.ToolResult
	if len(raw) == 0 {
		raw = payload.ToolResponse
	}
	if len(strings.TrimSpace(string(raw))) == 0 || string(raw) == "null" {
		return agentCompletion{}, false
	}

	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil || object == nil || len(object) == 0 {
		return agentCompletion{}, false
	}

	for _, key := range []string{"is_error", "isError", "cancelled", "canceled", "timed_out", "timedOut"} {
		if value, ok := object[key].(bool); ok && value {
			return agentCompletion{}, false
		}
	}
	successful := false
	for _, key := range []string{"success", "ok"} {
		value, ok := object[key].(bool)
		if !ok {
			continue
		}
		if !value {
			return agentCompletion{}, false
		}
		successful = true
	}
	completedStatus := false
	if status, ok := object["status"].(string); ok {
		switch strings.ToLower(strings.TrimSpace(status)) {
		case "failed", "failure", "cancelled", "canceled", "timeout", "timed_out", "timedout", "error":
			return agentCompletion{}, false
		case "completed":
			completedStatus = true
		}
	}
	if !successful && !completedStatus {
		return agentCompletion{}, false
	}

	resultID := ""
	for _, key := range []string{"result_id", "resultId", "id"} {
		if value, ok := object[key].(string); ok && strings.TrimSpace(value) != "" {
			resultID = strings.TrimSpace(value)
			break
		}
	}
	if resultID == "" {
		return agentCompletion{}, false
	}

	transcriptSHA256, ok := completionTranscriptDigest(payload, raw, object)
	if !ok {
		return agentCompletion{}, false
	}
	reviewRaw, ok := object["review"]
	if !ok {
		return agentCompletion{}, false
	}
	reviewBytes, err := json.Marshal(reviewRaw)
	if err != nil {
		return agentCompletion{}, false
	}
	var document reviewDocument
	if err := json.Unmarshal(reviewBytes, &document); err != nil {
		return agentCompletion{}, false
	}
	reviewContentSHA256, ok := canonicalReviewContent(&document)
	if !ok {
		return agentCompletion{}, false
	}
	return agentCompletion{ResultID: resultID, TranscriptSHA256: transcriptSHA256, ReviewContentSHA256: reviewContentSHA256}, true
}

func completionTranscriptDigest(payload *hookproto.Payload, raw json.RawMessage, object map[string]any) (string, bool) {
	if path := strings.TrimSpace(payload.TranscriptPath); path != "" {
		digest := state.FileDigest(path)
		return digest, digest != ""
	}
	if transcript, ok := object["transcript"]; ok {
		if value, ok := transcript.(string); ok {
			if value == "" {
				return "", false
			}
			return state.Digest([]byte(value)), true
		}
		data, err := json.Marshal(transcript)
		if err == nil && len(data) > 0 {
			return state.Digest(data), true
		}
	}
	// Some adapters expose only the structured result. Hash those bytes rather
	// than trusting a caller-supplied digest; the runtime owns this receipt.
	if len(raw) == 0 {
		return "", false
	}
	return state.Digest(raw), true
}

// cheapModels are the model names that are too cheap for a high-risk coder.
//
// The match is on the model id: "claude-3-5-haiku", "gpt-4o-mini" and
// "flash" are cheap, "claude-sonnet-4-5" is not.
var cheapModels = []string{"haiku", "mini", "nano", "small", "flash", "lite", "instant"}

// cheapModel reports whether a model is too cheap for a high-risk change.
//
// An unknown model is not a cheap one: refusing every model the plugin does
// not know would block the developer's own configuration.
func cheapModel(model string) bool {
	if model == "" {
		return false
	}
	lower := strings.ToLower(model)
	for _, cheap := range cheapModels {
		if strings.Contains(lower, cheap) {
			return true
		}
	}
	return false
}

// isCoderAgent reports whether an agent name is a coder.
func isCoderAgent(agent string) bool {
	return strings.Contains(strings.ToLower(agent), "coder")
}

// agentModel reads the model out of an agent definition.
//
// The agent definitions carry the model in their frontmatter, so the hook
// knows what a spawn would really run on even when the caller names no
// model. Only the frontmatter is read: a "model:" line in the body is
// prose, not a setting.
func agentModel(agent string) string {
	path := filepath.Join(pluginRoot(""), "agents", agent+".md")
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}

	inFrontmatter := false
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" {
			if !inFrontmatter {
				inFrontmatter = true
				continue
			}
			break
		}
		if !inFrontmatter {
			continue
		}
		if !strings.HasPrefix(trimmed, "model:") {
			continue
		}
		return strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "model:")), `"'`)
	}
	return ""
}
