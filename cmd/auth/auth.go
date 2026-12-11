package auth

import (
	"simone-cli/internal/api"

	"github.com/spf13/cobra"
)

func NewCommand(catalog *api.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Manage authentication",
	}

	cmd.AddCommand(newCmdAuthLogin(catalog))
	cmd.AddCommand(NewCmdAuthLogout(catalog))

	return cmd
}
