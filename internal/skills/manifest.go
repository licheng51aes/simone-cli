package skills

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

const (
	manifestName    = "skills-manifest.json"
	manifestVersion = 2
)

var skillName = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type entry struct {
	Target
	Location string   `json:"location"`
	Name     string   `json:"name"`
	Agents   []string `json:"agents"`
	Path     string   `json:"path"`
	Source   string   `json:"source"`
	SHA256   string   `json:"sha256"`
}

type manifest struct {
	Version int     `json:"version"`
	Skills  []entry `json:"skills"`
}

type Installation struct {
	Scope Scope
	Agent string
	Name  string
	Path  string
}

func manifestPath(home string) string {
	return filepath.Join(home, ".simone-cli", manifestName)
}

func entriesForTarget(entries map[string]entry, target Target) map[string]entry {
	result := make(map[string]entry)
	for k, item := range entries {
		if target.matches(item.Target) {
			result[k] = item
		}
	}
	return result
}

func validRecordAgents(item entry) bool {
	agents, err := validateAgents(item.Agents)
	if err != nil || len(agents) != len(item.Agents) {
		return false
	}
	for agent := range agents {
		if item.Location == sharedLocation {
			if agent == Claude || (item.Scope == Local && agent == ZCode) {
				return false
			}
		} else if agent != item.Location {
			return false
		}
	}
	return true
}

func readManifest(home string) (map[string]entry, error) {
	if !filepath.IsAbs(home) {
		return nil, fmt.Errorf("home directory must be absolute")
	}
	result := make(map[string]entry)
	path := manifestPath(home)
	exists, err := existingDirectory(home, filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	if !exists {
		return result, nil
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect skills record: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("skills record is not a regular file: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read skills record: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var stored manifest
	if err := decoder.Decode(&stored); err != nil {
		return nil, fmt.Errorf("parse skills record: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF || (stored.Version != 1 && stored.Version != manifestVersion) || stored.Skills == nil {
		return nil, fmt.Errorf("invalid skills record: %s", path)
	}
	for _, item := range stored.Skills {
		hash, err := hex.DecodeString(item.SHA256)
		if !skillName.MatchString(item.Name) || item.Source != "simone-cli" || err != nil || len(hash) != 32 {
			return nil, fmt.Errorf("invalid skills record entry for %q", item.Name)
		}
		if stored.Version == 1 {
			item.Target = Target{Scope: Global}
			agent := item.Location
			if agent == sharedLocation {
				// The old installer used Codex to create the shared directory, but did not record other selections.
				agent = Codex
			}
			item.Agents = []string{agent}
		}
		root, err := item.Target.root(home)
		if err != nil {
			return nil, err
		}
		dir, err := locationPath(root, item.Scope, item.Location)
		if err != nil {
			return nil, err
		}
		expectedPath := filepath.Join(dir, item.Name)
		if !validRecordAgents(item) || (stored.Version == manifestVersion &&
			(!filepath.IsAbs(item.Path) || pathKey(item.Path) != pathKey(expectedPath))) {
			return nil, fmt.Errorf("invalid path or agents in skills record for %q", item.Name)
		}
		item.Path = expectedPath
		if item.Scope == Local {
			item.ProjectRoot = root
		}
		k := pathKey(item.Path)
		if _, exists := result[k]; exists {
			return nil, fmt.Errorf("duplicate skills record entry %q", k)
		}
		result[k] = item
	}
	return result, nil
}

func List(home string) ([]Installation, error) {
	entries, err := readManifest(home)
	if err != nil {
		return nil, err
	}
	var result []Installation
	for _, k := range sortedKeys(entries) {
		item := entries[k]
		root, exists, err := item.Target.recordedRoot(home)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		exists, err = existingDirectory(root, item.Path)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		skill := filepath.Join(item.Path, "SKILL.md")
		info, err := os.Lstat(skill)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("inspect installed skill %s: %w", skill, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("installed skill is not a regular file: %s", skill)
		}
		for _, agent := range item.Agents {
			result = append(result, Installation{Scope: item.Scope, Agent: agent, Name: item.Name, Path: item.Path})
		}
	}
	return result, nil
}

func writeManifest(home string, entries map[string]entry) (resultErr error) {
	stored := manifest{Version: manifestVersion, Skills: make([]entry, 0, len(entries))}
	keys := sortedKeys(entries)
	for _, k := range keys {
		stored.Skills = append(stored.Skills, entries[k])
	}
	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return fmt.Errorf("encode skills record: %w", err)
	}
	file, err := os.CreateTemp(filepath.Dir(manifestPath(home)), ".skills-record-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary skills record: %w", err)
	}
	temp := file.Name()
	defer func() {
		if err := os.Remove(temp); err != nil && !errors.Is(err, os.ErrNotExist) {
			resultErr = errors.Join(resultErr, fmt.Errorf("remove temporary skills record: %w", err))
		}
	}()
	_, writeErr := file.Write(append(data, '\n'))
	syncErr := file.Sync()
	closeErr := file.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return fmt.Errorf("write skills record: %w", err)
	}
	if err := os.Rename(temp, manifestPath(home)); err != nil {
		return fmt.Errorf("replace skills record: %w", err)
	}
	return nil
}
