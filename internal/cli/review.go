package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/gate"
	"github.com/amirtlbyn/frontend-craft/internal/lens"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// runReview dispatches the review subcommands.
//
// The reviewer agent records its round with `review record`; the developer
// rules on the findings with `review adjudicate`. The split is the point:
// the reviewer may not close its own finding.
func runReview(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "frontend-craft review: missing subcommand")
		fmt.Fprintln(stderr, "  frontend-craft review record|status|adjudicate")
		return 2
	}

	switch args[0] {
	case "record":
		return runReviewRecord(args[1:], stdout, stderr)
	case "status":
		return runReviewStatus(args[1:], stdout, stderr)
	case "adjudicate":
		return runReviewAdjudicate(args[1:], stdout, stderr)
	}

	fmt.Fprintf(stderr, "frontend-craft review: unknown subcommand %q\n", args[0])
	return 2
}

// reviewDocument is the JSON shape of a review round.
//
// It is the shape `review record --file` reads, and the shape the reviewer
// agent writes.
type reviewDocument struct {
	Lenses           []string        `json:"lenses"`
	Findings         []state.Finding `json:"findings"`
	Notes            string          `json:"notes,omitempty"`
	Agent            string          `json:"agent,omitempty"`
	ResultID         string          `json:"result_id,omitempty"`
	TranscriptSHA256 string          `json:"transcript_sha256,omitempty"`
}

