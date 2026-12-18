package taskmanage

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"simone-cli/cmd/apicommands"
	"simone-cli/internal/api"
	"simone-cli/internal/testlist"

	"github.com/spf13/cobra"
)

func NewListCommand(catalog *api.Catalog) (*cobra.Command, error) {
	definition, ok := catalog.Get("test.task.list")
	if !ok {
		return nil, fmt.Errorf("API definition test.task.list is missing")
	}
	return apicommands.NewMethodCommand(definition, func(cmd *cobra.Command, inputs map[string]string) error {
		if _, _, err := testlist.RequestedPagination(definition, inputs, 0); err != nil {
			return err
		}
		for _, flag := range []string{"finished", "own"} {
			if value, provided := inputs[flag]; provided && value != "true" && value != "false" {
				return fmt.Errorf("--%s must be true or false", flag)
			}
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
		page, err := projectPage(ctx, source, result.Data)
		if err != nil {
			return err
		}
		if err := json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
			Code int      `json:"code"`
			Data listPage `json:"data"`
		}{Data: page}); err != nil {
			return err
		}
		delete(result.AppliedDefaults, "finished")
		delete(result.AppliedDefaults, "own")
		delete(result.AppliedDefaults, "type")
		return apicommands.WarnDefaultPagination(cmd, result.AppliedDefaults)
	})
}

type listPage struct {
	List     []listItem `json:"list"`
	Page     int        `json:"page"`
	PageSize int        `json:"pageSize"`
	Total    int        `json:"total"`
}

func projectPage(ctx context.Context, source testlist.Reader, data json.RawMessage) (listPage, error) {
	var response struct {
		List []struct {
			taskData
			ParentID json.RawMessage `json:"parentId"`
		} `json:"list"`
		Page     *int `json:"page"`
		PageSize *int `json:"pageSize"`
		Total    *int `json:"total"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return listPage{}, fmt.Errorf("decode task list: %w", err)
	}
	if response.List == nil || response.Page == nil || response.PageSize == nil || response.Total == nil ||
		*response.Page < 0 || *response.PageSize < 1 || *response.Total < 0 {
		return listPage{}, fmt.Errorf("task list response must include valid list, page, pageSize, and total")
	}
	page := listPage{Page: *response.Page, PageSize: *response.PageSize, Total: *response.Total}
	page.List = make([]listItem, len(response.List))
	var loadingIDs []string
	seen := make(testlist.IDs, len(response.List))
	for i, task := range response.List {
		var parentID *string
		if task.ID == "" || json.Unmarshal(task.ParentID, &parentID) != nil || parentID != nil && *parentID == "" {
			return listPage{}, fmt.Errorf("task list row %d is missing a valid ID or parentId", i+1)
		}
		page.List[i].ParentID = parentID
		if parentID != nil && task.Loading {
			if _, duplicate := seen[task.ID]; !duplicate {
				loadingIDs = append(loadingIDs, task.ID)
				seen.Add(task.ID)
			}
		}
	}
	details, err := loadTaskDetails(ctx, source, loadingIDs)
	if err != nil {
		return listPage{}, err
	}

	var needUsers, needTypes, needQueue bool
	vehicleIDs := make(testlist.IDs)
	for i, task := range response.List {
		parentID := page.List[i].ParentID
		if parentID != nil && task.Loading {
			if detail, ok := details[task.ID]; ok {
				task.taskData = detail
			}
		}
		row := projectTask(task.taskData, parentID)
		page.List[i] = row
		needUsers = needUsers || row.UserID != ""
		needTypes = needTypes || row.TestType != ""
		needQueue = needQueue || row.isQueued()
		for _, vehicle := range row.Vehicles {
			if vehicle.lookup {
				vehicleIDs.Add(vehicle.ID)
			}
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
	queue, err := loadSessionQueue(ctx, source, needQueue)
	if err != nil {
		return listPage{}, err
	}
	for i := range page.List {
		row := &page.List[i]
		if name := users[row.UserID]; name != "" {
			row.UserName = name
		}
		row.TestTypeName = types[row.TestType]
		for j := range row.Vehicles {
			vehicle := &row.Vehicles[j]
			if vehicle.lookup && vehicles[vehicle.ID] != "" {
				vehicle.Name = vehicles[vehicle.ID]
			}
		}
		if row.isQueued() {
			if position, ok := queue[row.ID]; ok {
				row.QueuePosition = &position
			}
		}
	}
	return page, nil
}

func loadTaskDetails(ctx context.Context, source testlist.Reader, ids []string) (map[string]taskData, error) {
	result := make(map[string]taskData, len(ids))
	for ids := range slices.Chunk(ids, testlist.IDBatchSize) {
		var response struct {
			Tasks []taskData `json:"tasks"`
		}
		if err := source.Read(ctx, "test.task.get", map[string]string{"taskIds": strings.Join(ids, ",")}, &response); err != nil {
			return nil, err
		}
		if response.Tasks == nil {
			return nil, fmt.Errorf("task detail response is missing tasks")
		}
		for i, task := range response.Tasks {
			if task.ID == "" {
				return nil, fmt.Errorf("task detail row %d is missing an ID", i+1)
			}
			result[task.ID] = task
		}
	}
	return result, nil
}

func loadSessionQueue(ctx context.Context, source testlist.Reader, needed bool) (map[string]int, error) {
	if !needed {
		return nil, nil
	}
	var response struct {
		Queue map[string]int `json:"queue"`
	}
	if err := source.Read(ctx, "test.task.session-queue", nil, &response); err != nil {
		return nil, err
	}
	if response.Queue == nil {
		return nil, fmt.Errorf("task session queue response is missing queue")
	}
	return response.Queue, nil
}
