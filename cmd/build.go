package cmd

import (
	"simone-cli/cmd/apicommands"
	"simone-cli/cmd/auth"
	"simone-cli/cmd/config"
	"simone-cli/cmd/schema"
	"simone-cli/internal/api"
)

func buildCommands(npmPackageJSON []byte) error {
	catalog, err := api.LoadCatalog()
	if err != nil {
		return err
	}
	rootCmd.AddCommand(
		initCmd,
		auth.NewCommand(catalog),
		config.NewCommand(catalog),
		schema.NewCommand(catalog),
		newSkillsCommand(),
		newVersionCommand(npmPackageJSON),
	)
	return apicommands.Register(rootCmd, catalog)
}
