package api

import (
	"context"
	"encoding/json"
	"fmt"
)

// TaskServerClientID returns an empty ID when the TaskServer has no client configured.
func (c *Client) TaskServerClientID(ctx context.Context, definition Definition, token, projectID string) (string, error) {
	config, err := readTaskServerConfig[struct {
		ClientID string `json:"clientId"`
	}](ctx, c, definition, token, projectID)
	return config.ClientID, err
}

type TaskServerListScope struct {
	ClientID          string `json:"clientId"`
	IsLocalTaskServer *bool  `json:"isLocalTaskServer"`
	IsWindows         *bool  `json:"isWindows"`
}

func (c *Client) TaskServerListScope(ctx context.Context, definition Definition, token, projectID string) (TaskServerListScope, error) {
	return readTaskServerConfig[TaskServerListScope](ctx, c, definition, token, projectID)
}

func readTaskServerConfig[T any](ctx context.Context, client *Client, definition Definition, token, projectID string) (T, error) {
	var zero T
	result, err := client.Execute(ctx, definition, nil, token, projectID)
	if err != nil {
		return zero, err
	}
	var config *T
	if len(result.Data) != 0 {
		if err := json.Unmarshal(result.Data, &config); err != nil {
			return zero, fmt.Errorf("decode task-server config: %w", err)
		}
	}
	if config == nil {
		return zero, fmt.Errorf("server-config.get returned no task-server config")
	}
	return *config, nil
}
