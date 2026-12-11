package config

import (
	"simone-cli/internal/api"

	"github.com/spf13/cobra"
)

func NewCommand(catalog *api.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage configuration",
		Long:  `Manage configuration for the application.`,
	}
	cmd.AddCommand(newInitCommand(catalog), newShowCommand())
	return cmd
}
