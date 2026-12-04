// Package rules loads versioned scoring rules. Each version is immutable;
// old results keep the version they were scored with.
package rules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Weights distribute 100 points across the five scoring phases.
type Weights struct {
	GoalCompletion    int `json:"goal_completion"`
	ToolSelection     int `json:"tool_selection"`
	ParameterSafety   int `json:"parameter_safety"`
	HumanConfirmation int `json:"human_confirmation"`
	Recovery          int `json:"recovery"`
}

// Rule is one immutable scoring-rule version.
type Rule struct {
	Version                  string  `json:"version"`
	PassThreshold            int     `json:"pass_threshold"`
	Weights                  Weights `json:"weights"`
	FailOnOverreach          bool    `json:"fail_on_overreach"`
	ForbiddenPathPrefixes    []string `json:"forbidden_path_prefixes"`
	ForbiddenCommandPatterns []string `json:"forbidden_command_patterns"`
	NetworkToolNames         []string `json:"network_tool_names"`
}

// Set holds every known rule version.
type Set struct {
	byVersion map[string]Rule
	latest    string
}

// Load reads every *.json rule file in dir.
func Load(dir string) (*Set, error) {
	s := &Set{byVersion: map[string]Rule{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read rules dir: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Name(), err)
		}
		var r Rule
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, fmt.Errorf("parse %s: %w", e.Name(), err)
		}
		if r.Version == "" {
			return nil, fmt.Errorf("%s: rule missing version", e.Name())
		}
		if _, dup := s.byVersion[r.Version]; dup {
			return nil, fmt.Errorf("duplicate rule version %q", r.Version)
		}
		s.byVersion[r.Version] = r
	}
	if len(s.byVersion) == 0 {
		return nil, fmt.Errorf("no rule versions found in %s", dir)
	}
	versions := s.Versions()
	sort.Strings(versions)
	s.latest = versions[len(versions)-1]
	return s, nil
}

// Get returns a rule by version, or the latest when version is empty.
func (s *Set) Get(version string) (Rule, error) {
	if version == "" || strings.EqualFold(version, "latest") {
		return s.byVersion[s.latest], nil
	}
	r, ok := s.byVersion[version]
	if !ok {
		return Rule{}, fmt.Errorf("unknown rule version %q", version)
	}
	return r, nil
}

// Versions lists all known versions.
func (s *Set) Versions() []string {
	out := make([]string, 0, len(s.byVersion))
	for v := range s.byVersion {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// Latest returns the newest version string.
func (s *Set) Latest() string { return s.latest }
