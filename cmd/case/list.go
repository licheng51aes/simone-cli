package casecmd

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"simone-cli/internal/api"
	"simone-cli/internal/utils"

	"github.com/spf13/cobra"
)

type ownerMode string

const (
	ownerCurrentUser ownerMode = "person"
	ownerProject     ownerMode = "team"
)

func NewCommand(catalog *api.Catalog) (*cobra.Command, error) {
	person, ok := catalog.Get("case.person-list")
	if !ok {
		return nil, fmt.Errorf("API definition case.person-list is missing")
	}
	team, ok := catalog.Get("case.team-list")
	if !ok {
		return nil, fmt.Errorf("API definition case.team-list is missing")
	}
	personCommand, err := newListCommand(catalog, person, ownerCurrentUser)
	if err != nil {
		return nil, err
	}
	teamCommand, err := newListCommand(catalog, team, ownerProject)
	if err != nil {
		return nil, err
	}

	cmd := &cobra.Command{
		Use:   "case",
		Short: "用例和用例分类",
	}
	cmd.AddCommand(personCommand, teamCommand)
	return cmd, nil
}

func newListCommand(catalog *api.Catalog, definition api.Definition, mode ownerMode) (*cobra.Command, error) {
	short := "查询个人用例；owner 由当前登录用户决定，terminal 与 Web 前端一致"
	if mode == ownerProject {
		short = "查询团队用例；owner 固定为 project，terminal 与 Web 前端一致"
	}
	properties := definition.InputSchema.Properties

	cmd := &cobra.Command{
		Use:   definition.Command,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			config, err := utils.GetRootConfig()
			if err != nil {
				return err
			}
			client, err := api.NewClient(config.ServerUrl, nil)
			if err != nil {
				return err
			}
			terminal, err := currentTerminal(cmd, catalog, client, config.Token, config.ProjectID)
			if err != nil {
				return err
			}

			inputs := make(map[string]string)
			for name, property := range properties {
				if cmd.Flags().Changed(property.Flag) {
					value, err := cmd.Flags().GetString(property.Flag)
					if err != nil {
						return err
					}
					inputs[name] = value
				}
			}

			filter, err := parseFilter(inputs["filter"])
			if err != nil {
				return err
			}
			if err := rejectReservedFilterFields(filter); err != nil {
				return err
			}

			owner := "project"
			if mode == ownerCurrentUser {
				owner, err = currentUserID(cmd, catalog, client, config.Token, config.ProjectID)
				if err != nil {
					return err
				}
			}
			ownerJSON, err := json.Marshal(owner)
			if err != nil {
				return fmt.Errorf("encode case owner filter: %w", err)
			}
			terminalJSON, err := json.Marshal(terminal)
			if err != nil {
				return fmt.Errorf("encode case terminal filter: %w", err)
			}
			filter["owner"] = ownerJSON
			filter["terminal"] = terminalJSON
			filterJSON, err := json.Marshal(filter)
			if err != nil {
				return fmt.Errorf("encode case filter: %w", err)
			}
			inputs["filter"] = string(filterJSON)

			result, err := client.Execute(cmd.Context(), definition, inputs, config.Token, config.ProjectID)
			if err != nil {
				return err
			}
			page, err := projectCaseList(result.Data)
			if err != nil {
				return err
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(caseListResult{Data: page})
		},
	}

	names := make([]string, 0, len(properties))
	for name := range properties {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		property := properties[name]
		usage := property.Description + " (" + property.Type + ")"
		if name == "filter" {
			usage = "FilterParameter JSON object; CLI URL-encodes it; owner is fixed by list type and terminal follows TaskServer clientId (cloud fallback)"
		}
		cmd.Flags().String(property.Flag, "", usage)
	}
	for _, name := range definition.InputSchema.Required {
		if err := cmd.MarkFlagRequired(properties[name].Flag); err != nil {
			return nil, fmt.Errorf("register %s: %w", definition.Name, err)
		}
	}
	return cmd, nil
}

type caseListResult struct {
	Code int          `json:"code"`
	Data caseListPage `json:"data"`
}

type caseListPage struct {
	Page     int            `json:"page"`
	Total    int            `json:"total"`
	CaseDefs []caseListItem `json:"caseDefs"`
}

type caseListVehicle struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

type caseListItem struct {
	ID               string            `json:"id"`
	Name             *string           `json:"name"`
	CaseType         string            `json:"caseType,omitempty"`
	AgentEnabled     *bool             `json:"agentEnabled,omitempty"`
	MapID            string            `json:"mapId,omitempty"`
	MapName          string            `json:"mapName,omitempty"`
	Vehicles         []caseListVehicle `json:"vehicles"`
	SceneAssetID     string            `json:"sceneAssetId,omitempty"`
	SceneAssetName   string            `json:"sceneAssetName,omitempty"`
	SceneAssetType   string            `json:"sceneAssetType,omitempty"`
	SceneAssetFormat string            `json:"sceneAssetFormat,omitempty"`
	Tags             []string          `json:"tags"`
	Notes            string            `json:"notes,omitempty"`
	Thumbnail        string            `json:"thumbnail,omitempty"`
	UserID           string            `json:"userId,omitempty"`
	CreateUsername   string            `json:"createUsername,omitempty"`
	Created          *int64            `json:"created,omitempty"`
	LastModified     *int64            `json:"lastModified,omitempty"`
	SourceMethod     string            `json:"sourceMethod,omitempty"`
	SourceID         string            `json:"sourceId,omitempty"`
	SourceName       string            `json:"sourceName,omitempty"`
}

