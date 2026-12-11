package auth

import (
	"simone-cli/internal/api"
	authservice "simone-cli/internal/auth"
	"simone-cli/internal/utils"

	"github.com/spf13/cobra"
)

func newCmdAuthLogin(catalog *api.Catalog) *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: "Authorize the CLI in your browser",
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
			return service.Login(cmd.Context())
		},
	}
}
