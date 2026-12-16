package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Scope string

const (
	Global Scope = "global"
	Local  Scope = "local"

	sharedLocation = "shared"
)

type Target struct {
	Scope       Scope  `json:"scope"`
	ProjectRoot string `json:"projectRoot,omitempty"`
}

func (t Target) root(home string) (string, error) {
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("home directory must be absolute")
	}
	switch t.Scope {
	case Global:
		if t.ProjectRoot != "" {
			return "", fmt.Errorf("global skills cannot have a project directory")
		}
		return filepath.Clean(home), nil
	case Local:
		if !filepath.IsAbs(t.ProjectRoot) {
			return "", fmt.Errorf("project directory must be absolute")
		}
		return filepath.Clean(t.ProjectRoot), nil
	default:
		return "", fmt.Errorf("invalid skills scope %q", t.Scope)
	}
}

func (t Target) matches(other Target) bool {
	return t.Scope == other.Scope && pathKey(t.ProjectRoot) == pathKey(other.ProjectRoot)
}

func resolveProjectRoot(root string) (string, error) {
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve project directory %s: %w", root, err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("inspect project directory %s: %w", root, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("project path is not a directory: %s", root)
	}
	return resolved, nil
}

func (t Target) recordedRoot(home string) (string, bool, error) {
	root, err := t.root(home)
	if err != nil {
		return "", false, err
	}
	if t.Scope == Local {
		resolved, err := resolveProjectRoot(root)
		if errors.Is(err, os.ErrNotExist) {
			return root, false, nil
		}
		if err != nil {
			return "", false, err
		}
		if pathKey(resolved) != pathKey(root) {
			return "", false, fmt.Errorf("recorded project directory now points somewhere else: %s", root)
		}
	}
	return root, true, nil
}

func locationPath(root string, scope Scope, location string) (string, error) {
	switch location {
	case sharedLocation:
		return filepath.Join(root, ".agents", "skills"), nil
	case Copilot:
		if scope == Global {
			return filepath.Join(root, ".copilot", "skills"), nil
		}
	case Claude:
		return filepath.Join(root, ".claude", "skills"), nil
	case ZCode:
		return filepath.Join(root, ".zcode", "skills"), nil
	}
	return "", fmt.Errorf("invalid %s skill location %q", scope, location)
}

func pathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}
