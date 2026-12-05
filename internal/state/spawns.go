package state

// Spawn is one agent the plugin let run.
//
// The record is what makes Gate B unfakeable: a review round is only
// evidence when a reviewer really ran, and only the agent-gate hook knows
// that. A round the agent wrote by hand, with no spawn behind it, is a round
// nobody performed.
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
