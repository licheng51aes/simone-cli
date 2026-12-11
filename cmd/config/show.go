package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"simone-cli/internal/utils"

	"github.com/spf13/cobra"
)

func newShowCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show the configuration file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := utils.ConfigPath()
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read configuration %s: %w", path, err)
			}
			var config map[string]json.RawMessage
			if err := json.Unmarshal(data, &config); err != nil {
				return fmt.Errorf("parse configuration %s: %w", path, err)
			}
			if config == nil {
				return fmt.Errorf("parse configuration %s: expected a JSON object", path)
			}
			var formatted bytes.Buffer
			if err := json.Indent(&formatted, data, "", "  "); err != nil {
				return fmt.Errorf("format configuration %s: %w", path, err)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), formatted.String())
			return err
		},
	}
}
