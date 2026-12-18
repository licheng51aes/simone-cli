package apicommands

import (
	"simone-cli/internal/api"

	"github.com/spf13/cobra"
)

// RegisterSkipping permits method replacements and excludes commands mounted separately.
func RegisterSkipping(root *cobra.Command, catalog *api.Catalog, replacements map[string]*cobra.Command, skippedNames ...string) error {
	skipped := make(map[string]struct{}, len(skippedNames))
	for _, name := range skippedNames {
		skipped[name] = struct{}{}
	}

	for _, group := range catalog.PublicGroups() {
		filtered, keep := filterSkippedDefinitions(group, skipped)
		if !keep {
			continue
		}
		if err := registerGroup(root, filtered, replacements); err != nil {
			return err
		}
	}
	return nil
}

func filterSkippedDefinitions(group api.Group, skipped map[string]struct{}) (api.Group, bool) {
	filtered := api.Group{
		Name:             group.Name,
		Description:      group.Description,
		OmitFromOverview: group.OmitFromOverview,
	}
	for _, method := range group.Methods {
		if _, skip := skipped[method.Name]; !skip {
			filtered.Methods = append(filtered.Methods, method)
		}
	}
	for _, child := range group.Groups {
		filteredChild, keep := filterSkippedDefinitions(child, skipped)
		if keep {
			filtered.Groups = append(filtered.Groups, filteredChild)
		}
	}
	return filtered, len(filtered.Methods) > 0 || len(filtered.Groups) > 0
}