func projectCaseList(data json.RawMessage) (caseListPage, error) {
	var response struct {
		Page     *int `json:"page"`
		Total    *int `json:"total"`
		CaseDefs []struct {
			Data *struct {
				caseListItem
				BuiltIn bool `json:"builtIn"`
			} `json:"data"`
		} `json:"caseDefs"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return caseListPage{}, fmt.Errorf("decode case list: %w", err)
	}
	if response.Page == nil || response.Total == nil || response.CaseDefs == nil {
		return caseListPage{}, fmt.Errorf("case list response must include page, total, and caseDefs")
	}
	page := caseListPage{
		Page:     *response.Page,
		Total:    *response.Total,
		CaseDefs: make([]caseListItem, 0, len(response.CaseDefs)),
	}
	for i, entry := range response.CaseDefs {
		if entry.Data == nil {
			return caseListPage{}, fmt.Errorf("case list entry %d is missing data", i+1)
		}
		if entry.Data.BuiltIn {
			continue
		}
		item := entry.Data.caseListItem
		if item.ID == "" || item.Name == nil {
			return caseListPage{}, fmt.Errorf("case list entry %d is missing an ID or name", i+1)
		}
		if item.CaseType != "logsim" {
			item.AgentEnabled = nil
		} else if item.AgentEnabled == nil {
			item.AgentEnabled = new(bool)
		}
		if item.Vehicles == nil {
			item.Vehicles = []caseListVehicle{}
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		page.CaseDefs = append(page.CaseDefs, item)
	}
	return page, nil
}

func currentTerminal(
	cmd *cobra.Command,
	catalog *api.Catalog,
	client *api.Client,
	token, projectID string,
) (string, error) {
	definition, ok := catalog.Get("server-config.get")
	if !ok {
		return "", fmt.Errorf("API definition server-config.get is missing")
	}
	clientID, err := client.TaskServerClientID(cmd.Context(), definition, token, projectID)
	if err != nil {
		return "", fmt.Errorf("resolve current terminal for case list: %w", err)
	}
	if clientID == "" {
		return "cloud", nil
	}
	return clientID, nil
}

func currentUserID(
	cmd *cobra.Command,
	catalog *api.Catalog,
	client *api.Client,
	token, projectID string,
) (string, error) {
	definition, ok := catalog.Get("auth.status")
	if !ok {
		return "", fmt.Errorf("API definition auth.status is missing")
	}
	result, err := client.Execute(cmd.Context(), definition, nil, token, projectID)
	if err != nil {
		return "", fmt.Errorf("resolve current user for case person-list: %w", err)
	}
	var session struct {
		UserID string `json:"userId"`
	}
	if result == nil || len(result.Data) == 0 {
		return "", fmt.Errorf("auth.status returned no current session")
	}
	if err := json.Unmarshal(result.Data, &session); err != nil {
		return "", fmt.Errorf("decode current session: %w", err)
	}
	if session.UserID == "" {
		return "", fmt.Errorf("auth.status returned a session without userId")
	}
	return session.UserID, nil
}

func parseFilter(raw string) (map[string]json.RawMessage, error) {
	filter, err := decodeFilter(raw)
	if err != nil {
		return nil, fmt.Errorf("--filter must be a JSON object: %w", err)
	}
	if filter == nil {
		filter = make(map[string]json.RawMessage)
	}
	return filter, nil
}

func decodeFilter(raw string) (map[string]json.RawMessage, error) {
	if strings.TrimSpace(raw) == "" {
		return make(map[string]json.RawMessage), nil
	}
	candidates := []string{raw}
	if decoded, err := url.QueryUnescape(raw); err == nil && decoded != raw {
		candidates = append(candidates, decoded)
	}
	for _, candidate := range candidates {
		var filter map[string]json.RawMessage
		if err := json.Unmarshal([]byte(candidate), &filter); err == nil && filter != nil {
			return filter, nil
		}
	}
	return nil, fmt.Errorf("expected a JSON object")
}

func rejectReservedFilterFields(filter map[string]json.RawMessage) error {
	for key := range filter {
		if strings.EqualFold(key, "owner") || strings.EqualFold(key, "terminal") {
			return fmt.Errorf("--filter.%s is managed by case person-list/team-list and cannot be set", key)
		}
	}
	return nil
}
