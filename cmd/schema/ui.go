package schema

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"simone-cli/internal/api"
	schematypes "simone-cli/internal/schema"
)

//go:embed uiActionSchema.json
var uiActionMetadata []byte

var emptyUIParams = json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)

type UIAction struct {
	Description string `json:"description"`
	Params      *struct {
		Schema   json.RawMessage `json:"schema"`
		Required bool            `json:"required"`
	} `json:"params"`
}

func LoadUIActions() (map[string]UIAction, error) {
	var actions map[string]UIAction
	if err := json.Unmarshal(uiActionMetadata, &actions); err != nil {
		return nil, fmt.Errorf("decode UI action metadata: %w", err)
	}
	return actions, nil
}

func LoadUIPageActions() (map[string]UIAction, error) {
	actions, err := LoadUIActions()
	if err != nil {
		return nil, err
	}
	for name := range actions {
		// The Web registry names its navigation actions page*.
		if !strings.HasPrefix(name, "page") {
			delete(actions, name)
		}
	}
	return actions, nil
}

func uiActionSchema(catalog *api.Catalog, args []string) (schematypes.Envelope, error) {
	loadActions := LoadUIActions
	page := len(args) > 0 && args[0] == "page"
	if page {
		loadActions = LoadUIPageActions
		args = args[1:]
	}
	actions, err := loadActions()
	if err != nil {
		return schematypes.Envelope{}, err
	}
	definition, ok := catalog.Get("ui")
	if !ok {
		return schematypes.Envelope{}, fmt.Errorf("UI command is missing from the API catalog")
	}
	result := schemaOf(definition)
	if page {
		result.Name = "ui page"
		result.Description = "Navigate to a page in the online SimOne web app."
	}
	actionProperty := result.InputSchema.Properties["action"]
	if len(args) == 0 {
		names := make([]string, 0, len(actions))
		for name := range actions {
			names = append(names, name)
		}
		sort.Strings(names)
		actionProperty.Enum = make([]json.RawMessage, len(names))
		actionProperty.OneOf = make([]schematypes.EnumOption, len(names))
		for i, name := range names {
			actionProperty.Enum[i] = json.RawMessage(fmt.Sprintf("%q", name))
			actionProperty.OneOf[i] = schematypes.EnumOption{
				Const: actionProperty.Enum[i], Description: actions[name].Description,
			}
		}
		result.InputSchema.Properties["action"] = actionProperty
		return result, nil
	}
	name := args[0]
	action, ok := actions[name]
	if !ok {
		return schematypes.Envelope{}, fmt.Errorf("unknown UI action %q", name)
	}
	result.Description = action.Description
	actionProperty.Enum = []json.RawMessage{json.RawMessage(fmt.Sprintf("%q", name))}
	result.InputSchema.Properties["action"] = actionProperty
	paramsProperty := result.InputSchema.Properties["params"]
	paramsProperty.BodySchema = emptyUIParams
	if action.Params != nil {
		if len(action.Params.Schema) == 0 {
			return schematypes.Envelope{}, fmt.Errorf("UI action %q is missing its params schema", name)
		}
		paramsProperty.BodySchema = action.Params.Schema
		if action.Params.Required {
			result.InputSchema.Required = append(result.InputSchema.Required, "params")
		}
	}
	result.InputSchema.Properties["params"] = paramsProperty
	return result, nil
}
