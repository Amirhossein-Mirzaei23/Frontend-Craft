package state

import (
	"fmt"
	"strings"
)

// Review is one review round.
//
// The round is the evidence Gate B reads: the lenses that ran, and the
// findings the reviewer reported. It is recorded by the reviewer through the
// CLI, because the agent may not write the state files directly.
type Review struct {
	// SessionID is the session the round belongs to.
	SessionID string `json:"session_id"`
	// Agent is the agent that ran the round: "reviewer" or "deep-reviewer".
	Agent string `json:"agent,omitempty"`
	// Lenses are the lenses the round covered.
	Lenses []string `json:"lenses"`
	// Findings are the findings the round reported.
	Findings []Finding `json:"findings"`
	// Notes is anything the reviewer wanted to say about the round.
	Notes string `json:"notes,omitempty"`
	// At is when the round was recorded.
	At string `json:"at"`
}

// Finding is one thing the reviewer found.
//
// The status is the reviewer's own judgement: "open" when it is not sure yet,
// "confirmed" when it is a real defect, "rejected" when the developer ruled
// it out. A confirmed finding of severity critical or high blocks the end of
// the session until the developer adjudicates it.
type Finding struct {
	// ID identifies the finding inside the session.
	ID string `json:"id"`
	// Lens is the lens that found it.
	Lens string `json:"lens"`
	// Severity is how bad it is: critical, high, medium or low.
	Severity string `json:"severity"`
	// Status is open, confirmed or rejected.
	Status string `json:"status"`
	// Title says what the finding is, in one line.
	Title string `json:"title,omitempty"`
	// Path is the file the finding is in.
	Path string `json:"path,omitempty"`
	// Line is the line the finding is on.
	Line int `json:"line,omitempty"`
	// At is when the finding was reported.
	At string `json:"at,omitempty"`
	// Adjudicated is true once the developer ruled on the finding.
	Adjudicated bool `json:"adjudicated"`
	// AdjudicatedBy is who ruled on it. Only a human does.
	AdjudicatedBy string `json:"adjudicated_by,omitempty"`
	// AdjudicatedAt is when the ruling was recorded.
	AdjudicatedAt string `json:"adjudicated_at,omitempty"`
	// Adjudication is what the ruling said.
	Adjudication string `json:"adjudication,omitempty"`
}

// The finding statuses.
const (
	// FindingOpen is a finding the reviewer has not ruled on yet.
	FindingOpen = "open"
	// FindingConfirmed is a finding the reviewer believes is real.
	FindingConfirmed = "confirmed"
	// FindingRejected is a finding the developer ruled out.
	FindingRejected = "rejected"
)

// The severities a finding may carry.
const (
	SeverityCritical = "critical"
	SeverityHigh     = "high"
	SeverityMedium   = "medium"
	SeverityLow      = "low"
)

// maxReviews is how many review rounds are kept.
const maxReviews = 50

// Reviews returns every recorded review round, oldest first.
func (s *Store) Reviews() []Review {
	var reviews []Review
	if err := ReadJSON(s.StatePath(ReviewsFile), &reviews); err != nil {
		return nil
	}
	return reviews
}

// AddReview appends a review round.
//
// The round's findings are written to findings.json too, so a finding can be
// adjudicated after the round it came from.
func (s *Store) AddReview(review Review) error {
	reviews := s.Reviews()

	if review.At == "" {
		review.At = Now()
	}
	if review.SessionID == "" {
		review.SessionID = s.CurrentSessionID()
	}
	for index := range review.Findings {
		if review.Findings[index].At == "" {
			review.Findings[index].At = review.At
		}
	}

	reviews = append(reviews, review)
	if len(reviews) > maxReviews {
		reviews = reviews[len(reviews)-maxReviews:]
	}
	if err := WriteJSON(s.StatePath(ReviewsFile), reviews); err != nil {
		return err
	}

	for _, finding := range review.Findings {
		if err := s.UpsertFinding(finding); err != nil {
			return err
		}
	}
	return nil
}

// Findings returns every recorded finding, oldest first.
func (s *Store) Findings() []Finding {
	var findings []Finding
	if err := ReadJSON(s.StatePath(FindingsFile), &findings); err != nil {
		return nil
	}
	return findings
}

// UpsertFinding records a finding, or updates the one with the same ID.
//
// An update never clears an adjudication: the developer's ruling is the
// last word on a finding.
func (s *Store) UpsertFinding(finding Finding) error {
	findings := s.Findings()

	if finding.At == "" {
		finding.At = Now()
	}
	if finding.Status == "" {
		finding.Status = FindingOpen
	}

	for index, existing := range findings {
		if existing.ID != finding.ID {
			continue
		}
		if existing.Adjudicated {
			finding.Adjudicated = true
			finding.AdjudicatedBy = existing.AdjudicatedBy
			finding.AdjudicatedAt = existing.AdjudicatedAt
			finding.Adjudication = existing.Adjudication
		}
		findings[index] = finding
		return WriteJSON(s.StatePath(FindingsFile), findings)
	}

	findings = append(findings, finding)
	return WriteJSON(s.StatePath(FindingsFile), findings)
}

// Adjudicate records the developer's ruling on a finding.
//
// Only a human adjudicates: the approval hook refuses the agent running the
// command, the same way it refuses the agent approving its own spec.
func (s *Store) Adjudicate(id, status, note string) (Finding, error) {
	findings := s.Findings()

	for index, finding := range findings {
		if finding.ID != id {
			continue
		}
		if status == FindingRejected {
			finding.Status = FindingRejected
		}
		finding.Adjudicated = true
		finding.AdjudicatedBy = "developer"
		finding.AdjudicatedAt = Now()
		finding.Adjudication = note
		findings[index] = finding
		if err := WriteJSON(s.StatePath(FindingsFile), findings); err != nil {
			return Finding{}, err
		}
		return finding, nil
	}

	return Finding{}, fmt.Errorf("no finding with the ID %q", id)
}

// BlockingFindings returns the findings that must be adjudicated before the
// session may end: a confirmed finding of severity critical or high.
//
// The developer's ruling is what closes them. A reviewer cannot close its own
// finding, because then the review would say whatever it wanted.
func (s *Store) BlockingFindings() []Finding {
	var blocking []Finding
	for _, finding := range s.Findings() {
		if finding.Adjudicated {
			continue
		}
		if finding.Status != FindingConfirmed {
			continue
		}
		switch strings.ToLower(finding.Severity) {
		case SeverityCritical, SeverityHigh:
			blocking = append(blocking, finding)
		}
	}
	return blocking
}

// SessionReviews returns the review rounds of one session.
//
// A session with no id of its own falls back to every round: the review
// happened, and refusing it because the session was never named would be a
// gate that fails for the wrong reason.
func (s *Store) SessionReviews(sessionID string) []Review {
	reviews := s.Reviews()
	if sessionID == "" {
		return reviews
	}
	var found []Review
	for _, review := range reviews {
		if review.SessionID == sessionID {
			found = append(found, review)
		}
	}
	return found
}
