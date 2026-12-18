package schema

import (
	"encoding/json"
	"fmt"
	"strings"

	"simone-cli/internal/api"
	schematypes "simone-cli/internal/schema"

	"github.com/spf13/cobra"
)

func NewCommand(catalog *api.Catalog) *cobra.Command {
	return &cobra.Command{
		Use:     "schema [group [subgroup] [command]]",
		Short:   "List API categories or show API input and output schemas",
		Example: "  simone schema ui\n  simone schema ui page\n  simone schema ui page pageTestPlan",
		Args:    cobra.MaximumNArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			encoder := json.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent("", "  ")
			if len(args) == 0 {
				return encoder.Encode(schemaOverviewOf(catalog.PublicGroups()))
			}
			if args[0] == "ui" && (len(args) <= 2 || args[1] == "page") {
				action, err := uiActionSchema(catalog, args[1:])
				if err != nil {
					return err
				}
				return encoder.Encode(action)
			}
			name := strings.Join(args, ".")
			definition, ok := catalog.Get(name)
			if ok && definition.Standalone {
				return encoder.Encode(schemaOf(definition))
			}
			if group := findGroup(catalog.PublicGroups(), strings.Split(name, ".")); group != nil {
				return encoder.Encode(schemaCategoryOf(name, *group))
			}
			if !ok || definition.Internal {
				return fmt.Errorf("unknown API %q", name)
			}
			return encoder.Encode(schemaOf(definition))
		},
	}
}

func schemaOf(definition api.Definition) schematypes.Envelope {
	result := schematypes.Envelope{
		Name:        strings.ReplaceAll(definition.Name, ".", " "),
		Description: definition.Description,
		InputSchema: schematypes.InputSchema{
			Type:                 definition.InputSchema.Type,
			Required:             append([]string{}, definition.InputSchema.Required...),
			Properties:           make(map[string]schematypes.Property, len(definition.InputSchema.Properties)),
			AdditionalProperties: definition.InputSchema.AdditionalProperties,
		},
		OutputSchema: definition.OutputSchema,
	}
	result.Meta.EnvelopeVersion = "1.0"
	for name, input := range definition.InputSchema.Properties {
		result.InputSchema.Properties[name] = schematypes.Property{
			Type:              input.Type,
			Description:       input.Description,
			Format:            input.Format,
			Example:           input.Example,
			Items:             input.Items,
			Flag:              "--" + input.Flag,
			BodySchema:        input.BodySchema,
			ScalarConstraints: input.ScalarConstraints,
		}
	}
	return result
}

type schemaOverview struct {
	Total      int               `json:"total"`
	Categories []categorySummary `json:"categories"`
}

type categorySummary struct {
	Name          string            `json:"name"`
	Description   string            `json:"description"`
	Total         int               `json:"total"`
	Subcategories []categorySummary `json:"subcategories,omitempty"`
}

type schemaCategory struct {
	Category      string                 `json:"category"`
	Total         int                    `json:"total"`
	Subcategories []categorySummary      `json:"subcategories,omitempty"`
	Schemas       []schematypes.Envelope `json:"schemas"`
}

func findGroup(groups []api.Group, parts []string) *api.Group {
	for i := range groups {
		if groups[i].Name != parts[0] {
			continue
		}
		if len(parts) == 1 {
			return &groups[i]
		}
		return findGroup(groups[i].Groups, parts[1:])
	}
	return nil
}

func summaryOf(group api.Group) categorySummary {
	summary := categorySummary{Name: group.Name, Description: group.Description, Total: len(group.Methods)}
	for _, subgroup := range group.Groups {
		child := summaryOf(subgroup)
		summary.Subcategories = append(summary.Subcategories, child)
		summary.Total += child.Total
	}
	return summary
}

func schemaOverviewOf(groups []api.Group) schemaOverview {
	result := schemaOverview{Categories: make([]categorySummary, 0, len(groups))}
	for _, group := range groups {
		if group.OmitFromOverview {
			continue
		}
		summary := summaryOf(group)
		result.Categories = append(result.Categories, summary)
		result.Total += summary.Total
	}
	return result
}

func schemaCategoryOf(name string, group api.Group) schemaCategory {
	summary := summaryOf(group)
	return schemaCategory{
		Category: name, Total: summary.Total, Subcategories: summary.Subcategories,
		Schemas: appendSchemas(make([]schematypes.Envelope, 0, summary.Total), group),
	}
}

func appendSchemas(schemas []schematypes.Envelope, group api.Group) []schematypes.Envelope {
	for _, definition := range group.Methods {
		schemas = append(schemas, schemaOf(definition))
	}
	for _, child := range group.Groups {
		schemas = appendSchemas(schemas, child)
	}
	return schemas
}
