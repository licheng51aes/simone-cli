package skills

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const testSkill = "simone-cli"

func testProject(t *testing.T) string {
	t.Helper()
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func writeTestSkill(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# Test skill\n"), 0644); err != nil {
		t.Fatal(err)
	}
}

func testSource(t *testing.T) string {
	t.Helper()
	source := t.TempDir()
	writeTestSkill(t, filepath.Join(source, testSkill))
	return source
}

func storedSkills(t *testing.T, home string) manifest {
	t.Helper()
	data, err := os.ReadFile(manifestPath(home))
	if err != nil {
		t.Fatal(err)
	}
	var result manifest
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestInstallTracksScopesAndUninstallRemovesEveryRecordedCopy(t *testing.T) {
	home, projectA, projectB := t.TempDir(), testProject(t), testProject(t)
	source := testSource(t)
	for _, step := range []struct {
		target Target
		agents []string
	}{
		{Target{Scope: Global}, []string{Copilot}},
		{Target{Scope: Local, ProjectRoot: projectA}, []string{Copilot, Codex, ZCode}},
		{Target{Scope: Local, ProjectRoot: projectB}, []string{Claude}},
	} {
		if err := Install(home, source, step.target, step.agents); err != nil {
			t.Fatal(err)
		}
	}

	globalPath := filepath.Join(home, ".copilot", "skills", testSkill)
	sharedPath := filepath.Join(projectA, ".agents", "skills", testSkill)
	zcodePath := filepath.Join(projectA, ".zcode", "skills", testSkill)
	claudePath := filepath.Join(projectB, ".claude", "skills", testSkill)
	unmanaged := filepath.Join(projectA, ".agents", "skills", "manual")
	writeTestSkill(t, unmanaged)

	expected := []Installation{
		{Scope: Global, Agent: Copilot, Name: testSkill, Path: globalPath},
		{Scope: Local, Agent: Copilot, Name: testSkill, Path: sharedPath},
		{Scope: Local, Agent: Codex, Name: testSkill, Path: sharedPath},
		{Scope: Local, Agent: ZCode, Name: testSkill, Path: zcodePath},
		{Scope: Local, Agent: Claude, Name: testSkill, Path: claudePath},
	}
	listed, err := List(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != len(expected) {
		t.Fatalf("installed skills = %+v; want %+v", listed, expected)
	}
	stored := storedSkills(t, home)
	if stored.Version != 2 || len(stored.Skills) != 4 {
		t.Fatalf("expected one record per physical installation in the new manifest; got %+v", stored)
	}
	byPath := make(map[string]entry)
	for _, item := range stored.Skills {
		byPath[item.Path] = item
	}
	for _, item := range expected {
		if !slices.Contains(listed, item) {
			t.Errorf("show results missing %+v", item)
		}
		record := byPath[item.Path]
		if record.Scope != item.Scope || !slices.Contains(record.Agents, item.Agent) {
			t.Errorf("manifest missing agent or scope for %+v: %+v", item, record)
		}
	}
	if byPath[sharedPath].ProjectRoot != projectA || byPath[claudePath].ProjectRoot != projectB {
		t.Fatal("manifest is missing the project roots")
	}

	if err := Remove(home); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{globalPath, sharedPath, zcodePath, claudePath} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected managed path to be removed: %s (%v)", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(unmanaged, "SKILL.md")); err != nil {
		t.Errorf("unmanaged skill was changed: %v", err)
	}
	if len(storedSkills(t, home).Skills) != 0 {
		t.Fatal("uninstall left records in the manifest")
	}
}

func TestLegacySharedRecordPreservesKnownAgentsOnUpdate(t *testing.T) {
	home, source := t.TempDir(), testSource(t)
	path := filepath.Join(home, ".agents", "skills", testSkill)
	writeTestSkill(t, path)
	current, err := readSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	legacy := []byte(fmt.Sprintf(`{"version":1,"skills":[{"location":"shared","name":"simone-cli","source":"simone-cli","sha256":%q}]}`, current.hash))
	file := manifestPath(home)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, legacy, 0600); err != nil {
		t.Fatal(err)
	}

	listed, err := List(home)
	if want := []Installation{{Scope: Global, Agent: Codex, Name: testSkill, Path: path}}; err != nil || !slices.Equal(listed, want) {
		t.Fatalf("legacy installation = %+v, %v; want %+v", listed, err, want)
	}
	if unchanged, err := os.ReadFile(file); err != nil || !bytes.Equal(unchanged, legacy) {
		t.Fatalf("listing changed legacy manifest: %v", err)
	}

	if err := Install(home, source, Target{Scope: Global}, []string{Copilot}); err != nil {
		t.Fatal(err)
	}
	stored := storedSkills(t, home)
	if stored.Version != 2 || len(stored.Skills) != 1 {
		t.Fatalf("expected one upgraded shared record: %+v", stored)
	}
	record := stored.Skills[0]
	if record.Path != path || !slices.Equal(record.Agents, []string{Codex, Copilot}) {
		t.Errorf("expected both agents on the shared installation: %+v", record)
	}
}

func TestUninstallDoesNotPartiallyRemoveSkillsWhenOneWasModified(t *testing.T) {
	home, source, project := t.TempDir(), testSource(t), testProject(t)
	if err := Install(home, source, Target{Scope: Global}, []string{Claude}); err != nil {
		t.Fatal(err)
	}
	if err := Install(home, source, Target{Scope: Local, ProjectRoot: project}, []string{Claude}); err != nil {
		t.Fatal(err)
	}
	modified := filepath.Join(project, ".claude", "skills", testSkill, "SKILL.md")
	if err := os.WriteFile(modified, []byte("# Customized skill\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := Remove(home); err == nil || !strings.Contains(err.Error(), "managed skill was modified") {
		t.Fatalf("expected a modified-skill error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", testSkill, "SKILL.md")); err != nil {
		t.Errorf("global skill should remain when uninstall is refused: %v", err)
	}
	if data, err := os.ReadFile(modified); err != nil || string(data) != "# Customized skill\n" {
		t.Errorf("modified skill was changed: %s (%v)", data, err)
	}
	if len(storedSkills(t, home).Skills) != 2 {
		t.Fatal("refused uninstall changed the manifest")
	}
}

func TestUninstallRejectsUnrelatedManifestPath(t *testing.T) {
	home, source, project := t.TempDir(), testSource(t), testProject(t)
	if err := Install(home, source, Target{Scope: Local, ProjectRoot: project}, []string{Codex}); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(t.TempDir(), testSkill)
	writeTestSkill(t, unrelated)
	stored := storedSkills(t, home)
	stored.Skills[0].Path = unrelated
	data, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath(home), data, 0600); err != nil {
		t.Fatal(err)
	}

	if err := Remove(home); err == nil {
		t.Fatal("expected uninstall to reject an unrelated path")
	}
	if _, err := os.Stat(filepath.Join(unrelated, "SKILL.md")); err != nil {
		t.Errorf("unrelated directory was changed: %v", err)
	}
}
