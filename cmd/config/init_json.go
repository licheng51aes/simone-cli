package config

import (
	"strings"

	"simone-cli/internal/api"
	"simone-cli/internal/errs"
	"simone-cli/internal/output"
	"simone-cli/internal/utils"

	"github.com/spf13/cobra"
)

const (
	environmentFlag = "env"
	serverURLFlag   = "server-url"
)

type initSelection struct {
	environment string
	serverURL   string
}

type environmentOption struct {
	Value             string `json:"value"`
	Label             string `json:"label"`
	ServerURL         string `json:"server_url,omitempty"`
	RequiresServerURL bool   `json:"requires_server_url,omitempty"`
	UnavailableReason string `json:"unavailable_reason,omitempty"`
}

func (s initSelection) runJSON(cmd *cobra.Command, config *utils.RootConfig, catalog *api.Catalog, format *output.Format) error {
	hasEnv, hasURL := cmd.Flags().Changed(environmentFlag), cmd.Flags().Changed(serverURLFlag)
	if hasEnv && hasURL {
		return errs.New(errs.InvalidArgument, "use either --env or --server-url, not both")
	}

	options := []environmentOption{
		optionWithURL("local", localEnvironmentLabel, config.ServerLocal),
		optionWithURL("cloud", cloudEnvironmentLabel, config.ServerCloud),
		{Value: "custom", Label: customEnvironmentLabel, RequiresServerURL: true},
	}
	if !hasEnv && !hasURL {
		return format.WriteResult(cmd, struct {
			Type    output.StateType    `json:"type"`
			Prompt  string              `json:"prompt"`
			Options []environmentOption `json:"options"`
		}{Type: output.StateSelectionRequired, Prompt: envPrompt, Options: options})
	}

	var selected environmentOption
	if hasURL {
		selected = optionWithURL("custom", customEnvironmentLabel, s.serverURL)
	} else {
		for _, option := range options {
			if option.Value == s.environment && !option.RequiresServerURL {
				selected = option
				break
			}
		}
		if selected.Value == "" {
			return errs.New(errs.InvalidArgument, "--env must be local or cloud; use --server-url for a custom address")
		}
	}
	if selected.ServerURL == "" {
		return errs.New(errs.InvalidServerURL, "server URL must be an HTTP(S) site root without credentials, query, or fragment")
	}
	if err := saveAndLogin(cmd, catalog, selected.ServerURL, format.Progress(cmd)); err != nil {
		return err
	}
	return format.WriteResult(cmd, struct {
		Type        output.StateType `json:"type"`
		Environment string           `json:"environment"`
		ServerURL   string           `json:"server_url"`
	}{Type: output.StateAuthenticated, Environment: selected.Value, ServerURL: selected.ServerURL})
}

func optionWithURL(value, label, address string) environmentOption {
	address = strings.TrimSpace(address)
	option := environmentOption{Value: value, Label: label}
	if _, err := utils.ParseServerURL(address); err != nil {
		option.UnavailableReason = "invalid_server_url"
	} else {
		option.ServerURL = address
	}
	return option
}
