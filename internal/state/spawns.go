package state

// Spawn is one agent the plugin let run.
//
// The record is what makes Gate B unfakeable: admission is recorded before a
// tool runs, but it becomes evidence only after a correlated successful result.
// A round the agent wrote by hand, with no completed spawn behind it, is not
// evidence of reviewer execution.
type Spawn struct {
	// ID is the tool-use id of the call that spawned the agent.
	ID string `json:"id"`
	// Agent is the subagent type: "reviewer", "deep-reviewer", "coder", …
	Agent string `json:"agent"`
	// Model is the model the agent ran on, when the plugin knows it.
	Model string `json:"model,omitempty"`
	// SessionID is the session the spawn belongs to.
	SessionID string `json:"session_id"`
	// Description is the task's description, as the caller wrote it.
	Description string `json:"description,omitempty"`
	// At is when the spawn was recorded.
	At string `json:"at"`
	// Completed is set only by a successful matching post-tool result.
	Completed bool `json:"completed,omitempty"`
	// ResultID identifies the successful post-tool result.
	ResultID string `json:"result_id,omitempty"`
	// CompletedAt is when the successful result was observed.
	CompletedAt string `json:"completed_at,omitempty"`
	// TranscriptSHA256 is computed from the host transcript/result bytes.
	TranscriptSHA256 string `json:"transcript_sha256,omitempty"`
	// ReviewContentSHA256 is computed from the structured review returned by the host.
	ReviewContentSHA256 string `json:"review_content_sha256,omitempty"`
}

// SpawnsFile is the state file the spawns live in.
//
// It is a file of its own: the spawns are evidence about the agent, not
// about the review, and a review round may outlive the spawn that caused it.
const SpawnsFile = "spawns.json"

// maxSpawns is how many spawn records are kept.
const maxSpawns = 100

// spawnFile is the shape of spawns.json.
type spawnFile struct {
	Spawns []Spawn `json:"spawns"`
}

// Spawns returns every recorded spawn, oldest first.
func (s *Store) Spawns() []Spawn {
	var file spawnFile
	if err := ReadJSON(s.StatePath(SpawnsFile), &file); err != nil {
		return nil
	}
	return file.Spawns
}

// AddSpawn appends a spawn record.
func (s *Store) AddSpawn(spawn Spawn) error {
	file := spawnFile{}
	_ = ReadJSON(s.StatePath(SpawnsFile), &file)

	if spawn.At == "" {
		spawn.At = Now()
	}
	if spawn.SessionID == "" {
		spawn.SessionID = s.CurrentSessionID()
	}

	file.Spawns = append(file.Spawns, spawn)
	if len(file.Spawns) > maxSpawns {
		file.Spawns = file.Spawns[len(file.Spawns)-maxSpawns:]
	}
	return WriteJSON(s.StatePath(SpawnsFile), file)
}

// CompleteSpawn records successful completion for an admitted spawn. The
// tool-use ID and parent session must both match; failed or mismatched events
// are deliberately ignored rather than converted into evidence.
func (s *Store) CompleteSpawn(id, sessionID, resultID, transcriptSHA256, reviewContentSHA256 string) (bool, error) {
	if id == "" || sessionID == "" || resultID == "" || transcriptSHA256 == "" || reviewContentSHA256 == "" {
		return false, nil
	}
	file := spawnFile{}
	if err := ReadJSON(s.StatePath(SpawnsFile), &file); err != nil {
		return false, nil
	}
	for index := range file.Spawns {
		spawn := &file.Spawns[index]
		if spawn.ID != id || spawn.SessionID != sessionID || spawn.Completed {
			continue
		}
		spawn.Completed = true
		spawn.ResultID = resultID
		spawn.TranscriptSHA256 = transcriptSHA256
		spawn.ReviewContentSHA256 = reviewContentSHA256
		if spawn.CompletedAt == "" {
			spawn.CompletedAt = Now()
		}
		return true, WriteJSON(s.StatePath(SpawnsFile), file)
	}
	return false, nil
}

// CompletedReviewerSpawns returns reviewer spawns whose tool completed
// successfully in the requested parent session.
func (s *Store) CompletedReviewerSpawns(sessionID string) []Spawn {
	var found []Spawn
	for _, spawn := range s.Spawns() {
		if !spawn.Completed || spawn.CompletedAt == "" || spawn.ResultID == "" || spawn.TranscriptSHA256 == "" || spawn.ReviewContentSHA256 == "" || !IsReviewer(spawn.Agent) {
			continue
		}
		if sessionID == "" || spawn.SessionID != sessionID {
			continue
		}
		found = append(found, spawn)
	}
	return found
}

// The agent names the plugin ships.
const (
	// AgentReviewer is the reviewer agent.
	AgentReviewer = "reviewer"
	// AgentDeepReviewer is the deep-reviewer agent.
	AgentDeepReviewer = "deep-reviewer"
	// AgentCoder is the coder agent.
	AgentCoder = "coder"
)

// IsReviewer reports whether an agent name is one of the reviewers.
//
// The names are matched on the whole name, so "reviewer" and "deep-reviewer"
// are reviewers and "reviewer-helper" is not.
func IsReviewer(agent string) bool {
	switch agent {
	case AgentReviewer, AgentDeepReviewer:
		return true
	}
	return false
}

// ReviewerSpawns returns the reviewer spawns of one session.
func (s *Store) ReviewerSpawns(sessionID string) []Spawn {
	var found []Spawn
	for _, spawn := range s.Spawns() {
		if !IsReviewer(spawn.Agent) {
			continue
		}
		if sessionID != "" && spawn.SessionID != sessionID {
			continue
		}
		found = append(found, spawn)
	}
	return found
}
