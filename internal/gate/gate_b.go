package gate

import (
	"fmt"
	"sort"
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

// ReviewBinding is the repository identity a review must match at evaluation.
type ReviewBinding struct {
	SessionID       string
	Spec            string
	SpecDigest      string
	ScenariosDigest string
	Base            string
	FloorDigest     string
	WorkDigest      string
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
func EvaluateGateB(floor *lens.Floor, reviews []state.Review, spawns []state.Spawn, findings []state.Finding, sessionID string, bindings ...ReviewBinding) GateBResult {
	result := GateBResult{}
	if floor != nil {
		result.Floor = floor.LensNames()
	}

	binding := ReviewBinding{SessionID: sessionID}
	if len(bindings) > 0 {
		binding = bindings[0]
		if binding.SessionID == "" {
			binding.SessionID = sessionID
		}
	}
	completed := reviewerSpawns(spawns, binding.SessionID)
	result.Reviewers = len(completed)
	eligible := eligibleReviews(reviews, completed, binding)
	result.Rounds = len(eligible)

	covered := map[lens.Name]bool{}
	for _, review := range eligible {
		for _, name := range review.Lenses {
			parsed, ok := lens.ParseName(name)
			if ok {
				covered[parsed] = true
			}
		}
	}
	coveredNames := make([]lens.Name, 0, len(covered))
	for name := range covered {
		coveredNames = append(coveredNames, name)
	}
	result.Covered = lens.Names(lens.Sort(coveredNames))

	reviewable := floor != nil && len(floor.Paths) > 0
	if reviewable {
		switch {
		case len(eligible) == 0 && len(reviews) == 0:
			result.Reasons = append(result.Reasons,
				"no review round is recorded for this session.\n"+
					"    Action: spawn the reviewer agent, then record the round:")
		case len(completed) == 0:
			result.Reasons = append(result.Reasons,
				"no reviewer subagent is recorded: no successfully completed reviewer subagent is recorded for this session.\n"+
					"    Failed, cancelled, timed-out, or mismatched results are not review evidence.")
		case len(eligible) == 0:
			result.Reasons = append(result.Reasons,
				"no review round is bound to a successfully completed reviewer in the current session.\n"+
					"    Record the round after the reviewer result arrives, using its measured spawn identity.")
		}
	}

	if floor != nil && reviewable {
		missing := floor.Missing(lens.Sort(coveredNames))
		if len(missing) > 0 {
			result.Missing = lens.Names(missing)
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"the lenses that ran do not cover the lens floor: %s are missing.\n"+
					"    Action: review the missing lenses and record the round again:",
				strings.Join(result.Missing, ", ")))
		}
	}

	current := map[string]state.Finding{}
	for _, finding := range findings {
		if binding.SessionID == "" || finding.SessionID != binding.SessionID {
			continue
		}
		current[finding.ID] = finding
	}
	for _, review := range eligible {
		for _, finding := range review.Findings {
			if finding.SessionID != binding.SessionID {
				continue
			}
			if _, ok := current[finding.ID]; !ok {
				current[finding.ID] = finding
			}
		}
	}
	ids := make([]string, 0, len(current))
	for id := range current {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		finding := current[id]
		if finding.Adjudicated || finding.Status != state.FindingConfirmed {
			continue
		}
		switch strings.ToLower(finding.Severity) {
		case state.SeverityCritical, state.SeverityHigh:
			result.Reasons = append(result.Reasons, fmt.Sprintf(
				"finding %s is Confirmed-%s and is not adjudicated: %s\n    Action: fix it, or have the developer rule on it with `frontend-craft review adjudicate %s --status accepted`.",
				finding.ID, strings.ToUpper(finding.Severity), findingTitle(finding), finding.ID))
		}
	}
	result.OK = len(result.Reasons) == 0
	return result
}

// ReviewEligible reports whether a review round is bound to a successfully
// completed reviewer in the current Gate B context.
func ReviewEligible(review state.Review, spawns []state.Spawn, binding ReviewBinding) bool {
	completed := reviewerSpawns(spawns, binding.SessionID)
	return len(eligibleReviews([]state.Review{review}, completed, binding)) == 1
}

func eligibleReviews(reviews []state.Review, spawns []state.Spawn, binding ReviewBinding) []state.Review {
	byID := map[string]state.Spawn{}
	for _, spawn := range spawns {
		byID[spawn.ID] = spawn
	}
	var eligible []state.Review
	for _, review := range reviews {
		if binding.SessionID == "" || review.SessionID != binding.SessionID {
			continue
		}
		spawn, ok := byID[review.SpawnID]
		if !ok || review.SpawnID == "" || review.ResultID == "" || spawn.ResultID != review.ResultID {
			continue
		}
		if spawn.TranscriptSHA256 == "" || spawn.ReviewContentSHA256 == "" || review.ReviewContentSHA256 == "" || review.ReviewContentSHA256 != spawn.ReviewContentSHA256 || state.ReviewContentDigest(review.Lenses, review.Findings, review.Notes) != review.ReviewContentSHA256 {
			continue
		}
		if binding.Spec != "" && (review.Spec != binding.Spec || review.SpecDigest != binding.SpecDigest || review.ScenariosDigest != binding.ScenariosDigest || review.Base != binding.Base || review.FloorDigest != binding.FloorDigest || review.WorkDigest != binding.WorkDigest) {
			continue
		}
		if !spawnPrecedesRound([]state.Spawn{spawn}, []state.Review{review}) {
			continue
		}
		eligible = append(eligible, review)
	}
	return eligible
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
		if !state.IsReviewer(spawn.Agent) || !spawn.Completed || spawn.CompletedAt == "" || spawn.ResultID == "" || spawn.TranscriptSHA256 == "" || spawn.ReviewContentSHA256 == "" {
			continue
		}
		if sessionID == "" || spawn.SessionID != sessionID {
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
		timestamp := spawn.CompletedAt
		if timestamp == "" {
			timestamp = spawn.At
		}
		when, err := time.Parse(time.RFC3339, timestamp)
		if err != nil {
			continue
		}
		if !when.After(latest.Add(time.Second)) {
			return true
		}
	}
	return false
}
