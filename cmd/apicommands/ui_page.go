package apicommands

import (
	"fmt"
	"sort"

	commandschema "simone-cli/cmd/schema"
	"simone-cli/internal/api"

	"github.com/spf13/cobra"
)

func registerUIPage(parent *cobra.Command, definition api.Definition) error {
	actions, err := commandschema.LoadUIPageActions()
	if err != nil {
		return err
	}
	command, err := NewMethodCommand(definition, nil)
	if err != nil {
		return err
	}
	command.Use = "page"
	command.Short = "Navigate to a page in the online SimOne web app"
	command.Example = "  simone ui page --action pageTestPlan\n  simone schema ui page"

	actionFlag := definition.InputSchema.Properties["action"].Flag
	run := command.RunE
	command.RunE = func(cmd *cobra.Command, args []string) error {
		action, err := cmd.Flags().GetString(actionFlag)
		if err != nil {
			return err
		}
		if _, ok := actions[action]; !ok {
			return fmt.Errorf("unknown page action %q; run 'simone schema ui page' to list page actions", action)
		}
		return run(cmd, args)
	}

	names := make([]string, 0, len(actions))
	for name := range actions {
		names = append(names, name)
	}
	sort.Strings(names)
	if err := command.RegisterFlagCompletionFunc(actionFlag, func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return names, cobra.ShellCompDirectiveNoFileComp
	}); err != nil {
		return err
	}
	parent.AddCommand(command)
	return nil
}
