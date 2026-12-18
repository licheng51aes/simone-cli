package sceneassetlib

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"simone-cli/cmd/apicommands"
	"simone-cli/internal/api"

	"github.com/spf13/cobra"
)

func NewMapSearchCommand(catalog *api.Catalog) (*cobra.Command, error) {
	definition, ok := catalog.Get("asset.map.search")
	if !ok {
		return nil, fmt.Errorf("API definition asset.map.search is missing")
	}
	lookup, ok := catalog.Get("scene-assets.batch-query")
	if !ok {
		return nil, fmt.Errorf("map search requires API definition scene-assets.batch-query")
	}
	syncDefinition, err := sceneSyncDefinition(catalog)
	if err != nil {
		return nil, err
	}
	return apicommands.NewMethodCommand(definition, func(cmd *cobra.Command, inputs map[string]string) error {
		client, config, err := apicommands.ConfiguredClient()
		if err != nil {
			return err
		}
		if _, supplied := inputs["categories"]; !supplied {
			inputs["categories"] = "customized"
		}
		ctx := cmd.Context()
		response, err := client.Execute(ctx, definition, inputs, config.Token, config.ProjectID)
		if err != nil {
			return err
		}
		page, err := projectMaps(response.Data)
		if err != nil {
			return err
		}
		if err := fillLinkedScenes(ctx, client, lookup, page.Maps, inputs["language"], config.Token, config.ProjectID); err != nil {
			return err
		}
		targets := make([]syncTarget, len(page.Maps))
		for i := range page.Maps {
			row := &page.Maps[i]
			targets[i] = syncTarget{path: assetPath("maps", row.ID), dest: &row.Sync}
		}
		if err := loadSyncSnapshots(ctx, client, syncDefinition, targets, config.Token, config.ProjectID); err != nil {
			return err
		}
		return writeList(cmd, page, response.AppliedDefaults)
	})
}

type mapPage struct {
	resultPage
	Maps []mapRow `json:"maps"`
}

type mapRow struct {
	ID                  string        `json:"id"`
	Name                *string       `json:"name"`
	MapType             string        `json:"mapType,omitempty"`
	Category            string        `json:"category,omitempty"`
	BuiltIn             bool          `json:"builtIn"`
	Tags                []string      `json:"tags,omitempty"`
	FileSize            *float64      `json:"fileSize,omitempty"`
	Remark              string        `json:"remark,omitempty"`
	CoordinateTransform string        `json:"coordinateTransform,omitempty"`
	CreatorID           string        `json:"creatorId,omitempty"`
	Created             *int64        `json:"created,omitempty"`
	LastModified        *int64        `json:"lastModified,omitempty"`
	ThumbnailURL        string        `json:"thumbnailUrl"`
	SceneAssetID        string        `json:"sceneAssetId,omitempty"`
	SceneAssetName      string        `json:"sceneAssetName,omitempty"`
	SceneAssetType      string        `json:"sceneAssetType,omitempty"`
	SceneAssetStatus    string        `json:"sceneAssetStatus,omitempty"`
	Sync                *syncSnapshot `json:"sync,omitempty"`
}

func projectMaps(data json.RawMessage) (mapPage, error) {
	var wire struct {
		resultPage
		Maps []struct {
			ID           string  `json:"id"`
			Name         *string `json:"name"`
			MapType      string  `json:"mapType"`
			Category     string  `json:"category"`
			BuiltIn      bool    `json:"builtIn"`
			UserID       string  `json:"userId"`
			Created      *int64  `json:"created"`
			LastModified *int64  `json:"lastModified"`
			Data         struct {
				Tags         []string `json:"tags"`
				Size         *float64 `json:"size"`
				Notes        string   `json:"notes"`
				SceneAssetID string   `json:"sceneAssetId"`
				Projection   struct {
					GeoReference struct {
						LocalEnuExt string `json:"localEnuExt"`
					} `json:"geoReference"`
				} `json:"proj"`
			} `json:"data"`
		} `json:"maps"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return mapPage{}, fmt.Errorf("decode map asset search: %w", err)
	}
	if !wire.valid() || wire.Maps == nil {
		return mapPage{}, fmt.Errorf("map asset search response must include valid page, total, and maps")
	}
	page := mapPage{resultPage: wire.resultPage, Maps: make([]mapRow, 0, len(wire.Maps))}
	for i, row := range wire.Maps {
		if row.ID == "" || row.Name == nil {
			return mapPage{}, fmt.Errorf("map asset entry %d is missing an ID or name", i+1)
		}
		page.Maps = append(page.Maps, mapRow{
			ID:                  row.ID,
			Name:                row.Name,
			MapType:             row.MapType,
			Category:            row.Category,
			BuiltIn:             row.BuiltIn,
			Tags:                row.Data.Tags,
			FileSize:            row.Data.Size,
			Remark:              row.Data.Notes,
			CoordinateTransform: row.Data.Projection.GeoReference.LocalEnuExt,
			CreatorID:           row.UserID,
			Created:             row.Created,
			LastModified:        row.LastModified,
			ThumbnailURL:        "/api-case/maps/thumbnails/" + url.PathEscape(row.ID) + ".png",
			SceneAssetID:        row.Data.SceneAssetID,
		})
	}
	return page, nil
}

func fillLinkedScenes(ctx context.Context, client *api.Client, definition api.Definition, maps []mapRow, language, token, projectID string) error {
	seen := make(map[string]bool)
	var ids []string
	for _, row := range maps {
		if row.SceneAssetID != "" && !seen[row.SceneAssetID] {
			seen[row.SceneAssetID] = true
			ids = append(ids, row.SceneAssetID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	data, err := json.Marshal(struct {
		IDs []string `json:"ids"`
	}{IDs: ids})
	if err != nil {
		return fmt.Errorf("encode linked scene IDs: %w", err)
	}
	inputs := map[string]string{"data": string(data)}
	if language != "" {
		inputs["language"] = language
	}
	response, err := client.Execute(ctx, definition, inputs, token, projectID)
	if err != nil {
		return fmt.Errorf("query linked map scene assets: %w", err)
	}
	type sceneMetadata struct {
		ID     assetID `json:"id"`
		Name   string  `json:"name"`
		Type   string  `json:"assetType"`
		Status string  `json:"status"`
	}
	var scenes struct {
		List []sceneMetadata `json:"list"`
	}
	if err := json.Unmarshal(response.Data, &scenes); err != nil {
		return fmt.Errorf("decode linked map scene assets: %w", err)
	}
	if scenes.List == nil {
		return fmt.Errorf("linked map scene asset response is missing list")
	}
	byID := make(map[string]sceneMetadata, len(scenes.List))
	for _, scene := range scenes.List {
		byID[string(scene.ID)] = scene
	}
	for i := range maps {
		row := &maps[i]
		if scene, ok := byID[row.SceneAssetID]; ok {
			row.SceneAssetName = scene.Name
			row.SceneAssetType = scene.Type
			row.SceneAssetStatus = scene.Status
		}
	}
	return nil
}
