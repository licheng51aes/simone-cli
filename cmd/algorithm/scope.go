package algorithm

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"simone-cli/internal/api"
)

type listScope struct {
	taskConfig  api.Definition
	cloudStatus api.Definition
}

func (s listScope) apply(ctx context.Context, client *api.Client, inputs map[string]string, token, projectID string) error {
	_, hasClientID := inputs["clientId"]
	_, hasWindows := inputs["isWindows"]
	_, hasType := inputs["type"]
	if hasClientID && hasWindows && hasType {
		return nil
	}
	config, err := client.TaskServerListScope(ctx, s.taskConfig, token, projectID)
	if err != nil {
		return fmt.Errorf("resolve current client scope for algorithm list: %w", err)
	}
	if !hasClientID && config.ClientID != "" {
		inputs["clientId"] = config.ClientID
	}
	if !hasWindows && config.IsWindows != nil {
		inputs["isWindows"] = strconv.FormatBool(*config.IsWindows)
	}
	if hasType {
		return nil
	}
	if config.IsLocalTaskServer == nil {
		return fmt.Errorf("task-server config is missing isLocalTaskServer; specify --type for algorithm list")
	}
	if *config.IsLocalTaskServer {
		inputs["type"] = "client"
		return nil
	}
	result, err := client.Execute(ctx, s.cloudStatus, nil, token, projectID)
	if err != nil {
		return fmt.Errorf("resolve cloud scope for algorithm list: %w", err)
	}
	var environment struct {
		IsCloud *bool `json:"isCloud"`
	}
	if err := json.Unmarshal(result.Data, &environment); err != nil {
		return fmt.Errorf("decode cloud environment for algorithm list: %w", err)
	}
	if environment.IsCloud == nil {
		return fmt.Errorf("cloud environment response is missing isCloud")
	}
	if *environment.IsCloud {
		inputs["type"] = "cloud"
	}
	return nil
}
