package testlist

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"simone-cli/internal/api"
)

const IDBatchSize = 50

type Reader struct {
	catalog   *api.Catalog
	client    *api.Client
	token     string
	projectID string
}

func NewReader(catalog *api.Catalog, client *api.Client, token, projectID string) Reader {
	return Reader{catalog, client, token, projectID}
}

func (r Reader) Fetch(ctx context.Context, definition api.Definition, inputs map[string]string) (*api.Response, error) {
	return r.client.Execute(ctx, definition, inputs, r.token, r.projectID)
}

func (r Reader) Read(ctx context.Context, operation string, inputs map[string]string, dest any) error {
	definition, ok := r.catalog.Get(operation)
	if !ok {
		return fmt.Errorf("API definition %s is missing", operation)
	}
	result, err := r.Fetch(ctx, definition, inputs)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(result.Data, dest); err != nil {
		return fmt.Errorf("decode %s: %w", operation, err)
	}
	return nil
}

type namedAsset struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

type Vehicle struct {
	ID         string `json:"id"`
	Name       string `json:"name,omitempty"`
	InstanceID string `json:"instanceId,omitempty"`
}

type Algorithm struct {
	ID                string `json:"id,omitempty"`
	Name              string `json:"name,omitempty"`
	VersionID         string `json:"versionId,omitempty"`
	Version           string `json:"version,omitempty"`
	VehicleInstanceID string `json:"vehicleInstanceId,omitempty"`
	ControllerID      string `json:"controllerId,omitempty"`
	ControllerName    string `json:"controllerName,omitempty"`
}

func (r Reader) UserNames(ctx context.Context, needed bool) (map[string]string, error) {
	if !needed {
		return nil, nil
	}
	var response struct {
		Users map[string]string `json:"users"`
	}
	if err := r.Read(ctx, "test-list.user-names", nil, &response); err != nil {
		return nil, err
	}
	if response.Users == nil {
		return nil, fmt.Errorf("user name response is missing users")
	}
	return response.Users, nil
}

func (r Reader) TestTypeNames(ctx context.Context, needed bool) (map[string]string, error) {
	if !needed {
		return nil, nil
	}
	var response struct {
		TestTypes []namedAsset `json:"testTypes"`
	}
	if err := r.Read(ctx, "server-config.get", nil, &response); err != nil {
		return nil, err
	}
	return indexedNames(response.TestTypes, "test type")
}

func (r Reader) VehicleNames(ctx context.Context, ids []string) (map[string]string, error) {
	names := make(map[string]string, len(ids))
	for ids := range slices.Chunk(ids, IDBatchSize) {
		body, err := json.Marshal(struct {
			IDs  []string `json:"ids"`
			Crop bool     `json:"crop"`
		}{ids, true})
		if err != nil {
			return nil, fmt.Errorf("encode vehicle lookup: %w", err)
		}
		var response struct {
			Vehicles []namedAsset `json:"vehicles"`
		}
		if err := r.Read(ctx, "test-list.vehicles-by-ids", map[string]string{"data": string(body)}, &response); err != nil {
			return nil, err
		}
		batch, err := indexedNames(response.Vehicles, "vehicle")
		if err != nil {
			return nil, err
		}
		for id, name := range batch {
			names[id] = name
		}
	}
	return names, nil
}

func (r Reader) AlgorithmNames(ctx context.Context, ids []string) (map[string]string, error) {
	names := make(map[string]string, len(ids))
	for ids := range slices.Chunk(ids, IDBatchSize) {
		var response []namedAsset
		if err := r.Read(ctx, "test-list.algorithms-by-ids", map[string]string{"ids": strings.Join(ids, ",")}, &response); err != nil {
			return nil, err
		}
		batch, err := indexedNames(response, "algorithm")
		if err != nil {
			return nil, err
		}
		for id, name := range batch {
			names[id] = name
		}
	}
	return names, nil
}

func indexedNames(rows []namedAsset, label string) (map[string]string, error) {
	if rows == nil {
		return nil, fmt.Errorf("%s lookup response is missing its list", label)
	}
	names := make(map[string]string, len(rows))
	for i, row := range rows {
		if row.ID == "" {
			return nil, fmt.Errorf("%s lookup row %d is missing an ID", label, i+1)
		}
		names[row.ID] = row.Name
	}
	return names, nil
}

type IDs map[string]struct{}

func (ids IDs) Add(id string) {
	if id != "" {
		ids[id] = struct{}{}
	}
}

func (ids IDs) Sorted() []string {
	values := make([]string, 0, len(ids))
	for id := range ids {
		values = append(values, id)
	}
	slices.Sort(values)
	return values
}

func RequestedPagination(definition api.Definition, inputs map[string]string, firstPage int) (page, size int, err error) {
	read := func(name string, minimum int) (int, error) {
		raw, provided := inputs[name]
		if !provided {
			if err := json.Unmarshal(definition.InputSchema.Properties[name].Default, &raw); err != nil {
				return 0, fmt.Errorf("missing valid default for --%s: %w", name, err)
			}
		}
		value, err := strconv.Atoi(raw)
		if err != nil || value < minimum {
			return 0, fmt.Errorf("--%s must be an integer of at least %d", name, minimum)
		}
		return value, nil
	}
	page, err = read("page", firstPage)
	if err != nil {
		return 0, 0, err
	}
	size, err = read("pageSize", 1)
	return page, size, err
}

func Millis(timestamp *time.Time) *int64 {
	if timestamp == nil {
		return nil
	}
	millis := timestamp.UnixMilli()
	return &millis
}
