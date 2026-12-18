package sceneassetlib

import (
	"encoding/json"
	"fmt"
	"strconv"

	"simone-cli/cmd/apicommands"
	"simone-cli/internal/api"

	"github.com/spf13/cobra"
)

func NewStaticSceneListCommand(catalog *api.Catalog) (*cobra.Command, error) {
	return newSceneListCommand(catalog, "asset.static-scene.list", true, func(row *staticSceneRow) (*sceneFields, string) {
		return &row.sceneFields, assetPath(row.AssetType, string(row.ID))
	})
}

func NewModelListCommand(catalog *api.Catalog) (*cobra.Command, error) {
	return newSceneListCommand(catalog, "asset.model.list", true, func(row *modelRow) (*sceneFields, string) {
		return &row.sceneFields, assetPath("assets", string(row.ID))
	})
}

func NewReplayListCommand(catalog *api.Catalog) (*cobra.Command, error) {
	return newSceneListCommand(catalog, "asset.replay.list", false, func(row *replayRow) (*sceneFields, string) {
		return &row.sceneFields, assetPath("replay", row.Format, string(row.ID))
	})
}

func newSceneListCommand[T any](catalog *api.Catalog, name string, availableOnly bool, rowInfo func(*T) (*sceneFields, string)) (*cobra.Command, error) {
	definition, ok := catalog.Get(name)
	if !ok {
		return nil, fmt.Errorf("API definition %s is missing", name)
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
		if _, supplied := inputs["status"]; availableOnly && !supplied {
			inputs["status"] = `["available"]`
		}
		result, err := client.Execute(cmd.Context(), definition, inputs, config.Token, config.ProjectID)
		if err != nil {
			return err
		}
		var page scenePage[T]
		if err := json.Unmarshal(result.Data, &page); err != nil {
			return fmt.Errorf("decode %s: %w", name, err)
		}
		if !page.valid() || page.PageSize < 1 || page.List == nil {
			return fmt.Errorf("%s response must include valid page, pageSize, total and list", name)
		}
		targets := make([]syncTarget, len(page.List))
		for i := range page.List {
			row, path := rowInfo(&page.List[i])
			if row.ID == "" || row.Name == nil {
				return fmt.Errorf("%s entry %d is missing an ID or name", name, i+1)
			}
			row.Sync = nil
			targets[i] = syncTarget{path: path, dest: &row.Sync}
		}
		if err := loadSyncSnapshots(cmd.Context(), client, syncDefinition, targets, config.Token, config.ProjectID); err != nil {
			return err
		}
		return writeList(cmd, page, result.AppliedDefaults)
	})
}

type resultPage struct {
	Page  int  `json:"page"`
	Total *int `json:"total"`
}

func (p resultPage) valid() bool {
	return p.Page >= 1 && p.Total != nil && *p.Total >= 0
}

type scenePage[T any] struct {
	resultPage
	PageSize int `json:"pageSize"`
	List     []T `json:"list"`
}

type assetID string

func (id *assetID) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*id = assetID(text)
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return fmt.Errorf("asset ID must be a string or integer: %w", err)
	}
	// Dataverse can return numeric model IDs. Preserve the integer text without float conversion.
	if _, err := strconv.ParseInt(number.String(), 10, 64); err != nil {
		return fmt.Errorf("asset ID must be a string or integer: %w", err)
	}
	*id = assetID(number)
	return nil
}

type sceneFields struct {
	ID           assetID       `json:"id"`
	Name         *string       `json:"name"`
	Format       string        `json:"format,omitempty"`
	Status       string        `json:"status,omitempty"`
	ThumbnailURL string        `json:"thumbnailUrl,omitempty"`
	Tags         []string      `json:"tags,omitempty"`
	Creator      string        `json:"creator,omitempty"`
	CreateTime   *int64        `json:"createTime,omitempty"`
	UpdateTime   *int64        `json:"updateTime,omitempty"`
	FileSize     *int64        `json:"fileSize,omitempty"`
	Remark       string        `json:"remark,omitempty"`
	Sync         *syncSnapshot `json:"sync,omitempty"`
}

type imageQuality struct {
	PSNR  *float64 `json:"psnr,omitempty"`
	SSIM  *float64 `json:"ssim,omitempty"`
	LPIPS *float64 `json:"lpips,omitempty"`
}

type staticSceneRow struct {
	sceneFields
	imageQuality
	AssetType       string   `json:"assetType,omitempty"`
	CollectPlatform string   `json:"collectPlatform,omitempty"`
	GaussianPoints  *float64 `json:"gaussianPoints,omitempty"`
}

type modelRow struct {
	sceneFields
	imageQuality
	ModelType    string        `json:"modelType,omitempty"`
	Type         string        `json:"type,omitempty"`
	SemanticType string        `json:"semanticType,omitempty"`
	Color        string        `json:"color,omitempty"`
	SourceType   string        `json:"sourceType,omitempty"`
	GeometrySize *geometrySize `json:"geometrySize,omitempty"`
}

type geometrySize struct {
	Unit   string   `json:"unit,omitempty"`
	Length *float64 `json:"length,omitempty"`
	Width  *float64 `json:"width,omitempty"`
	Height *float64 `json:"height,omitempty"`
}

type replayRow struct {
	sceneFields
	CollectPlatform string `json:"collectPlatform,omitempty"`
	FolderSize      *int64 `json:"folderSize,omitempty"`
	RawID           string `json:"rawId,omitempty"`
	RawDataName     string `json:"rawDataName,omitempty"`
	TaskID          string `json:"taskId,omitempty"`
}

func writeList[T any](cmd *cobra.Command, page T, defaults map[string]string) error {
	body := struct {
		Code int `json:"code"`
		Data T   `json:"data"`
	}{Data: page}
	if err := json.NewEncoder(cmd.OutOrStdout()).Encode(body); err != nil {
		return err
	}
	return apicommands.WarnDefaultPagination(cmd, defaults)
}
