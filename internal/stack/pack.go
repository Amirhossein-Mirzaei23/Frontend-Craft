package stack

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Pack is the schema-v2 machine-readable description of a frontend stack.
type Pack struct {
	SchemaVersion    int                    `json:"schema_version"`
	ID               string                 `json:"id"`
	Label            string                 `json:"label"`
	Emoji            string                 `json:"emoji"`
	Language         string                 `json:"language"`
	Priority         int                    `json:"priority"`
	Detect           DetectSpec             `json:"detect"`
	SourceExtensions []string               `json:"source_extensions"`
	ExcludePaths     []string               `json:"exclude_paths"`
	Tests            TestSpec               `json:"tests"`
	Checks           map[string][]CheckRule `json:"checks"`
	Paths            map[string][]string    `json:"paths"`
	Skills           []string               `json:"skills"`
	Standards        []string               `json:"standards"`
	Lenses           string                 `json:"lenses"`

	Dir      string `json:"-"`
	LensPath string `json:"-"`
}

type DetectSpec struct {
	AnyFile       []string `json:"any_file"`
	AnyDependency []string `json:"any_dependency"`
}

type TestSpec struct {
	Globs      []string `json:"globs"`
	Extensions []string `json:"extensions"`
	E2EGlobs   []string `json:"e2e_globs"`
	IDRule     string   `json:"id_rule"`
}

type CheckRule struct {
	WhenScript     string `json:"when_script"`
	WhenDependency string `json:"when_dependency"`
	WhenFile       string `json:"when_file"`
	Run            string `json:"run"`
}

// LoadPacks loads every pack directory below pluginRoot in stable order.
func LoadPacks(pluginRoot string) ([]Pack, error) {
	stacksDir := filepath.Join(pluginRoot, "stacks")
	entries, err := os.ReadDir(stacksDir)
	if err != nil {
		return nil, fmt.Errorf("load stacks: %w", err)
	}

	var packs []Pack
	seenIDs := map[string]bool{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pack, err := loadPack(filepath.Join(stacksDir, entry.Name()), pluginRoot)
		if err != nil {
			return nil, err
		}
		if seenIDs[pack.ID] {
			return nil, fmt.Errorf("load stacks: duplicate pack id %q", pack.ID)
		}
		seenIDs[pack.ID] = true
		packs = append(packs, pack)
	}
	if len(packs) == 0 {
		return nil, fmt.Errorf("load stacks: %s contains no pack directories", stacksDir)
	}
	sort.Slice(packs, func(i, j int) bool {
		if packs[i].Priority != packs[j].Priority {
			return packs[i].Priority > packs[j].Priority
		}
		return packs[i].ID < packs[j].ID
	})
	return packs, nil
}

// LoadPack loads and validates one pack directory.
func LoadPack(dir string) (Pack, error) {
	return loadPack(dir, filepath.Dir(filepath.Dir(dir)))
}

func loadPack(dir, pluginRoot string) (Pack, error) {
	path := filepath.Join(dir, "stack.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return Pack{}, fmt.Errorf("load pack %s: %w", dir, err)
	}
	var pack Pack
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&pack); err != nil {
		return Pack{}, fmt.Errorf("load pack %s: malformed stack.json: %w", dir, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return Pack{}, fmt.Errorf("load pack %s: malformed stack.json: multiple JSON values", dir)
		}
		return Pack{}, fmt.Errorf("load pack %s: malformed stack.json: %w", dir, err)
	}
	pack.Dir = dir
	pack.LensPath = resolveLensPath(pack.Lenses, dir, pluginRoot)
	if err := pack.Validate(); err != nil {
		return Pack{}, fmt.Errorf("load pack %s: %w", dir, err)
	}
	if _, err := os.Stat(pack.LensPath); err != nil {
		return Pack{}, fmt.Errorf("load pack %s: lenses file %q: %w", dir, pack.Lenses, err)
	}
	return pack, nil
}

func resolveLensPath(value, dir, pluginRoot string) string {
	if filepath.IsAbs(value) {
		return value
	}
	if strings.HasPrefix(filepath.ToSlash(value), "stacks/") {
		return filepath.Join(pluginRoot, filepath.FromSlash(value))
	}
	return filepath.Join(dir, value)
}

// Validate checks the pack schema and rejects incomplete configurations before
// they can produce a guessed detection or command.
func (p Pack) Validate() error {
	if p.SchemaVersion != 2 {
		return fmt.Errorf("schema_version must be 2, got %d", p.SchemaVersion)
	}
	if p.ID == "" {
		return fmt.Errorf("id is required")
	}
	if p.Label == "" {
		return fmt.Errorf("label is required")
	}
	if p.Priority <= 0 {
		return fmt.Errorf("priority must be positive")
	}
	if len(p.Detect.AnyFile) == 0 && len(p.Detect.AnyDependency) == 0 {
		return fmt.Errorf("detect must declare any_file or any_dependency")
	}
	if len(p.SourceExtensions) == 0 {
		return fmt.Errorf("source_extensions must not be empty")
	}
	if p.Checks == nil {
		return fmt.Errorf("checks is required")
	}
	if p.Paths == nil {
		return fmt.Errorf("paths is required")
	}
	if p.Skills == nil {
		return fmt.Errorf("skills is required")
	}
	if p.Standards == nil {
		return fmt.Errorf("standards is required")
	}
	if p.Lenses == "" {
		return fmt.Errorf("lenses is required")
	}
	for _, extension := range p.SourceExtensions {
		if extension == "" || !strings.HasPrefix(extension, ".") {
			return fmt.Errorf("source extension %q must start with '.'", extension)
		}
	}
	for group, rules := range p.Checks {
		if group == "" {
			return fmt.Errorf("check group name must not be empty")
		}
		for index, rule := range rules {
			if strings.TrimSpace(rule.Run) == "" {
				return fmt.Errorf("check %s rule %d has no run command", group, index+1)
			}
			if strings.ContainsAny(rule.Run, "\r\n") {
				return fmt.Errorf("check %s rule %d contains a newline", group, index+1)
			}
			conditions := 0
			for _, condition := range []string{rule.WhenScript, rule.WhenDependency, rule.WhenFile} {
				if condition != "" {
					conditions++
				}
			}
			if conditions > 1 {
				return fmt.Errorf("check %s rule %d has multiple conditions", group, index+1)
			}
		}
	}
	return nil
}
