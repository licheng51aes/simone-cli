package cmd

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"simone-cli/internal/skills"
)

func TestSkillsInstallAll(t *testing.T) {
	source := t.TempDir()
	skill := filepath.Join(source, "simone-cli")
	if err := os.Mkdir(skill, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("# SimOne test skill\n"), 0644); err != nil {
		t.Fatal(err)
	}

	for _, scope := range []skills.Scope{skills.Global, skills.Local} {
		t.Run(string(scope), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			args := []string{"install", "--all"}
			if scope == skills.Local {
				t.Chdir(t.TempDir())
				args = append(args, "--local")
			}

			cmd := newSkillsCommandWithSource(func() (string, error) { return source, nil })
			cmd.SetIn(strings.NewReader(""))
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)
			cmd.SetArgs(args)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}

			installed, err := skills.List(home)
			if err != nil {
				t.Fatal(err)
			}
			var agents []string
			for _, entry := range installed {
				if entry.Scope != scope {
					t.Errorf("installed to %s, want %s: %+v", entry.Scope, scope, entry)
				}
				agents = append(agents, entry.Agent)
				if _, err := os.Stat(filepath.Join(entry.Path, "SKILL.md")); err != nil {
					t.Errorf("skill file missing at %s: %v", entry.Path, err)
				}
			}
			slices.Sort(agents)
			if want := []string{skills.Claude, skills.Codex, skills.Copilot, skills.ZCode}; !slices.Equal(agents, want) {
				t.Errorf("installed for %v, want %v", agents, want)
			}
		})
	}
}

func TestSkillsInstallAllRejectsExplicitAgents(t *testing.T) {
	cmd := newSkillsCommandWithSource(func() (string, error) {
		t.Fatal("installation started with conflicting agent flags")
		return "", nil
	})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"install", "--all", "--agent", "codex"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected --all and --agent to conflict")
	}
}
