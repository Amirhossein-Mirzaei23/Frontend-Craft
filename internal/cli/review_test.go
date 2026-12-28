package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amirtlbyn/frontend-craft/internal/state"
)

// runTheReview runs a review subcommand and returns its output.
func runTheReview(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runReview(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func completedReviewHost(t *testing.T, root string, store *state.Store, content ...state.Review) {
	t.Helper()
	review := state.Review{Lenses: []string{"spec", "style"}, Findings: []state.Finding{{ID: "F-1", Lens: "logic", Severity: state.SeverityHigh, Status: state.FindingConfirmed, Title: "the total is rounded twice"}}}
	if len(content) > 0 {
		review = content[0]
	}
	if err := store.WriteSession(state.Session{SessionID: "session-1"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSpawn(state.Spawn{ID: "call-1", Agent: state.AgentReviewer, SessionID: "session-1", Completed: true, ResultID: "result-1", CompletedAt: state.Now(), TranscriptSHA256: "transcript-hash", ReviewContentSHA256: state.ReviewContentDigest(review.Lenses, review.Findings, review.Notes)}); err != nil {
		t.Fatal(err)
	}
}

// TestReviewRecordWritesTheRoundAndTheFindings checks the record the Gate B
// reads: the lenses that ran, and the findings they produced.
func TestReviewRecordWritesTheRoundAndTheFindings(t *testing.T) {
	root, store := newHost(t)
	completedReviewHost(t, root, store)

	code, stdout, stderr := runTheReview(t, "record",
		"--cwd", root,
		"--agent", "reviewer",
		"--lenses", "spec,style",
		"--finding", `{"id":"F-1","lens":"logic","severity":"high","status":"confirmed","title":"the total is rounded twice"}`,
	)
	if code != 0 {
		t.Fatalf("the round was refused: %d %s", code, stderr)
	}
	if !strings.Contains(stdout, "review recorded") {
		t.Errorf("the output does not say the round was recorded:\n%s", stdout)
	}

	reviews := store.Reviews()
	if len(reviews) != 1 {
		t.Fatalf("the reviews are %d, want 1", len(reviews))
	}
	if len(reviews[0].Lenses) != 2 || reviews[0].Lenses[0] != "spec" {
		t.Errorf("the recorded lenses are %v, want spec and style", reviews[0].Lenses)
	}
	if reviews[0].Agent != "reviewer" {
		t.Errorf("the recorded agent is %q, want reviewer", reviews[0].Agent)
	}

	findings := store.Findings()
	if len(findings) != 1 {
		t.Fatalf("the findings are %d, want 1", len(findings))
	}
	if findings[0].ID != "F-1" || findings[0].Lens != "logic" {
		t.Errorf("the recorded finding is %+v", findings[0])
	}
	if len(store.BlockingFindings()) != 1 {
		t.Errorf("a confirmed high finding is not blocking: %+v", store.BlockingFindings())
	}
}

func TestReviewRecordRejectsReviewBeforeCompletion(t *testing.T) {
	root, store := newHost(t)
	if err := store.WriteSession(state.Session{SessionID: "session-1"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSpawn(state.Spawn{ID: "call-1", Agent: state.AgentReviewer, SessionID: "session-1", At: state.Now()}); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runTheReview(t, "record", "--cwd", root, "--lenses", "spec")
	if code != 1 || !strings.Contains(stderr, "successfully completed reviewer") {
		t.Fatalf("review before completion was accepted: code=%d stderr=%s", code, stderr)
	}
}

func TestReviewRecordRejectsFabricatedContent(t *testing.T) {
	root, store := newHost(t)
	completedReviewHost(t, root, store)
	code, _, stderr := runTheReview(t, "record", "--cwd", root, "--lenses", "spec")
	if code != 1 || !strings.Contains(stderr, "not bound") {
		t.Fatalf("fabricated review content was accepted: code=%d stderr=%s", code, stderr)
	}
}

func TestReviewRecordRejectsWrongResultAndTranscript(t *testing.T) {
	root, store := newHost(t)
	completedReviewHost(t, root, store)
	path := filepath.Join(root, "review.json")
	data := `{"lenses":["spec","style"],"findings":[{"id":"F-1","lens":"logic","severity":"high","status":"confirmed","title":"the total is rounded twice"}],"result_id":"wrong","transcript_sha256":"wrong"}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runTheReview(t, "record", "--cwd", root, "--file", path)
	if code != 1 || !strings.Contains(stderr, "result ID") {
		t.Fatalf("wrong receipt metadata was accepted: code=%d stderr=%s", code, stderr)
	}
}

// TestReviewRecordRefusesAnUnknownLens checks that a typo is reported
// instead of being recorded as a lens nobody can cover.
func TestReviewRecordRefusesAnUnknownLens(t *testing.T) {
	root, _ := newHost(t)

	code, _, stderr := runTheReview(t, "record", "--cwd", root, "--lenses", "spec,styel")
	if code != 2 {
		t.Fatalf("the round with a typo was recorded: %d", code)
	}
	if !strings.Contains(stderr, "styel") {
		t.Errorf("the refusal does not name the typo:\n%s", stderr)
	}
}

// TestReviewRecordClampsTheSeverityToTheCeiling checks the severity
// ceilings: the style lens may not report a critical finding, and the
// finding is kept at the ceiling rather than dropped.
func TestReviewRecordClampsTheSeverityToTheCeiling(t *testing.T) {
	root, store := newHost(t)
	completedReviewHost(t, root, store, state.Review{Lenses: []string{"style"}, Findings: []state.Finding{{ID: "F-1", Lens: "style", Severity: state.SeverityMedium, Status: state.FindingConfirmed, Title: "a critical style finding"}}})

	code, stdout, stderr := runTheReview(t, "record",
		"--cwd", root,
		"--lenses", "style",
		"--finding", `{"id":"F-1","lens":"style","severity":"critical","status":"confirmed","title":"a critical style finding"}`,
	)
	if code != 0 {
		t.Fatalf("the round was refused: %d %s", code, stderr)
	}
	if !strings.Contains(stdout, "may report medium at most") {
		t.Errorf("the output does not say the ceiling:\n%s", stdout)
	}

	findings := store.Findings()
	if len(findings) != 1 {
		t.Fatalf("the findings are %d, want 1", len(findings))
	}
	if findings[0].Severity != state.SeverityMedium {
		t.Errorf("the severity is %q, want the ceiling of the style lens (%q)", findings[0].Severity, state.SeverityMedium)
	}
}

// TestReviewAdjudicateClosesTheFinding checks the developer's ruling: it
// closes the finding, and it is recorded as theirs.
func TestReviewAdjudicateClosesTheFinding(t *testing.T) {
	root, store := newHost(t)
	completedReviewHost(t, root, store, state.Review{Lenses: []string{"logic"}, Findings: []state.Finding{{ID: "F-1", Lens: "logic", Severity: state.SeverityHigh, Status: state.FindingConfirmed, Title: "the total is rounded twice"}}})

	if code, _, stderr := runTheReview(t, "record", "--cwd", root, "--lenses", "logic",
		"--finding", `{"id":"F-1","lens":"logic","severity":"high","status":"confirmed","title":"the total is rounded twice"}`,
	); code != 0 {
		t.Fatalf("the round was refused: %d %s", code, stderr)
	}

	code, _, stderr := runTheReview(t, "adjudicate", "--cwd", root, "F-1", "--status", "accepted", "--note", "known rule")
	if code != 0 {
		t.Fatalf("the ruling was refused: %d %s", code, stderr)
	}

	findings := store.Findings()
	if len(findings) != 1 {
		t.Fatalf("the findings are %d, want 1", len(findings))
	}
	if !findings[0].Adjudicated {
		t.Errorf("the finding is not adjudicated: %+v", findings[0])
	}
	if findings[0].AdjudicatedBy != "developer" {
		t.Errorf("the ruling is by %q, want developer", findings[0].AdjudicatedBy)
	}
	if len(store.BlockingFindings()) != 0 {
		t.Errorf("the adjudicated finding still blocks: %+v", store.BlockingFindings())
	}
}

// TestProtectApprovalRefusesTheAdjudication checks that the ruling on a
// finding is the developer's: the agent may not close its own finding.
func TestProtectApprovalRefusesTheAdjudication(t *testing.T) {
	root, _ := newHost(t)

	code, _, stderr := runTheHook(t, hookProtectApproval, writePayload(root, "Bash", map[string]string{
		"command": "frontend-craft review adjudicate F-1 --status accepted",
	}))
	if code != 2 {
		t.Fatalf("the agent was allowed to adjudicate: %d", code)
	}
	if !strings.Contains(stderr, "developer's") {
		t.Errorf("the refusal does not say whose ruling it is:\n%s", stderr)
	}
}

// TestCheckRecordsTheExitCode checks the recorder: the exit code is the
// evidence, and it is recorded under the label it was given.
func TestCheckRecordsTheExitCode(t *testing.T) {
	root, store := newHost(t)

	var stdout, stderr bytes.Buffer
	code := runCheck([]string{"--cwd", root, "--label", "tests", "--", "exit 3"}, &stdout, &stderr)
	if code != 3 {
		t.Fatalf("the command's exit code is %d, want 3", code)
	}

	checks := store.ReadSession().Checks
	if len(checks) != 1 {
		t.Fatalf("the checks are %d, want 1", len(checks))
	}
	if checks[0].ExitCode != 3 {
		t.Errorf("the recorded exit code is %d, want 3", checks[0].ExitCode)
	}
	if checks[0].Label != "tests" {
		t.Errorf("the recorded label is %q, want tests", checks[0].Label)
	}
	if checks[0].Command != "exit 3" {
		t.Errorf("the recorded command is %q, want the command that ran", checks[0].Command)
	}
}