// runReviewRecord records a review round.
func runReviewRecord(args []string, stdout, stderr io.Writer) int {
	lensFlag, rest, _ := splitFlag(args, "--lenses")
	notes, rest, _ := splitFlag(rest, "--notes")
	// Caller-supplied agent/session values remain accepted for compatibility,
	// but are never used as evidence; identity is measured from host state.
	_, rest, _ = splitFlag(rest, "--agent")
	_, rest, _ = splitFlag(rest, "--session")
	spawnID, rest, _ := splitFlag(rest, "--spawn-id")
	if spawnID == "" {
		spawnID, rest, _ = splitFlag(rest, "--spawn")
	}
	file, rest, _ := splitFlag(rest, "--file")
	cwdFlag, rest, _ := splitFlag(rest, "--cwd")
	findingFlags, rest := splitRepeated(rest, "--finding")

	if len(rest) > 0 {
		fmt.Fprintf(stderr, "frontend-craft review record: unexpected argument %q\n", rest[0])
		return 2
	}

	document := reviewDocument{}
	if file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintf(stderr, "frontend-craft review record: cannot read %s: %v\n", file, err)
			return 1
		}
		if err := json.Unmarshal(data, &document); err != nil {
			fmt.Fprintf(stderr, "frontend-craft review record: %s is not a review document: %v\n", file, err)
			return 2
		}
	}

	if lensFlag != "" {
		document.Lenses = append(document.Lenses, splitList(lensFlag)...)
	}
	if notes != "" {
		document.Notes = notes
	}

	for _, raw := range findingFlags {
		var finding state.Finding
		if err := json.Unmarshal([]byte(raw), &finding); err != nil {
			fmt.Fprintf(stderr, "frontend-craft review record: --finding is not a finding object: %v\n", err)
			return 2
		}
		document.Findings = append(document.Findings, finding)
	}

	names := make([]string, 0, len(document.Lenses))
	for _, name := range document.Lenses {
		parsed, ok := lens.ParseName(name)
		if !ok {
			fmt.Fprintf(stderr, "frontend-craft review record: %q is not a lens\n", name)
			fmt.Fprintln(stderr, "  the eight lenses: "+strings.Join(lens.Names(lens.All), ", "))
			return 2
		}
		names = append(names, string(parsed))
	}
	if len(names) == 0 {
		fmt.Fprintln(stderr, "frontend-craft review record: the round covered no lens.")
		fmt.Fprintln(stderr, "  Action: name the lenses the round covered, e.g. --lenses spec,style")
		return 2
	}

	for index := range document.Findings {
		finding := &document.Findings[index]
		if finding.ID == "" {
			finding.ID = fmt.Sprintf("F-%d", index+1)
		}
		if finding.Status == "" {
			finding.Status = state.FindingOpen
		}
		switch finding.Status {
		case state.FindingOpen, state.FindingConfirmed, state.FindingRejected:
		default:
			fmt.Fprintf(stderr, "frontend-craft review record: finding %s has the status %q\n", finding.ID, finding.Status)
			fmt.Fprintln(stderr, "  the statuses are: open, confirmed, rejected")
			return 2
		}

		parsed, ok := lens.ParseName(finding.Lens)
		if !ok {
			fmt.Fprintf(stderr, "frontend-craft review record: finding %s names the lens %q\n", finding.ID, finding.Lens)
			fmt.Fprintln(stderr, "  the eight lenses: "+strings.Join(lens.Names(lens.All), ", "))
			return 2
		}
		finding.Lens = string(parsed)

		if finding.Severity == "" {
			finding.Severity = state.SeverityMedium
		}
		finding.Severity = strings.ToLower(finding.Severity)
		switch finding.Severity {
		case state.SeverityCritical, state.SeverityHigh, state.SeverityMedium, state.SeverityLow:
		default:
			fmt.Fprintf(stderr, "frontend-craft review record: finding %s has the severity %q\n", finding.ID, finding.Severity)
			fmt.Fprintln(stderr, "  the severities are: critical, high, medium, low")
			return 2
		}

		// The severity ceiling of the lens is what the lens may report. A
		// finding above the ceiling is clamped to it: the finding is kept,
		// and the gate still sees it.
		if ceiling := parsed.Ceiling(); lens.SeverityRank(lens.Severity(finding.Severity)) < lens.SeverityRank(ceiling) {
			fmt.Fprintf(stdout, "note: finding %s was reported as %s; the %s lens may report %s at most.\n",
				finding.ID, finding.Severity, parsed, ceiling)
			finding.Severity = string(ceiling)
		}
	}

	store, root := hostStore(cwdFlag)
	if err := store.EnsureDirs(); err != nil {
		fmt.Fprintf(stderr, "frontend-craft review record: %v\n", err)
		return 1
	}

	current := store.ReadSession()
	if current.SessionID == "" {
		fmt.Fprintln(stderr, "frontend-craft review record: no current host session is recorded")
		return 1
	}
	completed := store.CompletedReviewerSpawns(current.SessionID)
	var measured state.Spawn
	for _, candidate := range completed {
		if spawnID != "" && candidate.ID != spawnID {
			continue
		}
		if measured.ID != "" {
			fmt.Fprintln(stderr, "frontend-craft review record: more than one completed reviewer; pass --spawn-id")
			return 2
		}
		measured = candidate
	}
	if measured.ID == "" {
		fmt.Fprintln(stderr, "frontend-craft review record: no successfully completed reviewer matches the current session")
		return 1
	}
	if document.ResultID != "" && document.ResultID != measured.ResultID {
		fmt.Fprintln(stderr, "frontend-craft review record: review result ID does not match the measured reviewer result")
		return 1
	}
	if document.TranscriptSHA256 != "" && document.TranscriptSHA256 != measured.TranscriptSHA256 {
		fmt.Fprintln(stderr, "frontend-craft review record: transcript digest does not match the measured reviewer transcript")
		return 1
	}
	contentDigest, ok := canonicalReviewContent(&document)
	if !ok || measured.ReviewContentSHA256 == "" || contentDigest != measured.ReviewContentSHA256 {
		fmt.Fprintln(stderr, "frontend-craft review record: review content is not bound to the measured reviewer receipt")
		return 1
	}
	context, err := computeLensContext(root)
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft review record: cannot compute current lens floor: %v\n", err)
		return 1
	}
	binding := currentReviewBinding(root, store, context.Floor)
	review := state.Review{
		SessionID: current.SessionID,
		Agent:     measured.Agent,
		Lenses:    names,
		Findings:  document.Findings,
		Notes:     document.Notes,
		SpawnID:   measured.ID, ResultID: measured.ResultID, TranscriptSHA256: measured.TranscriptSHA256,
		ReviewContentSHA256: contentDigest,
		Spec:                binding.Spec, SpecDigest: binding.SpecDigest, ScenariosDigest: binding.ScenariosDigest,
		Base: binding.Base, FloorDigest: binding.FloorDigest, WorkDigest: binding.WorkDigest,
	}
	if err := store.AddReview(review); err != nil {
		fmt.Fprintf(stderr, "frontend-craft review record: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "review recorded\n")
	fmt.Fprintf(stdout, "  lenses: %s\n", strings.Join(names, ", "))
	fmt.Fprintf(stdout, "  findings: %d\n", len(document.Findings))
	for _, finding := range document.Findings {
		fmt.Fprintf(stdout, "  %-8s %-10s %-9s %s\n", finding.ID, finding.Lens, finding.Severity, finding.Title)
	}
	return 0
}

func currentReviewBinding(root string, store *state.Store, floor *lens.Floor) gate.ReviewBinding {
	session := store.ReadSession()
	specName := store.ActiveSpecName()
	if specName == "" {
		specName = session.Spec
	}
	binding := gate.ReviewBinding{SessionID: session.SessionID, Spec: specName}
	if specName != "" {
		binding.SpecDigest = state.FileDigest(filepath.Join(store.SpecsDir(), specName, "spec.md"))
		binding.ScenariosDigest = state.FileDigest(filepath.Join(store.SpecsDir(), specName, "scenarios.md"))
	}
	if floor != nil {
		binding.Base = floor.Base
		if session.Base != "" {
			binding.Base = session.Base
		}
		data, _ := json.Marshal(floor)
		binding.FloorDigest = state.Digest(data)
	}
	binding.WorkDigest = state.CurrentWorkDigest(root, binding.Base)
	return binding
}

func canonicalReviewContent(document *reviewDocument) (string, bool) {
	if document == nil || len(document.Lenses) == 0 {
		return "", false
	}
	names := make([]string, 0, len(document.Lenses))
	for _, name := range document.Lenses {
		parsed, ok := lens.ParseName(name)
		if !ok {
			return "", false
		}
		names = append(names, string(parsed))
	}
	for index := range document.Findings {
		finding := &document.Findings[index]
		if finding.ID == "" {
			finding.ID = fmt.Sprintf("F-%d", index+1)
		}
		if finding.Status == "" {
			finding.Status = state.FindingOpen
		}
		if finding.Status != state.FindingOpen && finding.Status != state.FindingConfirmed && finding.Status != state.FindingRejected {
			return "", false
		}
		parsed, ok := lens.ParseName(finding.Lens)
		if !ok {
			return "", false
		}
		finding.Lens = string(parsed)
		if finding.Severity == "" {
			finding.Severity = state.SeverityMedium
		}
		finding.Severity = strings.ToLower(finding.Severity)
		if finding.Severity != state.SeverityCritical && finding.Severity != state.SeverityHigh && finding.Severity != state.SeverityMedium && finding.Severity != state.SeverityLow {
			return "", false
		}
		parsedSeverity := lens.Severity(finding.Severity)
		if lens.SeverityRank(parsedSeverity) < lens.SeverityRank(parsed.Ceiling()) {
			finding.Severity = string(parsed.Ceiling())
		}
	}
	document.Lenses = names
	return state.ReviewContentDigest(document.Lenses, document.Findings, document.Notes), true
}

// runReviewStatus prints the recorded rounds and findings.
func runReviewStatus(args []string, stdout, stderr io.Writer) int {
	_, rest, wantJSON := splitFlag(args, "--json")
	cwdFlag, rest, _ := splitFlag(rest, "--cwd")
	if len(rest) > 0 {
		fmt.Fprintf(stderr, "frontend-craft review status: unexpected argument %q\n", rest[0])
		return 2
	}

	store, _ := hostStore(cwdFlag)
	reviews := store.Reviews()
	findings := store.Findings()

	if wantJSON {
		writeJSONTo(stdout, map[string]any{"reviews": reviews, "findings": findings})
		return 0
	}

	if len(reviews) == 0 {
		fmt.Fprintln(stdout, "no review round is recorded")
	}
	for _, review := range reviews {
		fmt.Fprintf(stdout, "review %s · %s · lenses: %s\n", review.At, review.Agent, strings.Join(review.Lenses, ", "))
		for _, finding := range review.Findings {
			fmt.Fprintf(stdout, "  %-8s %-14s %-9s %s\n", finding.ID, finding.Lens, finding.Severity, finding.Title)
		}
	}

	blocking := store.BlockingFindings()
	if len(blocking) == 0 {
		fmt.Fprintln(stdout, "no finding is waiting for a ruling")
		return 0
	}
	fmt.Fprintln(stdout, "waiting for the developer's ruling:")
	for _, finding := range blocking {
		fmt.Fprintf(stdout, "  %-8s %-9s %s\n", finding.ID, finding.Severity, finding.Title)
	}
	return 0
}

// runReviewAdjudicate records the developer's ruling on a finding.
func runReviewAdjudicate(args []string, stdout, stderr io.Writer) int {
	status, rest, _ := splitFlag(args, "--status")
	note, rest, _ := splitFlag(rest, "--note")
	cwdFlag, rest, _ := splitFlag(rest, "--cwd")

	if len(rest) == 0 {
		fmt.Fprintln(stderr, "frontend-craft review adjudicate: a finding ID is required")
		return 2
	}
	id := rest[0]
	if len(rest) > 1 {
		fmt.Fprintf(stderr, "frontend-craft review adjudicate: unexpected argument %q\n", rest[1])
		return 2
	}
	if status != state.FindingRejected && status != "accepted" && status != "fixed" {
		fmt.Fprintln(stderr, "frontend-craft review adjudicate: --status must be accepted, fixed or rejected")
		return 2
	}

	store, _ := hostStore(cwdFlag)
	finding, err := store.Adjudicate(id, status, note)
	if err != nil {
		fmt.Fprintf(stderr, "frontend-craft review adjudicate: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "finding %s adjudicated by the developer\n", finding.ID)
	if note != "" {
		fmt.Fprintf(stdout, "  note: %s\n", note)
	}
	return 0
}

// splitRepeated pulls a repeatable flag out of an argument list.
//
// A flag that appears twice collects both of its values.
func splitRepeated(args []string, name string) ([]string, []string) {
	var values []string
	var rest []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == name:
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				values = append(values, args[i+1])
				i++
			}
		case strings.HasPrefix(arg, name+"="):
			values = append(values, strings.TrimPrefix(arg, name+"="))
		default:
			rest = append(rest, arg)
		}
	}

	return values, rest
}

// splitList splits a comma-separated flag value.
func splitList(value string) []string {
	var parts []string
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}
