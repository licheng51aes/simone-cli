package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"simone-cli/internal/skills"

	"charm.land/huh/v2"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

func skillsHome() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return home, nil
}

func newSkillsCommand() *cobra.Command {
	return newSkillsCommandWithSource(skills.PackageSource)
}

func newSkillsCommandWithSource(packageSource func() (string, error)) *cobra.Command {
	command := &cobra.Command{
		Use:   "skills",
		Short: "Manage SimOne agent skills",
	}
	var agents []string
	var all, local bool
	install := &cobra.Command{
		Use:   "install",
		Short: "Install or update SimOne skills for selected agents",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			selected := agents
			if all {
				selected = skills.SupportedAgents()
			}
			if len(selected) == 0 {
				in, inOK := cmd.InOrStdin().(*os.File)
				out, outOK := cmd.OutOrStdout().(*os.File)
				if !inOK || !outOK || !term.IsTerminal(in.Fd()) || !term.IsTerminal(out.Fd()) {
					return fmt.Errorf("select agents with --all or --agent in a non-interactive terminal")
				}
				selected = skills.SupportedAgents()
				form := huh.NewForm(huh.NewGroup(
					huh.NewMultiSelect[string]().
						Title("选择安装 Skills 的 Agent").
						Height(5).
						Options(
							huh.NewOption("GitHub Copilot", skills.Copilot).Selected(true),
							huh.NewOption("Claude Code", skills.Claude).Selected(true),
							huh.NewOption("Codex", skills.Codex).Selected(true),
							huh.NewOption("ZCode Agent", skills.ZCode).Selected(true),
						).
						Value(&selected).
						Validate(func(values []string) error {
							if len(values) == 0 {
								return fmt.Errorf("select at least one agent")
							}
							return nil
						}),
				)).WithInput(in).WithOutput(out)
				if err := form.RunWithContext(cmd.Context()); err != nil {
					return err
				}
			}
			source, err := packageSource()
			if err != nil {
				return err
			}
			home, err := skillsHome()
			if err != nil {
				return err
			}
			target := skills.Target{Scope: skills.Global}
			if local {
				project, err := os.Getwd()
				if err != nil {
					return fmt.Errorf("find project directory: %w", err)
				}
				target = skills.Target{Scope: skills.Local, ProjectRoot: project}
			}
			if err := skills.Install(home, source, target, selected); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "SimOne skills installed for the selected agents (%s).\n", target.Scope)
			return err
		},
	}
	install.Flags().BoolVar(&all, "all", false, "Install for all supported agents without prompting")
	install.Flags().StringArrayVar(&agents, "agent", nil, "Agent to install for: copilot, claude-code, codex, or zcode (repeatable)")
	install.Flags().BoolP("global", "g", false, "Install in the user home directory (default)")
	install.Flags().BoolVar(&local, "local", false, "Install in the current project directory")
	install.MarkFlagsMutuallyExclusive("all", "agent")
	install.MarkFlagsMutuallyExclusive("global", "local")
	show := &cobra.Command{
		Use:   "show",
		Short: "List installed SimOne-managed skills and their paths",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			home, err := skillsHome()
			if err != nil {
				return err
			}
			installations, err := skills.List(home)
			if err != nil {
				return err
			}
			if len(installations) == 0 {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), "No SimOne-managed skills installed.")
				return err
			}
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			if _, err := fmt.Fprintln(table, "SCOPE\tAGENT\tSKILL\tPATH"); err != nil {
				return err
			}
			for _, item := range installations {
				if _, err := fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", item.Scope, item.Agent, item.Name, item.Path); err != nil {
					return err
				}
			}
			return table.Flush()
		},
	}
	uninstall := &cobra.Command{
		Use:     "uninstall",
		Aliases: []string{"remove"},
		Short:   "Remove unmodified SimOne-managed skills from all scopes",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			home, err := skillsHome()
			if err != nil {
				return err
			}
			if err := skills.Remove(home); err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "SimOne-managed skills removed.")
			return err
		},
	}
	command.AddCommand(install, show, uninstall)
	return command
}
