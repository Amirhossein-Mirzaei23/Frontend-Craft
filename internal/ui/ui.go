// Package ui builds the read-only JSON model consumed by the future board.
package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/amirtlbyn/frontend-craft/internal/gate"
	"github.com/amirtlbyn/frontend-craft/internal/lens"
	"github.com/amirtlbyn/frontend-craft/internal/spec"
	"github.com/amirtlbyn/frontend-craft/internal/stack"
	"github.com/amirtlbyn/frontend-craft/internal/state"
)

const Schema = "frontend-craft/ui-state/v1"

type Model struct {
	Schema         string        `json:"schema"`
	RepositoryRoot string        `json:"repository_root"`
	ActiveSpec     *SpecModel    `json:"active_spec"`
	Scenarios      ScenarioModel `json:"scenarios"`
	GateA          GateAModel    `json:"gate_a"`
	GateB          GateBModel    `json:"gate_b"`
	Session        SessionModel  `json:"session"`
	CostPerAgent   *float64      `json:"cost_per_agent"`
}

type SpecModel struct {
	Name      string           `json:"name"`
	Title     string           `json:"title"`
	Key       string           `json:"key"`
	Route     string           `json:"route"`
	Risk      string           `json:"risk"`
	Created   string           `json:"created"`
	State     string           `json:"state"`
	SHA256    string           `json:"sha256,omitempty"`
	Criteria  []CriterionModel `json:"criteria"`
	Questions []string         `json:"open_questions"`
}

type CriterionModel struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Class   string   `json:"class"`
	Failure string   `json:"failure"`
	Trace   string   `json:"trace"`
	Tests   []string `json:"tests"`
}

type ScenarioModel struct {
	State string `json:"state"`
	Known bool   `json:"known"`
}

type TraceModel struct {
	State    string   `json:"state"`
	Recorded bool     `json:"recorded"`
	OK       *bool    `json:"ok"`
	Missing  []string `json:"missing"`
	Multiple []string `json:"multiple"`
	Orphans  []string `json:"orphans"`
}

type CheckModel struct {
	Group    string       `json:"group"`
	Command  string       `json:"command"`
	Reason   string       `json:"reason"`
	Tier     string       `json:"tier"`
	Resolved bool         `json:"resolved"`
	Status   string       `json:"status"`
	Recorded *state.Check `json:"recorded"`
}

type GateAModel struct {
	Status     string       `json:"status"`
	OK         *bool        `json:"ok"`
	Reasons    []string     `json:"reasons"`
	Trace      TraceModel   `json:"trace"`
	Checks     []CheckModel `json:"checks"`
	DeepChecks []string     `json:"deep_checks"`
}

type ReviewModel struct {
	At        string          `json:"at"`
	SessionID string          `json:"session_id"`
	Agent     string          `json:"agent"`
	Status    string          `json:"status"`
	Lenses    []string        `json:"lenses"`
	Findings  []state.Finding `json:"findings"`
	Notes     string          `json:"notes,omitempty"`
}

type GateBModel struct {
	Status           string          `json:"status"`
	OK               *bool           `json:"ok"`
	Reasons          []string        `json:"reasons"`
	LensFloor        []string        `json:"lens_floor"`
	CoveredLenses    []string        `json:"covered_lenses"`
	MissingLenses    []string        `json:"missing_lenses"`
	ReviewRounds     []ReviewModel   `json:"review_rounds"`
	ReviewerSpawns   []state.Spawn   `json:"reviewer_spawns"`
	Findings         []state.Finding `json:"findings"`
	BlockingFindings []state.Finding `json:"blocking_findings"`
}

type SessionModel struct {
	ID                string        `json:"id"`
	Route             string        `json:"route"`
	Spec              string        `json:"spec"`
	Base              string        `json:"base"`
	CheckpointCommand string        `json:"checkpoint_command"`
	StartedAt         string        `json:"started_at"`
	Checks            []state.Check `json:"checks"`
}

