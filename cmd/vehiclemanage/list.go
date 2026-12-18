package vehiclemanage

import (
	"encoding/json"
	"fmt"
	"slices"

	"simone-cli/cmd/apicommands"
	"simone-cli/internal/api"

	"github.com/spf13/cobra"
)

func NewListCommand(catalog *api.Catalog) (*cobra.Command, error) {
	definition, ok := catalog.Get("asset.vehicle.list")
	if !ok {
		return nil, fmt.Errorf("API definition asset.vehicle.list is missing")
	}
	taskConfig, ok := catalog.Get("server-config.get")
	if !ok {
		return nil, fmt.Errorf("vehicle list requires API definition server-config.get")
	}
	modelList, ok := catalog.Get("asset.vehicle-model.list")
	if !ok {
		return nil, fmt.Errorf("vehicle list requires API definition asset.vehicle-model.list")
	}
	return apicommands.NewMethodCommand(definition, func(cmd *cobra.Command, inputs map[string]string) error {
		client, config, err := apicommands.ConfiguredClient()
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		if _, supplied := inputs["clientId"]; !supplied {
			clientID, err := client.TaskServerClientID(ctx, taskConfig, config.Token, config.ProjectID)
			if err != nil {
				return fmt.Errorf("resolve current client for vehicle list: %w", err)
			}
			if clientID != "" {
				inputs["clientId"] = clientID
			}
		}
		result, err := client.Execute(ctx, definition, inputs, config.Token, config.ProjectID)
		if err != nil {
			return err
		}
		page, err := projectVehicleList(result.Data)
		if err != nil {
			return err
		}

		if slices.ContainsFunc(page.Vehicles, func(vehicle vehicleListItem) bool {
			return vehicle.ClassID != "" && vehicle.ModelName == ""
		}) {
			modelInputs := make(map[string]string)
			if language, supplied := inputs["language"]; supplied {
				modelInputs["language"] = language
			}
			models, err := client.Execute(ctx, modelList, modelInputs, config.Token, config.ProjectID)
			if err != nil {
				return fmt.Errorf("resolve vehicle model names: %w", err)
			}
			names, err := decodeVehicleModelNames(models.Data)
			if err != nil {
				return err
			}
			for i := range page.Vehicles {
				vehicle := &page.Vehicles[i]
				if vehicle.ModelName == "" {
					vehicle.ModelName = names[vehicle.ClassID]
				}
			}
		}
		if err := json.NewEncoder(cmd.OutOrStdout()).Encode(vehicleListResult{Data: page}); err != nil {
			return err
		}
		return apicommands.WarnDefaultPagination(cmd, result.AppliedDefaults)
	})
}

type vehicleListResult struct {
	Code int             `json:"code"`
	Data vehicleListPage `json:"data"`
}

type vehicleListPage struct {
	Page     int               `json:"page"`
	Total    int               `json:"total"`
	Vehicles []vehicleListItem `json:"vehicles"`
}

type vehicleListItem struct {
	ID               string               `json:"id"`
	Name             *string              `json:"name"`
	ClassID          string               `json:"classId,omitempty"`
	ModelName        string               `json:"modelName,omitempty"`
	Dynamics         *vehicleListDynamics `json:"dynamics,omitempty"`
	BuiltIn          bool                 `json:"builtIn"`
	UserID           string               `json:"userId,omitempty"`
	CreateUsername   string               `json:"createUsername,omitempty"`
	CreateTime       *int64               `json:"createTime,omitempty"`
	UpdateTime       *int64               `json:"updateTime,omitempty"`
	CalibrationState string               `json:"calibrationState,omitempty"`
}

type vehicleListDynamics struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	Type      string `json:"type,omitempty"`
	Available string `json:"available,omitempty"`
}

func projectVehicleList(data json.RawMessage) (vehicleListPage, error) {
	var response struct {
		Page  *int `json:"page"`
		Total *int `json:"total"`
		List  struct {
			ByID   map[string]*vehicleListItem `json:"byId"`
			AllIDs []string                    `json:"allIds"`
		} `json:"list"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return vehicleListPage{}, fmt.Errorf("decode vehicle list: %w", err)
	}
	if response.Page == nil || response.Total == nil || response.List.ByID == nil || response.List.AllIDs == nil {
		return vehicleListPage{}, fmt.Errorf("vehicle list response must include page, total, list.byId, and list.allIds")
	}
	page := vehicleListPage{
		Page:     *response.Page,
		Total:    *response.Total,
		Vehicles: make([]vehicleListItem, 0, len(response.List.AllIDs)),
	}
	for _, id := range response.List.AllIDs {
		vehicle := response.List.ByID[id]
		if vehicle == nil {
			return vehicleListPage{}, fmt.Errorf("vehicle list entry %q is missing from list.byId", id)
		}
		if id == "" || vehicle.ID != id || vehicle.Name == nil {
			return vehicleListPage{}, fmt.Errorf("vehicle list entry %q has an inconsistent ID or is missing its name", id)
		}
		page.Vehicles = append(page.Vehicles, *vehicle)
	}
	return page, nil
}

func decodeVehicleModelNames(data json.RawMessage) (map[string]string, error) {
	var response *struct {
		Models []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"vehicleModel"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode vehicle model names: %w", err)
	}
	if response == nil {
		return nil, fmt.Errorf("vehicle model list response must be an object")
	}
	names := make(map[string]string, len(response.Models))
	for _, model := range response.Models {
		if model.ID != "" && model.Name != "" {
			names[model.ID] = model.Name
		}
	}
	return names, nil
}
