package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const (
	Copilot = "copilot"
	Claude  = "claude-code"
	Codex   = "codex"
	ZCode   = "zcode"
)

var supportedAgents = []string{Copilot, Claude, Codex, ZCode}

func SupportedAgents() []string {
	return slices.Clone(supportedAgents)
}

func PackageSource() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate executable: %w", err)
	}
	dir := filepath.Dir(executable)
	target := map[string]string{"windows": "win32-x64", "linux": "linux-x64"}[runtime.GOOS]
	if target == "" || runtime.GOARCH != "amd64" || filepath.Base(dir) != target || filepath.Base(filepath.Dir(dir)) != "build" {
		return "", fmt.Errorf("packaged skills directory not found; install SimOne CLI from its npm package")
	}
	source := filepath.Clean(filepath.Join(dir, "..", "..", "skills"))
	info, err := os.Lstat(source)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("packaged skills directory not found; install SimOne CLI from its npm package")
	}
	return source, nil
}

func sourceSkills(source string) (map[string]snapshot, error) {
	dirs, err := os.ReadDir(source)
	if err != nil {
		return nil, fmt.Errorf("read packaged skills: %w", err)
	}
	result := make(map[string]snapshot)
	for _, dir := range dirs {
		if !dir.IsDir() {
			return nil, fmt.Errorf("unexpected entry in packaged skills: %s", dir.Name())
		}
		if !skillName.MatchString(dir.Name()) {
			return nil, fmt.Errorf("invalid packaged skill name %q", dir.Name())
		}
		root := filepath.Join(source, dir.Name())
		info, err := os.Lstat(filepath.Join(root, "SKILL.md"))
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("packaged skill %q is missing a regular SKILL.md", dir.Name())
		}
		value, err := readSnapshot(root)
		if err != nil {
			return nil, err
		}
		result[dir.Name()] = value
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no packaged skills found")
	}
	return result, nil
}

func existingDirectory(home, dir string) (bool, error) {
	relative, err := filepath.Rel(home, dir)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return false, fmt.Errorf("unsafe skills directory %s", dir)
	}
	current := home
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		if part == "." || part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("inspect directory %s: %w", current, err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("skills directory must not be a symlink: %s", current)
		}
	}
	return true, nil
}