// Build reads state and repository evidence without writing anything.
func Build(root, pluginRoot string) (Model, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return Model{}, err
	}
	if info, err := os.Stat(root); err != nil {
		return Model{}, err
	} else if !info.IsDir() {
		return Model{}, fmt.Errorf("%s is not a directory", root)
	}

	store := state.New(root)
	session := store.ReadSession()
	model := Model{Schema: Schema, RepositoryRoot: root, CostPerAgent: nil}
	model.Session = SessionModel{ID: session.SessionID, Route: session.Route, Spec: session.Spec, Base: session.Base, CheckpointCommand: session.CheckpointCommand, StartedAt: session.StartedAt, Checks: stableChecks(session.Checks)}

	name := store.ActiveSpecName()
	var parsed *spec.Spec
	if name != "" {
		data, readErr := os.ReadFile(filepath.Join(store.SpecsDir(), name, "spec.md"))
		if readErr == nil {
			parsed = spec.Parse(string(data))
		}
	}
	if name != "" && parsed != nil {
		status, detail := store.SpecStateOf(name)
		trace, recorded := store.ReadTrace()
		model.ActiveSpec = &SpecModel{Name: name, Title: parsed.Title, Key: parsed.Key, Route: parsed.Route, Risk: parsed.Risk, Created: parsed.Created, State: string(status), SHA256: detail.SHA256, Questions: openQuestions(parsed)}
		model.ActiveSpec.Criteria = criteria(parsed, trace, recorded)
		model.Scenarios = ScenarioModel{State: string(func() state.SpecState { s, _ := store.ScenariosStateOf(name); return s }()), Known: true}
		model.GateA = buildGateA(root, pluginRoot, store, session, name, parsed, trace, recorded)
		model.GateB = buildGateB(root, pluginRoot, store, session, parsed)
	} else {
		model.Scenarios = ScenarioModel{State: string(state.SpecNone), Known: false}
		model.GateA = neutralGateA()
		model.GateB = neutralGateB()
	}
	return model, nil
}

func openQuestions(s *spec.Spec) []string {
	var out []string
	for _, q := range spec.UnansweredQuestions(s) {
		out = append(out, q.Question)
	}
	return out
}

func criteria(s *spec.Spec, trace state.TraceSnapshot, recorded bool) []CriterionModel {
	out := make([]CriterionModel, 0, len(s.Criteria))
	for _, c := range s.Criteria {
		tests := sortedStrings(trace.Criteria[c.ID])
		status := "unknown"
		if recorded {
			switch len(tests) {
			case 0:
				status = "missing"
			case 1:
				status = "passed"
			default:
				status = "multiple"
			}
		}
		out = append(out, CriterionModel{ID: c.ID, Text: c.Text, Class: c.Class, Failure: c.Failure, Trace: status, Tests: tests})
	}
	return out
}

func buildGateA(root, pluginRoot string, store *state.Store, session state.Session, name string, parsed *spec.Spec, trace state.TraceSnapshot, recorded bool) GateAModel {
	context, err := contextFor(root, pluginRoot, parsed.Risk, session.Base)
	if err != nil {
		return GateAModel{Status: "unknown", Reasons: []string{err.Error()}, Trace: traceModel(trace, recorded)}
	}
	required := gate.RequiredChecks(root, context.repository, context.floor)
	result := gate.EvaluateGateA(session, name, trace, recorded, required, newestChangeTime(root, context.floor.Paths))
	checks := make([]CheckModel, 0, len(required))
	for _, req := range required {
		recordedCheck, found := matchingCheck(session.Checks, req)
		status := "missing"
		if !req.Resolved {
			status = "unresolved"
		} else if found {
			status = "passed"
			if recordedCheck.ExitCode != 0 {
				status = "failed"
			} else if expired(recordedCheck.At, newestChangeTime(root, context.floor.Paths)) {
				status = "stale"
			}
		}
		var ptr *state.Check
		if found {
			copy := recordedCheck
			ptr = &copy
		}
		tier := req.Tier
		if tier == "" {
			tier = gate.TierForGroup(req.Group)
		}
		checks = append(checks, CheckModel{Group: req.Group, Command: req.Command, Reason: req.Reason, Tier: tier, Resolved: req.Resolved, Status: status, Recorded: ptr})
	}
	ok := result.OK
	return GateAModel{Status: boolStatus(ok), OK: &ok, Reasons: result.Reasons, Trace: traceModel(trace, recorded), Checks: checks, DeepChecks: gate.DeepChecks(root)}
}

