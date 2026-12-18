package output

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"simone-cli/internal/errs"

	"github.com/spf13/cobra"
)

type Format struct {
	value string
}

type StateType string

const (
	StateSelectionRequired StateType = "selection_required"
	StateAuthenticated     StateType = "authenticated"
)

type State struct {
	Type StateType `json:"type"`
}

func (f *Format) Bind(cmd *cobra.Command) {
	const flagName = "format"
	cmd.Flags().StringVar(&f.value, flagName, "", "output format: json (omit for default output)")

	validateArgs := cmd.Args
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed(flagName) && !f.IsJSON() {
			return fmt.Errorf("unsupported output format %q: expected json", f.value)
		}
		if validateArgs == nil {
			return nil
		}
		return f.reportError(cmd, errs.Wrap(validateArgs(cmd, args), errs.InvalidArgument))
	}

	flagError := cmd.FlagErrorFunc()
	cmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return f.reportError(cmd, errs.Wrap(flagError(cmd, err), errs.InvalidArgument))
	})

	run := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		return f.reportError(cmd, run(cmd, args))
	}
}

func (f *Format) IsJSON() bool {
	return f.value == "json"
}

func (f *Format) Progress(cmd *cobra.Command) io.Writer {
	if f.IsJSON() {
		return cmd.ErrOrStderr()
	}
	return cmd.OutOrStdout()
}

func (f *Format) WriteResult(cmd *cobra.Command, data any) error {
	if !f.IsJSON() {
		return nil
	}
	result := struct {
		OK   bool `json:"ok"`
		Data any  `json:"data"`
	}{OK: true, Data: data}
	if err := json.NewEncoder(cmd.OutOrStdout()).Encode(result); err != nil {
		return fmt.Errorf("write JSON result: %w", err)
	}
	return nil
}

func (f *Format) reportError(cmd *cobra.Command, err error) error {
	if err == nil || !f.IsJSON() {
		return err
	}
	cmd.SilenceUsage = true
	result := struct {
		OK    bool         `json:"ok"`
		Error errs.Problem `json:"error"`
	}{Error: errs.Describe(err)}
	if writeErr := json.NewEncoder(cmd.ErrOrStderr()).Encode(result); writeErr != nil {
		return errors.Join(err, fmt.Errorf("write JSON error: %w", writeErr))
	}
	cmd.SilenceErrors = true
	return err
}
