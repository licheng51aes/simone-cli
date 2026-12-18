package vehicleassetlib

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"simone-cli/cmd/apicommands"
	"simone-cli/internal/api"

	"github.com/spf13/cobra"
)

func NewModelListCommand(catalog *api.Catalog) (*cobra.Command, error) {
	return newListCommand(catalog, "asset.vehicle-model.list", "vehicleModel")
}

func NewSensorListCommand(catalog *api.Catalog) (*cobra.Command, error) {
	return newListCommand(catalog, "asset.sensor.list", "sensor")
}

func NewDynamicsListCommand(catalog *api.Catalog) (*cobra.Command, error) {
	return newListCommand(catalog, "asset.dynamics.list", "dynamics")
}

func newListCommand(catalog *api.Catalog, name, key string) (*cobra.Command, error) {
	definition, ok := catalog.Get(name)
	if !ok {
		return nil, fmt.Errorf("API definition %s is missing", name)
	}
	return apicommands.NewMethodCommand(definition, func(cmd *cobra.Command, inputs map[string]string) error {
		options, err := parseListOptions(definition, inputs)
		if err != nil {
			return err
		}
		client, config, err := apicommands.ConfiguredClient()
		if err != nil {
			return err
		}
		result, err := client.Execute(cmd.Context(), definition, inputs, config.Token, config.ProjectID)
		if err != nil {
			return err
		}
		rows, err := decodeAssets(result.Data, key)
		if err != nil {
			return err
		}
		rows = filterAssets(rows, key, options)
		page := listPage{Page: options.page, PageSize: options.pageSize, Total: len(rows)}
		rows = pageAssets(rows, options)
		switch key {
		case "vehicleModel":
			page.VehicleModel = projectRows(rows, projectModel)
		case "sensor":
			page.Sensor = projectRows(rows, projectSensor)
		case "dynamics":
			page.Dynamics = projectRows(rows, projectDynamics)
		default:
			return fmt.Errorf("unsupported vehicle asset group %q", key)
		}
		body := struct {
			Code int      `json:"code"`
			Data listPage `json:"data"`
		}{Data: page}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(body)
	})
}

type listPage struct {
	Page         int64         `json:"page"`
	PageSize     int64         `json:"pageSize"`
	Total        int           `json:"total"`
	VehicleModel []modelRow    `json:"vehicleModel,omitzero"`
	Sensor       []sensorRow   `json:"sensor,omitzero"`
	Dynamics     []dynamicsRow `json:"dynamics,omitzero"`
}

type listOptions struct {
	page, pageSize                  int64
	category, keyword, keywordField string
}

func parseListOptions(definition api.Definition, inputs map[string]string) (listOptions, error) {
	options := listOptions{category: inputs["category"]}
	// With vehicleOnly the server ignores most categories, so filter the Web tree category locally.
	delete(inputs, "category")
	for _, name := range []string{"page", "pageSize", "keyword", "keywordField"} {
		property := definition.InputSchema.Properties[name]
		if property.Location != "local" {
			return listOptions{}, fmt.Errorf("vehicle asset list is missing local input %q", name)
		}
		raw, provided := inputs[name]
		if !provided && len(property.Default) != 0 {
			if property.Type == "string" {
				if err := json.Unmarshal(property.Default, &raw); err != nil {
					return listOptions{}, fmt.Errorf("decode default for --%s: %w", name, err)
				}
			} else {
				raw = string(property.Default)
			}
		}
		value, err := property.ParseValue(raw)
		if err != nil {
			return listOptions{}, fmt.Errorf("invalid --%s: %w", name, err)
		}
		switch name {
		case "page", "pageSize":
			number, ok := value.(int64)
			if !ok || number < 1 {
				return listOptions{}, fmt.Errorf("--%s must be a positive integer", name)
			}
			if name == "page" {
				options.page = number
			} else {
				options.pageSize = number
			}
		case "keyword":
			options.keyword = strings.ToLower(strings.TrimSpace(raw))
		case "keywordField":
			options.keywordField = raw
		}
		delete(inputs, name)
	}
	return options, nil
}

func decodeAssets(data json.RawMessage, key string) ([]assetRecord, error) {
	var groups map[string]json.RawMessage
	if err := json.Unmarshal(data, &groups); err != nil {
		return nil, fmt.Errorf("decode %s assets: %w", key, err)
	}
	if groups == nil {
		return nil, fmt.Errorf("%s asset response must be an object", key)
	}
	raw, found := groups[key]
	if !found && len(groups) == 0 {
		// AssetServer omits the schema key when no assets match.
		return nil, nil
	}
	if !found {
		return nil, fmt.Errorf("asset response is missing the %q group", key)
	}
	var rows []assetRecord
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("decode %s asset rows: %w", key, err)
	}
	if rows == nil {
		return nil, fmt.Errorf("%s asset group must be an array", key)
	}
	for i, row := range rows {
		if row.ID == "" || row.Name == nil {
			return nil, fmt.Errorf("%s asset entry %d is missing an ID or name", key, i+1)
		}
	}
	return rows, nil
}

func filterAssets(rows []assetRecord, key string, options listOptions) []assetRecord {
	rows = slices.DeleteFunc(rows, func(row assetRecord) bool {
		if !inCategory(row.Category, key, options.category) {
			return true
		}
		field := row.ID
		if options.keywordField == "name" {
			field = *row.Name
		}
		return !strings.Contains(strings.ToLower(field), options.keyword)
	})
	slices.SortStableFunc(rows, func(a, b assetRecord) int {
		if a.BuiltIn != b.BuiltIn {
			if a.BuiltIn {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.sortTime(), a.sortTime())
	})
	return rows
}

func inCategory(category, key, selected string) bool {
	if key == "sensor" && category == "perfectsensorFusion" {
		return false
	}
	if selected != "" && selected != key {
		return category == selected
	}
	if key != "sensor" {
		return true
	}
	switch category {
	case "camera", "lidar", "radar", "imu", "gps", "perfectsensor", "perfectPerception", "perfectLocalization",
		"obu", "ultrasonic", "ultrasonic_physical", "objectBasedLidar", "objectBasedCamera", "objectBasedRadar",
		"renderView", "driverView":
		return true
	default:
		return false
	}
}

func pageAssets(rows []assetRecord, options listOptions) []assetRecord {
	total := int64(len(rows))
	if options.page-1 > total/options.pageSize {
		return nil
	}
	start := (options.page - 1) * options.pageSize
	count := min(options.pageSize, total-start)
	return rows[start : start+count]
}

func projectRows[T any](rows []assetRecord, project func(assetRecord) T) []T {
	projected := make([]T, 0, len(rows))
	for _, row := range rows {
		projected = append(projected, project(row))
	}
	return projected
}