func buildGateB(root, pluginRoot string, store *state.Store, session state.Session, parsed *spec.Spec) GateBModel {
	context, err := contextFor(root, pluginRoot, parsed.Risk, session.Base)
	if err != nil {
		return GateBModel{Status: "unknown", Reasons: []string{err.Error()}}
	}
	reviews := store.SessionReviews(session.SessionID)
	spawns := store.ReviewerSpawns(session.SessionID)
	binding := currentReviewBinding(root, store, session, context.floor)
	findings := stableFindings(store.SessionFindings(session.SessionID))
	result := gate.EvaluateGateB(context.floor, reviews, store.Spawns(), store.Findings(), session.SessionID, binding)
	out := GateBModel{Status: boolStatus(result.OK), LensFloor: result.Floor, CoveredLenses: result.Covered, MissingLenses: result.Missing, Reasons: result.Reasons, ReviewerSpawns: stableSpawns(spawns), Findings: findings, BlockingFindings: stableFindings(store.SessionBlockingFindings(session.SessionID))}
	for _, r := range reviews {
		status := "stale"
		if gate.ReviewEligible(r, store.Spawns(), binding) {
			status = "passed"
		}
		out.ReviewRounds = append(out.ReviewRounds, ReviewModel{At: r.At, SessionID: r.SessionID, Agent: r.Agent, Status: status, Lenses: sortedStrings(r.Lenses), Findings: stableFindings(r.Findings), Notes: r.Notes})
	}
	if result.OK {
		ok := true
		out.OK = &ok
	} else {
		ok := false
		out.OK = &ok
	}
	return out
}

func currentReviewBinding(root string, store *state.Store, session state.Session, floor *lens.Floor) gate.ReviewBinding {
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

func neutralGateA() GateAModel {
	return GateAModel{Status: "not_applicable", Trace: TraceModel{State: "unknown", OK: nil}}
}
func neutralGateB() GateBModel { return GateBModel{Status: "not_applicable"} }
func boolStatus(ok bool) string {
	if ok {
		return "passed"
	}
	return "blocked"
}
func traceModel(t state.TraceSnapshot, recorded bool) TraceModel {
	if !recorded {
		return TraceModel{State: "unknown", Recorded: false}
	}
	ok := len(t.Missing) == 0
	stateName := "passed"
	if !ok {
		stateName = "missing"
	}
	return TraceModel{State: stateName, Recorded: true, OK: &ok, Missing: sortedStrings(t.Missing), Multiple: sortedStrings(t.MoreThan1), Orphans: sortedStrings(t.Orphans)}
}

// The context construction deliberately uses the same pack detection and lens floor as the hooks.
type context struct {
	floor      *lens.Floor
	repository stack.Repository
}

func contextFor(root, pluginRoot, risk, base string) (*context, error) {
	packs, err := stack.LoadPacks(pluginRoot)
	if err != nil {
		return nil, err
	}
	repository, err := stack.DetectRepository(root, packs)
	if err != nil {
		return nil, err
	}
	floor, err := lens.Compute(lens.Options{RepoRoot: root, Packs: packs, Repository: repository, Risk: risk, Base: base})
	if err != nil {
		return nil, err
	}
	return &context{floor: floor, repository: repository}, nil
}
func matchingCheck(checks []state.Check, required gate.RequiredCheck) (state.Check, bool) {
	for index := len(checks) - 1; index >= 0; index-- {
		if checks[index].Label == required.Group {
			return checks[index], true
		}
	}
	for index := len(checks) - 1; index >= 0; index-- {
		if checks[index].Command == required.Command && checks[index].Command != "" {
			return checks[index], true
		}
	}
	return state.Check{}, false
}
func expired(at string, changed time.Time) bool {
	if changed.IsZero() || at == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return false
	}
	return t.Add(time.Second).Before(changed)
}
func newestChangeTime(root string, paths []lens.PathChange) time.Time {
	var newest time.Time
	for _, p := range paths {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(p.Path)))
		if err != nil {
			info, err = os.Stat(filepath.Dir(filepath.Join(root, filepath.FromSlash(p.Path))))
		}
		if err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}
	return newest
}
func stableChecks(v []state.Check) []state.Check { return append([]state.Check(nil), v...) }
func stableFindings(v []state.Finding) []state.Finding {
	out := append([]state.Finding(nil), v...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func stableSpawns(v []state.Spawn) []state.Spawn {
	out := append([]state.Spawn(nil), v...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].At != out[j].At {
			return out[i].At < out[j].At
		}
		return out[i].ID < out[j].ID
	})
	return out
}
func sortedStrings(v []string) []string {
	out := append([]string(nil), v...)
	sort.Strings(out)
	return out
}