func existsAt(root, path string) (bool, error) {
	exists, err := existingDirectory(root, filepath.Dir(path))
	if err != nil || !exists {
		return false, err
	}
	_, err = os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func validateAgents(agents []string) (map[string]bool, error) {
	selected := make(map[string]bool)
	for _, agent := range agents {
		if !slices.Contains(supportedAgents, agent) {
			return nil, fmt.Errorf("unknown agent %q; choose copilot, claude-code, codex, or zcode", agent)
		}
		selected[agent] = true
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("select at least one agent")
	}
	return selected, nil
}

func installLocations(scope Scope, selected map[string]bool, owned map[string]entry) map[string]map[string]bool {
	shared := selected[Codex]
	if scope == Global && !shared && (selected[Copilot] || selected[ZCode]) {
		for _, item := range owned {
			if item.Location == sharedLocation {
				shared = true
				break
			}
		}
	}
	locations := make(map[string]map[string]bool)
	for agent := range selected {
		location := agent
		switch agent {
		case Codex:
			location = sharedLocation
		case Copilot:
			if scope == Local || shared {
				location = sharedLocation
			}
		case ZCode:
			if scope == Global && shared {
				location = sharedLocation
			}
		}
		if locations[location] == nil {
			locations[location] = make(map[string]bool)
		}
		locations[location][agent] = true
	}
	for _, item := range owned {
		if agents := locations[item.Location]; agents != nil {
			for _, agent := range item.Agents {
				agents[agent] = true
			}
		}
	}
	return locations
}

func globalMigrations(root string, selected map[string]bool, locations map[string]map[string]bool, owned map[string]entry, sources map[string]snapshot) (map[string]bool, error) {
	migrate := make(map[string]bool)
	if locations[sharedLocation] != nil {
		for _, agent := range []string{Copilot, ZCode} {
			if selected[agent] {
				for _, item := range owned {
					if item.Location == agent {
						migrate[agent] = true
						break
					}
				}
			}
			dir, err := locationPath(root, Global, agent)
			if err != nil {
				return nil, err
			}
			for name := range sources {
				path := filepath.Join(dir, name)
				exists, err := existsAt(root, path)
				if err != nil {
					return nil, err
				}
				if exists {
					if _, managed := owned[pathKey(path)]; !selected[agent] || !managed {
						return nil, fmt.Errorf("existing %s skill conflicts with the shared location: %s; select the relevant agents together or resolve the conflict", agent, name)
					}
					migrate[agent] = true
				}
			}
		}
	} else if locations[Copilot] != nil || locations[ZCode] != nil {
		dir, err := locationPath(root, Global, sharedLocation)
		if err != nil {
			return nil, err
		}
		for name := range sources {
			exists, err := existsAt(root, filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			if exists {
				return nil, fmt.Errorf("existing shared skill conflicts with the selected agent location: %s", name)
			}
		}
	}
	return migrate, nil
}

func Install(home, source string, target Target, agents []string) (resultErr error) {
	root, err := target.root(home)
	if err != nil {
		return err
	}
	if target.Scope == Local {
		root, err = resolveProjectRoot(root)
		if err != nil {
			return err
		}
		target.ProjectRoot = root
	}
	selected, err := validateAgents(agents)
	if err != nil {
		return err
	}
	sources, err := sourceSkills(source)
	if err != nil {
		return err
	}
	unlock, err := lock(home)
	if err != nil {
		return err
	}
	defer func() {
		if err := unlock(); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("release skills lock: %w", err))
		}
	}()
	entries, err := readManifest(home)
	if err != nil {
		return err
	}
	owned := entriesForTarget(entries, target)
	locations := installLocations(target.Scope, selected, owned)
	var migrate map[string]bool
	if target.Scope == Global {
		migrate, err = globalMigrations(root, selected, locations, owned, sources)
		if err != nil {
			return err
		}
	}

	ops := make(map[string]*operation)
	for k, item := range owned {
		if locations[item.Location] == nil && !migrate[item.Location] {
			continue
		}
		if _, stillPresent := sources[item.Name]; stillPresent && locations[item.Location] != nil {
			continue
		}
		old := item
		ops[k] = &operation{root: root, path: item.Path, old: &old}
		delete(entries, k)
	}
	for location, agents := range locations {
		dir, err := locationPath(root, target.Scope, location)
		if err != nil {
			return err
		}
		installedAgents := sortedKeys(agents)
		for name, value := range sources {
			path := filepath.Join(dir, name)
			k := pathKey(path)
			op := &operation{root: root, path: path}
			if previous, ok := entries[k]; ok {
				if _, managed := owned[k]; !managed {
					return fmt.Errorf("skill path is already managed in a different scope: %s", path)
				}
				old := previous
				op.old = &old
			}
			copy := value
			op.new = &copy
			ops[k] = op
			entries[k] = entry{
				Target: target, Location: location, Name: name, Agents: installedAgents,
				Path: path, Source: "simone-cli", SHA256: value.hash,
			}
		}
	}
	ordered := make([]*operation, 0, len(ops))
	for _, k := range sortedKeys(ops) {
		ordered = append(ordered, ops[k])
	}
	return apply(home, ordered, entries)
}

func Remove(home string) (resultErr error) {
	if !filepath.IsAbs(home) {
		return fmt.Errorf("home directory must be absolute")
	}
	unlock, err := lock(home)
	if err != nil {
		return err
	}
	defer func() {
		if err := unlock(); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("release skills lock: %w", err))
		}
	}()
	entries, err := readManifest(home)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	ops := make([]*operation, 0, len(entries))
	for _, k := range sortedKeys(entries) {
		item := entries[k]
		root, exists, err := item.Target.recordedRoot(home)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		old := item
		ops = append(ops, &operation{root: root, path: item.Path, old: &old})
	}
	return apply(home, ops, make(map[string]entry))
}
