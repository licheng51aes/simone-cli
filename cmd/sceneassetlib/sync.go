package sceneassetlib

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"simone-cli/internal/api"
)

// TaskServer only processes the first 100 paths in each batch.
const syncBatchLimit = 100

var assetPathSegment = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,127}$`)

func assetPath(segments ...string) string {
	for _, segment := range segments {
		if !assetPathSegment.MatchString(segment) {
			return ""
		}
	}
	return strings.Join(segments, "/") + "/"
}

type syncSnapshot struct {
	Path          string  `json:"path"`
	Status        string  `json:"status"`
	Percentage    float64 `json:"percentage"`
	FailureReason string  `json:"failureReason,omitempty"`
}

type syncTarget struct {
	path string
	dest **syncSnapshot
}

func sceneSyncDefinition(catalog *api.Catalog) (api.Definition, error) {
	definition, ok := catalog.Get("asset-sync.status-batch")
	if !ok {
		return api.Definition{}, fmt.Errorf("scene asset lists require API definition asset-sync.status-batch")
	}
	return definition, nil
}

func loadSyncSnapshots(ctx context.Context, client *api.Client, definition api.Definition, targets []syncTarget, token, projectID string) error {
	destinations := make(map[string][]**syncSnapshot)
	var paths []string
	for _, target := range targets {
		if target.path == "" {
			continue
		}
		if _, exists := destinations[target.path]; !exists {
			paths = append(paths, target.path)
		}
		destinations[target.path] = append(destinations[target.path], target.dest)
	}
	for batch := range slices.Chunk(paths, syncBatchLimit) {
		reports, err := fetchSyncReports(ctx, client, definition, batch, token, projectID)
		if err != nil {
			return err
		}
		for _, path := range batch {
			report, ok := reports[path]
			if !ok {
				return fmt.Errorf("sync status response is missing a requested path")
			}
			snapshot, err := report.snapshot()
			if err != nil {
				return err
			}
			for _, destination := range destinations[path] {
				*destination = &snapshot
			}
		}
	}
	return nil
}

type syncReport struct {
	Path        string  `json:"path"`
	IsRunning   *bool   `json:"isRunning"`
	Percentage  *string `json:"percentage"`
	Verified    *bool   `json:"verified"`
	Error       string  `json:"error"`
	VerifyError string  `json:"verifyError"`
}

func fetchSyncReports(ctx context.Context, client *api.Client, definition api.Definition, paths []string, token, projectID string) (map[string]syncReport, error) {
	body, err := json.Marshal(struct {
		Paths []string `json:"paths"`
	}{Paths: paths})
	if err != nil {
		return nil, fmt.Errorf("encode scene asset sync paths: %w", err)
	}
	response, err := client.Execute(ctx, definition, map[string]string{"data": string(body)}, token, projectID)
	if err != nil {
		return nil, fmt.Errorf("query scene asset sync status: %w", err)
	}
	var rows []syncReport
	if err := json.Unmarshal(response.Data, &rows); err != nil {
		return nil, fmt.Errorf("decode scene asset sync status: %w", err)
	}
	reports := make(map[string]syncReport, len(rows))
	for _, row := range rows {
		if _, duplicate := reports[row.Path]; duplicate || row.Path == "" {
			return nil, fmt.Errorf("sync status response contains a missing or duplicate path")
		}
		reports[row.Path] = row
	}
	return reports, nil
}

func (row syncReport) snapshot() (syncSnapshot, error) {
	if row.IsRunning == nil || row.Percentage == nil {
		return syncSnapshot{}, fmt.Errorf("sync status response is missing progress fields")
	}
	snapshot := syncSnapshot{Path: row.Path}
	if *row.Percentage == "queued" {
		snapshot.Status = "waiting"
		return snapshot, nil
	}
	pct, err := strconv.ParseFloat(strings.TrimSuffix(*row.Percentage, "%"), 64)
	if err != nil || math.IsNaN(pct) || pct < 0 || pct > 100 {
		return syncSnapshot{}, fmt.Errorf("sync status response has invalid progress")
	}
	snapshot.Percentage = pct
	snapshot.FailureReason = row.Error
	if snapshot.FailureReason == "" {
		snapshot.FailureReason = row.VerifyError
	}
	switch {
	case *row.IsRunning:
		snapshot.Status = "syncing"
	case snapshot.FailureReason != "" || (row.Verified != nil && !*row.Verified):
		snapshot.Status = "failed"
	case pct == 100 && row.Verified != nil && *row.Verified:
		snapshot.Status = "synced"
	case pct == 100:
		snapshot.Status = "verifying"
	case pct > 0:
		snapshot.Status = "failed"
	default:
		snapshot.Status = "not_synced"
	}
	return snapshot, nil
}
