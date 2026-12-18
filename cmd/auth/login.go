package auth

import (
	"simone-cli/internal/api"
	authservice "simone-cli/internal/auth"
	"simone-cli/internal/output"
	"simone-cli/internal/utils"

	"github.com/spf13/cobra"
)

func newCmdAuthLogin(catalog *api.Catalog) *cobra.Command {
	var format output.Format
	command := &cobra.Command{
		Use:   "login",
		Short: "Authorize the CLI in your browser",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := utils.GetRootConfig()
			if err != nil {
				return err
			}
			service, err := authservice.NewService(config, catalog, format.Progress(cmd), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			if err := service.Login(cmd.Context()); err != nil {
				return err
			}
			return format.WriteResult(cmd, output.State{Type: output.StateAuthenticated})
		},
	}
	format.Bind(command)
	return command
}
