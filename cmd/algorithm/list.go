package algorithm

import (
	"encoding/json"
	"fmt"
	"time"

	"simone-cli/cmd/apicommands"
	"simone-cli/internal/api"

	"github.com/spf13/cobra"
)

func NewListCommand(catalog *api.Catalog) (*cobra.Command, error) {
	definition, ok := catalog.Get("algorithm.list")
	if !ok {
		return nil, fmt.Errorf("API definition algorithm.list is missing")
	}
	taskConfig, ok := catalog.Get("server-config.get")
	if !ok {
		return nil, fmt.Errorf("algorithm list requires API definition server-config.get")
	}
	cloudStatus, ok := catalog.Get("user-environment.is-cloud")
	if !ok {
		return nil, fmt.Errorf("algorithm list requires API definition user-environment.is-cloud")
	}
	scope := listScope{taskConfig: taskConfig, cloudStatus: cloudStatus}
	return apicommands.NewMethodCommand(definition, func(cmd *cobra.Command, inputs map[string]string) error {
		client, config, err := apicommands.ConfiguredClient()
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		if err := scope.apply(ctx, client, inputs, config.Token, config.ProjectID); err != nil {
			return err
		}
		result, err := client.Execute(ctx, definition, inputs, config.Token, config.ProjectID)
		if err != nil {
			return err
		}
		page, err := projectAlgorithmList(result.Data)
		if err != nil {
			return err
		}
		if err := json.NewEncoder(cmd.OutOrStdout()).Encode(listResult{Data: page}); err != nil {
			return err
		}
		return apicommands.WarnDefaultPagination(cmd, result.AppliedDefaults)
	})
}

type listResult struct {
	Code int      `json:"code"`
	Data listPage `json:"data"`
}

type listPage struct {
	Page       int        `json:"page"`
	Total      int        `json:"total"`
	Algorithms []listItem `json:"algorithms"`
}

type listItem struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Type         string `json:"type,omitempty"`
	ContentType  string `json:"contentType,omitempty"`
	BuiltIn      bool   `json:"builtIn"`
	CreatorID    string `json:"creatorId,omitempty"`
	Created      *int64 `json:"created,omitempty"`
	LastModified *int64 `json:"lastModified,omitempty"`
	ActivatedID  string `json:"activatedId,omitempty"`
	Version      string `json:"version,omitempty"`
}

func projectAlgorithmList(data json.RawMessage) (listPage, error) {
	var response struct {
		Page  *int `json:"page"`
		Total *int `json:"total"`
		List  []struct {
			ID          string     `json:"id"`
			Name        *string    `json:"name"`
			Type        string     `json:"type"`
			BuiltIn     bool       `json:"builtIn"`
			Creator     string     `json:"creator"`
			CreateAt    *time.Time `json:"createAt"`
			UpdateAt    *time.Time `json:"updateAt"`
			ActivatedID string     `json:"activatedId"`
			Activated   *struct {
				ID       string     `json:"id"`
				Type     string     `json:"type"`
				Version  string     `json:"version"`
				UpdateAt *time.Time `json:"updateAt"`
			} `json:"activated"`
		} `json:"list"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return listPage{}, fmt.Errorf("decode algorithm list: %w", err)
	}
	if response.Page == nil || response.Total == nil || response.List == nil {
		return listPage{}, fmt.Errorf("algorithm list response must include page, total, and list")
	}
	page := listPage{
		Page:       *response.Page,
		Total:      *response.Total,
		Algorithms: make([]listItem, 0, len(response.List)),
	}
	for i, algorithm := range response.List {
		if algorithm.ID == "" || algorithm.Name == nil {
			return listPage{}, fmt.Errorf("algorithm list entry %d is missing an ID or name", i+1)
		}
		item := listItem{
			ID:          algorithm.ID,
			Name:        *algorithm.Name,
			Type:        algorithm.Type,
			BuiltIn:     algorithm.BuiltIn,
			CreatorID:   algorithm.Creator,
			Created:     unixMillis(algorithm.CreateAt),
			ActivatedID: algorithm.ActivatedID,
		}
		if item.BuiltIn {
			item.Type = "builtIn"
		}
		modified := algorithm.UpdateAt
		if version := algorithm.Activated; version != nil {
			item.Version = version.Version
			item.ContentType = version.Type
			if item.ActivatedID == "" {
				item.ActivatedID = version.ID
			}
			if version.UpdateAt != nil && (modified == nil || version.UpdateAt.After(*modified)) {
				modified = version.UpdateAt
			}
		}
		item.LastModified = unixMillis(modified)
		page.Algorithms = append(page.Algorithms, item)
	}
	return page, nil
}

func unixMillis(timestamp *time.Time) *int64 {
	if timestamp == nil {
		return nil
	}
	millis := timestamp.UnixMilli()
	return &millis
}
