package gate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/amirtlbyn/frontend-craft/internal/shellscan"
)

// ConfigFile is the plugin's configuration file, in the plugin's namespace.
const ConfigFile = "config.json"

// Config is what the developer set in .claude/fe/config.json.
//
// The file belongs to the developer. The approval hook refuses the agent
// writing it, because an allowlist the agent can edit is not an allowlist —
// it is a way around the gate.
type Config struct {
	// AllowCommands are the commands the gate does not refuse while it is
	// shut. Each entry is a command name ("docker") or the beginning of a
	// command line ("docker build").
	AllowCommands []string `json:"allow_commands"`
	// RequiredChecks promotes named checks into Gate A.
	RequiredChecks []string `json:"required_checks"`
	// DeepChecks declares deep checks the project records as part of its
	// evidence set; they remain outside Gate A unless promoted above.
	DeepChecks []string `json:"deep_checks"`
	// Valid is false only when a config file exists but cannot be evaluated.
	Valid bool   `json:"-"`
	Error string `json:"-"`
}

// ReadConfig reads the configuration of a repository.
//
// A configuration file that cannot be read is an empty configuration: the
// gate falls back to its own rules. Failing open here would mean a broken
// file opened the gate, which is the opposite of what an unreadable file
// should do.
func ReadConfig(root string) *Config {
	config := &Config{Valid: true}
	path := filepath.Join(root, ".claude", "fe", ConfigFile)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return config
	}
	if err != nil {
		config.Valid = false
		config.Error = err.Error()
		return config
	}

	if err := json.Unmarshal(data, config); err != nil {
		config.Valid = false
		config.Error = err.Error()
		return config
	}
	for _, values := range [][]string{config.RequiredChecks, config.DeepChecks} {
		for _, value := range values {
			if strings.TrimSpace(value) == "" {
				config.Valid = false
				config.Error = "check names must not be empty"
				return config
			}
		}
	}
	return config
}

// Allows reports whether the configuration allows a command.
//
// An entry matches when it is the command's name, or when the command's text
// begins with the entry. "docker" allows "docker build ."; "docker build"
// allows it too.
func (c *Config) Allows(cmd shellscan.Command) bool {
	if c == nil || len(c.AllowCommands) == 0 {
		return false
	}

	text := normalizeCommandText(cmd.Text)

	for _, entry := range c.AllowCommands {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if entry == cmd.Name {
			return true
		}
		if strings.HasPrefix(text, entry+" ") || text == entry {
			return true
		}
	}
	return false
}

// normalizeCommandText puts a command's text in one shape: single spaces, no
// ends.
func normalizeCommandText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
