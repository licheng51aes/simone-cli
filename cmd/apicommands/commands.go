package apicommands

import (
	"fmt"
	"sort"
	"strings"

	"simone-cli/internal/api"
	"simone-cli/internal/utils"

	"github.com/spf13/cobra"
)

func Register(root *cobra.Command, catalog *api.Catalog) error {
	for _, group := range catalog.PublicGroups() {
		if err := registerGroup(root, group); err != nil {
			return err
		}
	}
	return nil
}

func registerGroup(parent *cobra.Command, group api.Group) error {
	if len(group.Methods) == 1 && group.Methods[0].Standalone {
		return registerMethod(parent, group.Methods[0])
	}
	var command *cobra.Command
	for _, existing := range parent.Commands() {
		if existing.HasAlias(group.Name) || (existing.Name() == group.Name && existing.Runnable()) {
			return fmt.Errorf("API group %q conflicts with an existing command", group.Name)
		}
		if existing.Name() == group.Name {
			command = existing
		}
	}
	if command == nil {
		if group.Description == "" {
			return fmt.Errorf("API group %q requires a description for automatic registration", group.Name)
		}
		command = &cobra.Command{Use: group.Name, Short: group.Description}
		parent.AddCommand(command)
	}
	for _, child := range group.Groups {
		if err := registerGroup(command, child); err != nil {
			return err
		}
	}
	for _, definition := range group.Methods {
		if err := registerMethod(command, definition); err != nil {
			return err
		}
	}
	return nil
}

func registerMethod(group *cobra.Command, definition api.Definition) error {
	for _, existing := range group.Commands() {
		if existing.Name() == definition.Command || existing.HasAlias(definition.Command) {
			return fmt.Errorf("API command %q conflicts with an existing command", definition.Name)
		}
	}
	command := &cobra.Command{
		Use:   definition.Command,
		Short: definition.Description,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := utils.GetRootConfig()
			if err != nil {
				return err
			}
			client, err := api.NewClient(config.ServerUrl, nil)
			if err != nil {
				return err
			}
			inputs := make(map[string]string)
			for name, property := range definition.InputSchema.Properties {
				if cmd.Flags().Changed(property.Flag) {
					inputs[name], err = cmd.Flags().GetString(property.Flag)
					if err != nil {
						return err
					}
				}
			}
			result, err := client.Execute(cmd.Context(), definition, inputs, config.Token, config.ProjectID)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), strings.TrimSpace(string(result.Raw))); err != nil {
				return err
			}
			if len(result.AppliedDefaults) == 0 {
				return nil
			}
			names := make([]string, 0, len(result.AppliedDefaults))
			for name := range result.AppliedDefaults {
				names = append(names, name)
			}
			sort.Strings(names)
			values := make([]string, 0, len(names))
			for _, name := range names {
				values = append(values, fmt.Sprintf("--%s %s", name, result.AppliedDefaults[name]))
			}
			logger := utils.NewLogger("api", cmd.OutOrStdout(), cmd.ErrOrStderr())
			return logger.Warnf("Using default pagination: %s", strings.Join(values, " "))
		},
	}
	names := make([]string, 0, len(definition.InputSchema.Properties))
	for name := range definition.InputSchema.Properties {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		property := definition.InputSchema.Properties[name]
		command.Flags().String(property.Flag, "", property.Description+" ("+property.Type+")")
	}
	for _, name := range definition.InputSchema.Required {
		if err := command.MarkFlagRequired(definition.InputSchema.Properties[name].Flag); err != nil {
			return fmt.Errorf("register API %s: %w", definition.Name, err)
		}
	}
	group.AddCommand(command)
	return nil
}
