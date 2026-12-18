package testplanmanage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"simone-cli/cmd/apicommands"
	"simone-cli/internal/api"
	"simone-cli/internal/testlist"

	"github.com/spf13/cobra"
)

func NewListCommand(catalog *api.Catalog) (*cobra.Command, error) {
	definition, ok := catalog.Get("test.plan.list")
	if !ok {
		return nil, fmt.Errorf("API definition test.plan.list is missing")
	}
	return apicommands.NewMethodCommand(definition, func(cmd *cobra.Command, inputs map[string]string) error {
		pageNumber, pageSize, err := testlist.RequestedPagination(definition, inputs, 1)
		if err != nil {
			return err
		}
		if options := inputs["options"]; options != "" {
			encoded, err := encodeOptions(options)
			if err != nil {
				return err
			}
			inputs["options"] = encoded
		}
		client, config, err := apicommands.ConfiguredClient()
		if err != nil {
			return err
		}
		source := testlist.NewReader(catalog, client, config.Token, config.ProjectID)
		ctx := cmd.Context()
		result, err := source.Fetch(ctx, definition, inputs)
		if err != nil {
			return err
		}
		page, err := projectPage(ctx, source, result.Data, pageNumber, pageSize)
		if err != nil {
			return err
		}
		if err := json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
			Code int      `json:"code"`
			Data listPage `json:"data"`
		}{Data: page}); err != nil {
			return err
		}
		return apicommands.WarnDefaultPagination(cmd, result.AppliedDefaults)
	})
}

func encodeOptions(raw string) (string, error) {
	isObject := func(value string) bool {
		return strings.HasPrefix(strings.TrimSpace(value), "{") && json.Valid([]byte(value))
	}
	// TaskServer decodes the options again after the query string is parsed.
	if !isObject(raw) {
		decoded, err := url.PathUnescape(raw)
		if err != nil || !isObject(decoded) {
			return "", fmt.Errorf("--options must be a JSON object or a URI-encoded JSON object")
		}
		raw = decoded
	}
	return url.PathEscape(raw), nil
}

type listPage struct {
	List     []listItem `json:"list"`
	Page     int        `json:"page"`
	PageSize int        `json:"pageSize"`
	Total    int        `json:"total"`
}

func projectPage(ctx context.Context, source testlist.Reader, data json.RawMessage, pageNumber, pageSize int) (listPage, error) {
	var response struct {
		List  []planData `json:"list"`
		Page  *int       `json:"page"`
		Total *int       `json:"total"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return listPage{}, fmt.Errorf("decode test plan list: %w", err)
	}
	if response.List == nil || response.Total == nil || *response.Total < 0 {
		return listPage{}, fmt.Errorf("test plan list response must include valid list and total")
	}
	if response.Page != nil {
		if *response.Page < 1 {
			return listPage{}, fmt.Errorf("test plan list response has an invalid page")
		}
		pageNumber = *response.Page
	}
	page := listPage{Page: pageNumber, PageSize: pageSize, Total: *response.Total, List: make([]listItem, len(response.List))}
	plans := make(map[string]string, len(response.List))
	vehicleIDs, algorithmIDs := make(testlist.IDs), make(testlist.IDs)
	var needUsers, needTypes, needCategories, needSuites bool
	for i, plan := range response.List {
		if plan.ID == "" || plan.Name == nil {
			return listPage{}, fmt.Errorf("test plan list row %d is missing an ID or name", i+1)
		}
		plans[plan.ID] = *plan.Name
		row := plan.summary()
		page.List[i] = row
		needUsers = needUsers || row.UserID != ""
		needTypes = needTypes || row.Type != ""
		needCategories = needCategories || len(plan.CategoryIDs) > 0
		needSuites = needSuites || len(plan.CaseSuiteIDs) > 0
		for _, vehicle := range row.Vehicles {
			vehicleIDs.Add(vehicle.ID)
		}
		for _, algorithm := range row.Algorithms {
			algorithmIDs.Add(algorithm.ID)
		}
	}
	users, err := source.UserNames(ctx, needUsers)
	if err != nil {
		return listPage{}, err
	}
	types, err := source.TestTypeNames(ctx, needTypes)
	if err != nil {
		return listPage{}, err
	}
	vehicles, err := source.VehicleNames(ctx, vehicleIDs.Sorted())
	if err != nil {
		return listPage{}, err
	}
	algorithms, err := source.AlgorithmNames(ctx, algorithmIDs.Sorted())
	if err != nil {
		return listPage{}, err
	}
	categories, suites, err := loadCaseSources(ctx, source, needCategories, needSuites)
	if err != nil {
		return listPage{}, err
	}
	for i := range page.List {
		row := &page.List[i]
		if name := users[row.UserID]; name != "" {
			row.UserName = name
		}
		row.TypeName = types[row.Type]
		row.Categories = caseSources(response.List[i].CategoryIDs, categories, "用例分组")
		row.CaseSuites = caseSources(response.List[i].CaseSuiteIDs, suites, "用例集分组")
		for j := range row.Vehicles {
			vehicle := &row.Vehicles[j]
			if name := vehicles[vehicle.ID]; name != "" {
				vehicle.Name = name
			}
		}
		for j := range row.Algorithms {
			algorithm := &row.Algorithms[j]
			if name := algorithms[algorithm.ID]; name != "" {
				algorithm.Name = name
			}
		}
		if row.TriggerType == "conditional" && row.Trigger != nil && row.Trigger.TestPlanID != "" {
			name, err := linkedPlanName(ctx, source, plans, row.Trigger.TestPlanID)
			if err != nil {
				return listPage{}, err
			}
			row.Trigger.TestPlanName = name
		}
	}
	return page, nil
}
