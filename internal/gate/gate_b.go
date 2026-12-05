package gate

import (
	"fmt"
	"strings"
	"time"

	"github.com/amirtlbyn/frontend-craft/internal/lens"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// GateBResult is the verdict of Gate B.
type GateBResult struct {
	// OK is true when the review supports the claim.
	OK bool `json:"ok"`
	// Reasons say what is missing, in the order a developer should fix it.
	Reasons []string `json:"reasons,omitempty"`
	// Floor are the lenses the diff earns.
	Floor []string `json:"floor,omitempty"`
	// Covered are the lenses that ran.
	Covered []string `json:"covered,omitempty"`
	// Missing are the floor lenses that did not run.
	Missing []string `json:"missing,omitempty"`
	// Rounds is how many review rounds the session has.
	Rounds int `json:"rounds"`
	// Reviewers is how many reviewer spawns the session has.
	Reviewers int `json:"reviewers"`
}

// EvaluateGateB checks the recorded review against Gate B.
//
// Gate B has three requirements (PLAN.md §12):
//
//  1. a review round is recorded, and a reviewer subagent really ran
//  2. the lenses that ran cover the lens floor of the diff
//  3. no finding is Confirmed-Critical or Confirmed-High and unadjudicated
//
// The first one is the one that stops the faking: a round with no spawn
// behind it is a round nobody performed.
func EvaluateGateB(floor *lens.Floor, reviews []state.Review, spawns []state.Spawn, findings []state.Finding, sessionID string) GateBResult {
	result := GateBResult{}

	if floor != nil {
		result.Floor = floor.LensNames()
	}

	// The lenses that ran.
	covered := map[lens.Name]bool{}
	for _, review := range reviews {
		for _, name := range review.Lenses {
			parsed, ok := lens.ParseName(name)
			if !ok {
				continue
			}
			covered[parsed] = true
		}
	}
	coveredNames := make([]lens.Name, 0, len(covered))
	for name := range covered {
		coveredNames = append(coveredNames, name)
	}
	result.Covered = lens.Names(lens.Sort(coveredNames))
	result.Rounds = len(reviews)

	// The reviewers that really ran.
	reviewers := reviewerSpawns(spawns, sessionID)
	result.Reviewers = len(reviewers)

	// A diff with nothing in it has nothing to review. The finding check
	// still runs: a finding waiting for a ruling does not stop waiting
	// because the branch is quiet.
	reviewable := floor != nil && len(floor.Paths) > 0

	// 1. A review round, and a reviewer behind it.
	switch {
	case !reviewable:
		// Nothing changed: no round is required.
	case len(reviews) == 0:
		result.Reasons = append(result.Reasons,
			"no review round is recorded for this session.\n"+
				"    Action: spawn the reviewer agent, then record the round:\n"+
				"    `frontend-craft review record --lenses <lenses>`")
	case len(reviewers) == 0:
		result.Reasons = append(result.Reasons,
			"no reviewer subagent is recorded, so the review round cannot be trusted.\n"+
				"    A review round with no reviewer behind it is a round nobody performed.\n"+
				"    Action: spawn the reviewer through the agent tool — the agent-gate hook\n"+
				"    records the spawn — and record the round it produced.")
	case !spawnPrecedesRound(reviewers, reviews):
		result.Reasons = append(result.Reasons,
			"the review round was recorded before any reviewer ran.\n"+
				"    Action: spawn the reviewer through the agent tool, and record the round\n"+
				"    after it has finished.")
	}

	// 2. The lenses that ran cover the floor.
	if floor != nil && reviewable {
		missing := floor.Missing(lens.Sort(coveredNames))
		if len(missing) > 0 {
			result.Missing = lens.Names(missing)
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"the lenses that ran do not cover the lens floor: %s are missing.\n"+
					"    The floor is computed from the changed paths:\n"+
					"    `frontend-craft lens floor`\n"+
					"    Action: review the missing lenses and record the round again:\n"+
					"    `frontend-craft review record --lenses %s`",
				strings.Join(result.Missing, ", "),
				strings.Join(append(append([]string{}, result.Covered...), result.Missing...), ",")))
		}
	}

	// 3. No confirmed finding of critical or high severity is unadjudicated.
	for _, finding := range findings {
		if finding.Adjudicated {
			continue
		}
		if finding.Status != state.FindingConfirmed {
			continue
		}
		switch strings.ToLower(finding.Severity) {
		case state.SeverityCritical, state.SeverityHigh:
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"finding %s is Confirmed-%s and is not adjudicated: %s\n"+
					"    Action: fix it, or have the developer rule on it:\n"+
					"    `frontend-craft review adjudicate %s --status accepted --note \"<why>\"`",
				finding.ID, strings.ToUpper(finding.Severity), findingTitle(finding), finding.ID))
		}
	}

	result.OK = len(result.Reasons) == 0
	return result
}

// findingTitle describes a finding in one line.
func findingTitle(finding state.Finding) string {
	if finding.Title != "" {
		return finding.Title
	}
	if finding.Path != "" {
		return finding.Path
	}
	return "no description"
}

// reviewerSpawns returns the reviewer spawns of the session.
func reviewerSpawns(spawns []state.Spawn, sessionID string) []state.Spawn {
	var found []state.Spawn
	for _, spawn := range spawns {
		if !state.IsReviewer(spawn.Agent) {
			continue
		}
		if sessionID != "" && spawn.SessionID != sessionID {
			continue
		}
		found = append(found, spawn)
	}
	return found
}

// spawnPrecedesRound reports whether a reviewer ran before the round was
// recorded.
//
// The order matters: a round recorded before any reviewer ran was written by
// something other than a review.
func spawnPrecedesRound(spawns []state.Spawn, reviews []state.Review) bool {
	var latest time.Time
	for _, review := range reviews {
		when, err := time.Parse(time.RFC3339, review.At)
		if err != nil {
			continue
		}
		if when.After(latest) {
			latest = when
		}
	}
	if latest.IsZero() {
		// The round carries no usable timestamp: it cannot be shown to be
		// forged, so it is not refused on that ground.
		return true
	}

	for _, spawn := range spawns {
		when, err := time.Parse(time.RFC3339, spawn.At)
		if err != nil {
			continue
		}
		if !when.After(latest.Add(time.Second)) {
			return true
		}
	}
	return false
}
