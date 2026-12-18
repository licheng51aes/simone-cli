package testplanmanage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"simone-cli/internal/api"
	"simone-cli/internal/testlist"
)

type caseSource struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parentId"`
}

type caseSourceRef struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Path string `json:"path,omitempty"`
}

func loadCaseSources(ctx context.Context, source testlist.Reader, needCategories, needSuites bool) (categories, suites map[string]caseSource, err error) {
	if needCategories {
		var response struct {
			Categories []caseSource `json:"categories"`
		}
		query := map[string]string{"withCases": "false", "owner": "project", "type": "openscenario"}
		if err := source.Read(ctx, "case.category-list", query, &response); err != nil {
			return nil, nil, err
		}
		if response.Categories == nil {
			return nil, nil, fmt.Errorf("case category response is missing categories")
		}
		categories = make(map[string]caseSource, len(response.Categories))
		for i, category := range response.Categories {
			if category.ID == "" {
				return nil, nil, fmt.Errorf("case category row %d is missing an ID", i+1)
			}
			categories[category.ID] = category
		}
	}
	if needSuites {
		var response struct {
			ByID map[string]caseSource `json:"byId"`
		}
		if err := source.Read(ctx, "test-list.project-case-suites", nil, &response); err != nil {
			return nil, nil, err
		}
		if response.ByID == nil {
			return nil, nil, fmt.Errorf("case suite response is missing byId")
		}
		suites = response.ByID
	}
	return categories, suites, nil
}

func caseSources(ids []string, items map[string]caseSource, root string) []caseSourceRef {
	refs := make([]caseSourceRef, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		ref := caseSourceRef{ID: id}
		if item, ok := items[id]; ok {
			ref.Name = item.Name
			ref.Path = caseSourcePath(id, items, root)
		}
		refs = append(refs, ref)
	}
	return refs
}

func caseSourcePath(id string, items map[string]caseSource, root string) string {
	var parts []string
	seen := make(testlist.IDs)
	for id != "" && id != "projectCategory" {
		item, ok := items[id]
		if !ok || item.Name == "" {
			return ""
		}
		if _, cycle := seen[id]; cycle {
			return ""
		}
		seen.Add(id)
		parts = append(parts, item.Name)
		id = item.ParentID
	}
	parts = append(parts, root)
	slices.Reverse(parts)
	return strings.Join(parts, "/")
}

func linkedPlanName(ctx context.Context, source testlist.Reader, plans map[string]string, id string) (string, error) {
	if name, ok := plans[id]; ok {
		return name, nil
	}
	var response struct {
		ID   string  `json:"id"`
		Name *string `json:"name"`
	}
	if err := source.Read(ctx, "test.plan.get", map[string]string{"id": id}, &response); err != nil {
		var httpErr *api.HTTPError
		if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound {
			plans[id] = ""
			return "", nil
		}
		return "", err
	}
	if response.ID != id || response.Name == nil {
		return "", fmt.Errorf("linked test plan response is missing a matching ID or name")
	}
	plans[id] = *response.Name
	return *response.Name, nil
}
