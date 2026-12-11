package auth

import (
	"simone-cli/internal/api"
	authservice "simone-cli/internal/auth"
	"simone-cli/internal/utils"

	"github.com/spf13/cobra"
)

func NewCmdAuthLogout(catalog *api.Catalog) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Revoke the CLI session",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := utils.GetRootConfig()
			if err != nil {
				return err
			}
			service, err := authservice.NewService(config, catalog, cmd.OutOrStdout(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			return service.Logout(cmd.Context())
		},
	}
}
