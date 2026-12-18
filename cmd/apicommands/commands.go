package apicommands

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"simone-cli/internal/api"
	"simone-cli/internal/output"
	"simone-cli/internal/utils"

	"github.com/spf13/cobra"
)

func Register(root *cobra.Command, catalog *api.Catalog) error {
	for _, group := range catalog.PublicGroups() {
		if err := registerGroup(root, group, nil); err != nil {
			return err
		}
	}
	return nil
}

func registerGroup(parent *cobra.Command, group api.Group, replacements map[string]*cobra.Command) error {
	if len(group.Methods) == 1 && group.Methods[0].Standalone {
		return registerMethod(parent, group.Methods[0], replacements[group.Methods[0].Name])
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
		if err := registerGroup(command, child, replacements); err != nil {
			return err
		}
	}
	for _, definition := range group.Methods {
		if err := registerMethod(command, definition, replacements[definition.Name]); err != nil {
			return err
		}
	}
	return nil
}

func registerMethod(group *cobra.Command, definition api.Definition, command *cobra.Command) error {
	for _, existing := range group.Commands() {
		if existing.Name() == definition.Command || existing.HasAlias(definition.Command) {
			return fmt.Errorf("API command %q conflicts with an existing command", definition.Name)
		}
	}
	if command == nil {
		var err error
		command, err = NewMethodCommand(definition, nil)
		if err != nil {
			return err
		}
	} else if command.Name() != definition.Command {
		return fmt.Errorf("replacement for %q has command name %q", definition.Name, command.Name())
	}
	if definition.Name == "ui" {
		if err := registerUIPage(command, definition); err != nil {
			return err
		}
	}
	group.AddCommand(command)
	return nil
}

func NewMethodCommand(definition api.Definition, handle func(*cobra.Command, map[string]string) error) (*cobra.Command, error) {
	var format output.Format
	command := &cobra.Command{
		Use:   definition.Command,
		Short: definition.Description,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			inputs := make(map[string]string)
			for name, property := range definition.InputSchema.Properties {
				if cmd.Flags().Changed(property.Flag) {
					value, err := cmd.Flags().GetString(property.Flag)
					if err != nil {
						return err
					}
					inputs[name] = value
				}
			}
			if handle != nil {
				return handle(cmd, inputs)
			}
			result, err := Execute(cmd.Context(), definition, inputs)
			if format.IsJSON() {
				data, err := authStatusData(result, err)
				if err != nil {
					return err
				}
				return format.WriteResult(cmd, data)
			}
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), strings.TrimSpace(string(result.Raw))); err != nil {
				return err
			}
			return WarnDefaultPagination(cmd, result.AppliedDefaults)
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
			return nil, fmt.Errorf("register API %s: %w", definition.Name, err)
		}
	}
	if definition.Name == "auth.status" {
		format.Bind(command)
	}
	return command, nil
}

func WarnDefaultPagination(cmd *cobra.Command, defaults map[string]string) error {
	if len(defaults) == 0 {
		return nil
	}
	names := make([]string, 0, len(defaults))
	for name := range defaults {
		names = append(names, name)
	}
	sort.Strings(names)
	values := make([]string, 0, len(names))
	for _, name := range names {
		values = append(values, fmt.Sprintf("--%s %s", name, defaults[name]))
	}
	logger := utils.NewLogger("api", cmd.OutOrStdout(), cmd.ErrOrStderr())
	return logger.Warnf("Using default pagination: %s", strings.Join(values, " "))
}

func Execute(ctx context.Context, definition api.Definition, inputs map[string]string) (*api.Response, error) {
	client, config, err := ConfiguredClient()
	if err != nil {
		return nil, err
	}
	return client.Execute(ctx, definition, inputs, config.Token, config.ProjectID)
}

func ConfiguredClient() (*api.Client, *utils.RootConfig, error) {
	config, err := utils.GetRootConfig()
	if err != nil {
		return nil, nil, err
	}
	client, err := api.NewClient(config.ServerUrl, nil)
	if err != nil {
		return nil, nil, err
	}
	return client, config, nil
}
