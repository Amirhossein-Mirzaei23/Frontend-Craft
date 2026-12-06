package gate

import "strings"

// Check tiers are part of the Gate A contract.
const (
	TierRequired    = "required"
	TierConditional = "conditional"
	TierDeep        = "deep"
)

var deepGroups = map[string]bool{
	"e2e": true, "a11y": true, "accessibility": true,
	"lighthouse": true, "lighthouse-ci": true, "performance": true,
	"bundle": true, "bundle-analysis": true, "storybook": true,
	"storybook-test-runner": true,
}

// TierForGroup deterministically classifies a recorded or configured label.
func TierForGroup(group string) string {
	group = strings.ToLower(strings.TrimSpace(group))
	if deepGroups[group] {
		return TierDeep
	}
	if group == "build" {
		return TierConditional
	}
	return TierRequired
}

// IsDeepGroup reports whether a label names one of the PLAN §12 deep checks.
func IsDeepGroup(group string) bool { return deepGroups[strings.ToLower(strings.TrimSpace(group))] }
