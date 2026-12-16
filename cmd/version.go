package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func newVersionCommand(npmPackageJSON []byte) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the npm package version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var pkg struct {
				Version string `json:"version"`
			}
			if err := json.Unmarshal(npmPackageJSON, &pkg); err != nil {
				return fmt.Errorf("read embedded npm package version: %w", err)
			}
			if pkg.Version == "" {
				return fmt.Errorf("missing version in embedded npm package manifest")
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), pkg.Version)
			return err
		},
	}
}
