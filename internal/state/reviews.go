package state

import (
	"encoding/json"
	"fmt"
	"sort"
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
	// SpawnID identifies the completed reviewer admission that produced this round.
	SpawnID string `json:"spawn_id,omitempty"`
	// ResultID identifies the successful reviewer result.
	ResultID string `json:"result_id,omitempty"`
	// TranscriptSHA256 identifies the host transcript used for this round.
	TranscriptSHA256 string `json:"transcript_sha256,omitempty"`
	// ReviewContentSHA256 binds this stored document to the runtime receipt.
	ReviewContentSHA256 string `json:"review_content_sha256,omitempty"`
	// Spec is the active spec name at review time.
	Spec string `json:"spec,omitempty"`
	// SpecDigest and ScenariosDigest bind the round to exact approved bytes.
	SpecDigest      string `json:"spec_digest,omitempty"`
	ScenariosDigest string `json:"scenarios_digest,omitempty"`
	// Base is the session base used for the floor and work digest.
	Base string `json:"base,omitempty"`
	// FloorDigest identifies the exact lens floor reviewed.
	FloorDigest string `json:"floor_digest,omitempty"`
	// WorkDigest identifies the current repository work at review time.
	WorkDigest string `json:"work_digest,omitempty"`
}

// ReviewContentDigest returns the canonical digest of the structured review
// content. Runtime receipts and recorded rounds use the same projection so
// metadata such as session IDs and timestamps cannot alter the content hash.
func ReviewContentDigest(lenses []string, findings []Finding, notes string) string {
	canonicalLenses := append([]string(nil), lenses...)
	for index := range canonicalLenses {
		canonicalLenses[index] = strings.TrimSpace(canonicalLenses[index])
	}
	sort.Strings(canonicalLenses)

	type canonicalFinding struct {
		ID       string `json:"id"`
		Lens     string `json:"lens"`
		Severity string `json:"severity"`
		Status   string `json:"status"`
		Title    string `json:"title"`
		Path     string `json:"path"`
		Line     int    `json:"line"`
	}
	canonicalFindings := make([]canonicalFinding, 0, len(findings))
	for _, finding := range findings {
		canonicalFindings = append(canonicalFindings, canonicalFinding{
			ID: finding.ID, Lens: finding.Lens, Severity: finding.Severity, Status: finding.Status,
			Title: finding.Title, Path: finding.Path, Line: finding.Line,
		})
	}
	sort.SliceStable(canonicalFindings, func(i, j int) bool {
		if canonicalFindings[i].ID != canonicalFindings[j].ID {
			return canonicalFindings[i].ID < canonicalFindings[j].ID
		}
		return canonicalFindings[i].Lens < canonicalFindings[j].Lens
	})
	payload := struct {
		Lenses   []string           `json:"lenses"`
		Findings []canonicalFinding `json:"findings"`
		Notes    string             `json:"notes,omitempty"`
	}{Lenses: canonicalLenses, Findings: canonicalFindings, Notes: notes}
	data, _ := json.Marshal(payload)
	return Digest(data)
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
	// SessionID binds the finding and its adjudication to the review session.
	SessionID string `json:"session_id"`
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
		review.Findings[index].SessionID = review.SessionID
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

	if finding.SessionID == "" {
		finding.SessionID = s.CurrentSessionID()
	}
	if finding.At == "" {
		finding.At = Now()
	}
	if finding.Status == "" {
		finding.Status = FindingOpen
	}

	for index, existing := range findings {
		if existing.ID != finding.ID || existing.SessionID != finding.SessionID {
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
	sessionID := s.CurrentSessionID()

	for index, finding := range findings {
		if finding.ID != id || finding.SessionID != sessionID {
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
	return s.SessionBlockingFindings(s.CurrentSessionID())
}

// SessionFindings returns only findings bound to the requested session.
func (s *Store) SessionFindings(sessionID string) []Finding {
	var found []Finding
	for _, finding := range s.Findings() {
		if finding.SessionID == sessionID {
			found = append(found, finding)
		}
	}
	return found
}

// SessionBlockingFindings returns unresolved high-severity findings bound to a
// session.
func (s *Store) SessionBlockingFindings(sessionID string) []Finding {
	var blocking []Finding
	for _, finding := range s.SessionFindings(sessionID) {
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

// SessionReviews returns only review rounds belonging to the requested
// current session. Historical or sessionless rounds are diagnostics, never
// current Gate B evidence.
func (s *Store) SessionReviews(sessionID string) []Review {
	if sessionID == "" {
		return nil
	}
	reviews := s.Reviews()
	var found []Review
	for _, review := range reviews {
		if review.SessionID == sessionID {
			found = append(found, review)
		}
	}
	return found
}
