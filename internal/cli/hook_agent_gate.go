package cli

import (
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
// The record is written before the agent runs, because the record is the
// evidence that the agent ran at all.
func hookAgentGate(payload *hookproto.Payload, stdout, stderr io.Writer) int {
	if hooksDisabled() {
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
