package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
)

type OpenAPIRef struct {
	File               string            `json:"file"`
	Method             string            `json:"method"`
	Path               string            `json:"path"`
	FixedQuery         map[string]string `json:"fixedQuery,omitempty"`
	DefaultQuery       map[string]string `json:"defaultQuery,omitempty"`
	LocalInputs        map[string]string `json:"localInputs,omitempty"`
	JSONBody           bool              `json:"jsonBody,omitempty"`
	RequiredBodyFields []string          `json:"requiredBodyFields,omitempty"`
	OutputSchemaRef    string            `json:"outputSchemaRef,omitempty"`
}

type openAPIDocument struct {
	root map[string]any
}

func resolveOpenAPI(definition *Definition, documents map[string]*openAPIDocument) error {
	if definition.RequiresAuth == nil {
		return fmt.Errorf("requiresAuth must be explicitly set to true or false")
	}
	ref := definition.OpenAPI
	if definition.Description != "" || definition.Method != "" || definition.Path != "" || definition.InputSchema.Type != "" ||
		len(definition.OutputSchema) != 0 {
		return fmt.Errorf("OpenAPI mapping must not duplicate description, method, path, inputSchema, or outputSchema")
	}
	if ref.Method != "GET" && ref.Method != "POST" && ref.Method != "PUT" &&
		ref.Method != "PATCH" && ref.Method != "DELETE" {
		return fmt.Errorf("unsupported OpenAPI method %q", ref.Method)
	}
	var gatewayPath string
	kind := responseCode
	switch ref.File {
	case "api-task.json":
		if ref.Path != "/api" && !strings.HasPrefix(ref.Path, "/api/") {
			return fmt.Errorf("TaskServer OpenAPI path must start with /api")
		}
		gatewayPath = "/api-task" + strings.TrimPrefix(ref.Path, "/api")
	case "api-user.json", "api-case.json", "api-asset.json", "api-scene.json", "api-evaluation.json":
		if !strings.HasPrefix(ref.Path, "/") || strings.HasPrefix(ref.Path, "//") {
			return fmt.Errorf("%s OpenAPI path must be absolute", ref.File)
		}
		gatewayPath = "/" + strings.TrimSuffix(ref.File, ".json") + ref.Path
		switch ref.File {
		case "api-case.json":
			kind = responseCodeOrSuccess
		case "api-scene.json", "api-evaluation.json":
			kind = responseObject
		}
	default:
		return fmt.Errorf("unsupported OpenAPI file %q", ref.File)
	}

	doc := documents[ref.File]
	if doc == nil {
		data, err := definitions.ReadFile("openapi/" + ref.File)
		if err != nil {
			return fmt.Errorf("read OpenAPI file %s: %w", ref.File, err)
		}
		doc, err = parseOpenAPI(data)
		if err != nil {
			return err
		}
		documents[ref.File] = doc
	}
	paths, err := asObject(doc.root["paths"], "OpenAPI paths")
	if err != nil {
		return err
	}
	pathItem, err := asObject(paths[ref.Path], "OpenAPI path "+ref.Path)
	if err != nil {
		return err
	}
	operation, err := asObject(pathItem[strings.ToLower(ref.Method)], "OpenAPI operation "+ref.Method+" "+ref.Path)
	if err != nil {
		return err
	}
	description, _ := operation["summary"].(string)
	if strings.TrimSpace(description) == "" {
		description, _ = operation["description"].(string)
	}
	if strings.TrimSpace(description) == "" {
		return fmt.Errorf("OpenAPI operation must have a summary or description")
	}

	input := InputSchema{
		Type:       "object",
		Properties: make(map[string]Property),
		Required:   []string{},
	}
	if err := doc.addParameters(&input, *definition.RequiresAuth, pathItem, operation); err != nil {
		return err
	}
	fixedQuery, err := bindFixedQuery(&input, ref.FixedQuery)
	if err != nil {
		return err
	}
	defaultQuery, err := bindDefaultQuery(&input, ref.DefaultQuery)
	if err != nil {
		return err
	}
	for name, schemaRef := range ref.LocalInputs {
		if err := doc.addInput(&input, name, "local", map[string]any{"$ref": schemaRef}, false, nil); err != nil {
			return err
		}
	}
	wholeBody := ref.JSONBody || (!definition.Internal && !definition.Standalone)
	bodyRequired, err := doc.addRequestBody(&input, operation, wholeBody, ref.RequiredBodyFields)
	if err != nil {
		return err
	}
	output, err := doc.responseSchema(operation, kind, ref.OutputSchemaRef)
	if err != nil {
		return err
	}
	definition.Method = ref.Method
	definition.Path = gatewayPath
	definition.Description = description
	definition.InputSchema = input
	definition.OutputSchema = output
	definition.BodyRequired = bodyRequired
	definition.responseKind = kind
	definition.fixedQuery = fixedQuery
	definition.defaultQuery = defaultQuery
	return nil
}

func bindDefaultQuery(input *InputSchema, values map[string]string) (map[string]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	defaults := make(map[string]string, len(values))
	for name, raw := range values {
		property, ok := input.Properties[name]
		if !ok || property.Location != "query" || property.Type == "array" {
			return nil, fmt.Errorf("default query value %q must reference a scalar OpenAPI query parameter", name)
		}
		if slices.Contains(input.Required, name) {
			return nil, fmt.Errorf("default query value %q must reference an optional parameter", name)
		}
		value, err := property.ParseValue(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid default query value %q: %w", name, err)
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("encode default query value %q: %w", name, err)
		}
		property.Default = encoded
		input.Properties[name] = property
		defaults[property.Name] = raw
	}
	return defaults, nil
}

func bindFixedQuery(input *InputSchema, values map[string]string) (map[string]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	fixed := make(map[string]string, len(values))
	for name, raw := range values {
		property, ok := input.Properties[name]
		if !ok || property.Location != "query" || property.Type == "array" {
			return nil, fmt.Errorf("fixed query value %q must reference a scalar OpenAPI query parameter", name)
		}
		if _, err := property.ParseValue(raw); err != nil {
			return nil, fmt.Errorf("invalid fixed query value %q: %w", name, err)
		}
		fixed[property.Name] = raw
		delete(input.Properties, name)
	}
	input.Required = slices.DeleteFunc(input.Required, func(name string) bool {
		_, bound := values[name]
		return bound
	})
	return fixed, nil
}

func parseOpenAPI(data []byte) (*openAPIDocument, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		return nil, fmt.Errorf("parse OpenAPI document: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("OpenAPI document must contain one JSON object")
	}
	version, _ := root["openapi"].(string)
	if !strings.HasPrefix(version, "3.0.") {
		return nil, fmt.Errorf("unsupported OpenAPI version %q; expected 3.0.x", version)
	}
	return &openAPIDocument{root: root}, nil
}

func asObject(value any, name string) (map[string]any, error) {
	object, ok := value.(map[string]any)
	if !ok || object == nil {
		return nil, fmt.Errorf("%s is missing or not an object", name)
	}
	return object, nil
}

func (d *openAPIDocument) reference(ref string) (any, error) {
	if !strings.HasPrefix(ref, "#/components/") {
		return nil, fmt.Errorf("only local OpenAPI component references are supported")
	}
	var current any = d.root
	for _, raw := range strings.Split(ref[2:], "/") {
		part := strings.ReplaceAll(strings.ReplaceAll(raw, "~1", "/"), "~0", "~")
		object, ok := current.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid OpenAPI reference %q", ref)
		}
		var found bool
		current, found = object[part]
		if !found {
			return nil, fmt.Errorf("OpenAPI reference %q not found", ref)
		}
	}
	return current, nil
}

func (d *openAPIDocument) resolveObject(value any, name string) (map[string]any, error) {
	seen := make(map[string]bool)
	for {
		object, err := asObject(value, name)
		if err != nil {
			return nil, err
		}
		refValue, exists := object["$ref"]
		if !exists {
			return object, nil
		}
		ref, ok := refValue.(string)
		if !ok || seen[ref] {
			return nil, fmt.Errorf("invalid or cyclic reference in %s", name)
		}
		seen[ref] = true
		value, err = d.reference(ref)
		if err != nil {
			return nil, err
		}
	}
}

func (d *openAPIDocument) normalizeSchema(value any, stack map[string]bool) (map[string]any, error) {
	object, err := asObject(value, "OpenAPI schema")
	if err != nil {
		return nil, err
	}
	if refValue, exists := object["$ref"]; exists {
		ref, ok := refValue.(string)
		if !ok || stack[ref] {
			return nil, fmt.Errorf("invalid or recursive OpenAPI schema reference")
		}
		target, err := d.reference(ref)
		if err != nil {
			return nil, err
		}
		stack[ref] = true
		result, err := d.normalizeSchema(target, stack)
		delete(stack, ref)
		return result, err
	}

	result := make(map[string]any, len(object))
	for key, value := range object {
		switch key {
		case "nullable":
			if _, ok := value.(bool); !ok {
				return nil, fmt.Errorf("OpenAPI nullable must be a boolean")
			}
		case "properties":
			properties, err := asObject(value, "OpenAPI schema properties")
			if err != nil {
				return nil, err
			}
			normalized := make(map[string]any, len(properties))
			for name, child := range properties {
				normalized[name], err = d.normalizeSchema(child, stack)
				if err != nil {
					return nil, fmt.Errorf("property %q: %w", name, err)
				}
			}
			result[key] = normalized
		case "items", "not":
			result[key], err = d.normalizeSchema(value, stack)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
		case "additionalProperties":
			if _, ok := value.(bool); ok {
				result[key] = value
			} else {
				result[key], err = d.normalizeSchema(value, stack)
				if err != nil {
					return nil, fmt.Errorf("additionalProperties: %w", err)
				}
			}
		case "allOf", "oneOf", "anyOf":
			branches, ok := value.([]any)
			if !ok {
				return nil, fmt.Errorf("OpenAPI %s must be an array", key)
			}
			normalized := make([]any, 0, len(branches))
			for _, branch := range branches {
				child, err := d.normalizeSchema(branch, stack)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", key, err)
				}
				normalized = append(normalized, child)
			}
			result[key] = normalized
		case "exclusiveMinimum", "exclusiveMaximum":
			exclusive, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("OpenAPI %s must be a boolean", key)
			}
			if exclusive {
				bound := strings.TrimPrefix(key, "exclusive")
				bound = strings.ToLower(bound[:1]) + bound[1:]
				value, exists := object[bound]
				if !exists {
					return nil, fmt.Errorf("OpenAPI %s requires %s", key, bound)
				}
				if _, ok := value.(json.Number); !ok {
					return nil, fmt.Errorf("OpenAPI %s must be a number", bound)
				}
				result[key] = value
			}
		default:
			result[key] = value
		}
	}
	if nullable, _ := object["nullable"].(bool); nullable {
		typeName, ok := result["type"].(string)
		if ok {
			result["type"] = []string{typeName, "null"}
		} else {
			result = map[string]any{
				"anyOf": []any{result, map[string]any{"type": "null"}},
			}
		}
	}
	return result, nil
}

func (d *openAPIDocument) addParameters(input *InputSchema, requiresAuth bool, pathItem, operation map[string]any) error {
	parameters := make(map[string]map[string]any)
	for _, owner := range []map[string]any{pathItem, operation} {
		value, exists := owner["parameters"]
		if !exists {
			continue
		}
		list, ok := value.([]any)
		if !ok {
			return fmt.Errorf("OpenAPI parameters must be an array")
		}
		seen := make(map[string]bool)
		for _, raw := range list {
			parameter, err := d.resolveObject(raw, "OpenAPI parameter")
			if err != nil {
				return err
			}
			location, _ := parameter["in"].(string)
			name, _ := parameter["name"].(string)
			if name == "" || location == "" {
				return fmt.Errorf("OpenAPI parameter name and location are required")
			}
			key := location + ":" + name
			if location == "header" {
				key = location + ":" + strings.ToLower(name)
			}
			if seen[key] {
				return fmt.Errorf("duplicate OpenAPI parameter %q", name)
			}
			seen[key] = true
			parameters[key] = parameter
		}
	}
	keys := make([]string, 0, len(parameters))
	for key := range parameters {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parameter := parameters[key]
		location := parameter["in"].(string)
		name := parameter["name"].(string)
		if location == "header" && (strings.EqualFold(name, "authorization") || strings.EqualFold(name, "projectId")) {
			if !requiresAuth {
				return fmt.Errorf("header %q requires configured authentication", name)
			}
			continue
		}
		if location != "query" && location != "path" && location != "header" {
			return fmt.Errorf("unsupported OpenAPI parameter location %q", location)
		}
		if style, exists := parameter["style"]; exists {
			defaultStyle := "simple"
			if location == "query" {
				defaultStyle = "form"
			}
			if actualStyle, ok := style.(string); !ok || actualStyle != defaultStyle {
				return fmt.Errorf("unsupported OpenAPI parameter style for %q", name)
			}
		}
		if allowReserved, exists := parameter["allowReserved"]; exists {
			if allowed, ok := allowReserved.(bool); !ok || allowed {
				return fmt.Errorf("unsupported OpenAPI allowReserved for %q", name)
			}
		}
		required, err := optionalBool(parameter, "required")
		if err != nil {
			return err
		}
		if location == "path" && !required {
			return fmt.Errorf("OpenAPI path parameter %q must be required", name)
		}
		if err := d.addInput(input, name, location, parameter["schema"], required, parameter["description"]); err != nil {
			return err
		}
		if explode, exists := parameter["explode"]; exists {
			enabled, ok := explode.(bool)
			if !ok || input.Properties[name].Type == "array" && !enabled {
				return fmt.Errorf("unsupported OpenAPI explode for %q", name)
			}
		}
		if example, exists := parameter["example"]; exists {
			encoded, err := json.Marshal(example)
			if err != nil {
				return fmt.Errorf("encode OpenAPI example for %q: %w", name, err)
			}
			property := input.Properties[name]
			property.Example = encoded
			input.Properties[name] = property
		}
	}
	return nil
}

func (d *openAPIDocument) addRequestBody(input *InputSchema, operation map[string]any, wholeBody bool, requiredFields []string) (bool, error) {
	raw, exists := operation["requestBody"]
	if !exists {
		if len(requiredFields) != 0 {
			return false, fmt.Errorf("required body fields need an OpenAPI request body")
		}
		return false, nil
	}
	requestBody, err := d.resolveObject(raw, "OpenAPI requestBody")
	if err != nil {
		return false, err
	}
	required, err := optionalBool(requestBody, "required")
	if err != nil {
		return false, err
	}
	content, err := asObject(requestBody["content"], "OpenAPI requestBody content")
	if err != nil {
		return false, err
	}
	media, err := asObject(content["application/json"], "OpenAPI application/json requestBody")
	if err != nil {
		return false, err
	}
	body, err := d.normalizeSchema(media["schema"], make(map[string]bool))
	if err != nil {
		return false, err
	}
	if typeName, ok := body["type"].(string); !ok || typeName != "object" {
		return false, fmt.Errorf("only object OpenAPI request bodies are supported")
	}
	if len(requiredFields) != 0 {
		if !wholeBody || !required {
			return false, fmt.Errorf("required body fields need a required JSON object body")
		}
		if err := requireBodyFields(body, requiredFields); err != nil {
			return false, err
		}
	}
	if wholeBody {
		if _, exists := input.Properties["data"]; exists {
			return false, fmt.Errorf("request body flag data conflicts with an OpenAPI parameter")
		}
		bodySchema, err := json.Marshal(body)
		if err != nil {
			return false, fmt.Errorf("encode OpenAPI request body schema: %w", err)
		}
		input.Properties["data"] = Property{
			Type:        "object",
			Description: "JSON request body",
			Location:    "body-json",
			Name:        "data",
			Flag:        "data",
			BodySchema:  bodySchema,
		}
		if required {
			input.Required = append(input.Required, "data")
		}
		return required, nil
	}
	for key := range body {
		switch key {
		case "type", "description", "properties", "required":
		case "additionalProperties":
			if _, ok := body[key].(bool); ok {
				continue
			}
			fallthrough
		default:
			return false, fmt.Errorf("OpenAPI request body uses unsupported schema keyword %q", key)
		}
	}
	properties, err := asObject(body["properties"], "OpenAPI requestBody properties")
	if err != nil {
		return false, err
	}
	requiredProperties, err := stringSet(body["required"])
	if err != nil {
		return false, err
	}
	if !required && len(requiredProperties) > 0 {
		return false, fmt.Errorf("optional request bodies with required properties are not supported")
	}
	for name := range requiredProperties {
		if _, ok := properties[name]; !ok {
			return false, fmt.Errorf("unknown required requestBody property %q", name)
		}
	}
	names := make([]string, 0, len(properties))
	for name := range properties {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := d.addInput(input, name, "body", properties[name], requiredProperties[name], nil); err != nil {
			return false, err
		}
	}
	return required, nil
}

func requireBodyFields(body map[string]any, fields []string) error {
	properties, err := asObject(body["properties"], "OpenAPI requestBody properties")
	if err != nil {
		return err
	}
	required, err := stringSet(body["required"])
	if err != nil {
		return err
	}
	list, _ := body["required"].([]any)
	seen := make(map[string]bool)
	for _, field := range fields {
		if field == "" || seen[field] {
			return fmt.Errorf("invalid or duplicate required body field %q", field)
		}
		seen[field] = true
		if _, ok := properties[field]; !ok {
			return fmt.Errorf("required body field %q is not an OpenAPI property", field)
		}
		if !required[field] {
			list = append(list, field)
		}
	}
	body["required"] = list
	return nil
}

func (d *openAPIDocument) addInput(input *InputSchema, name, location string, value any, required bool, description any) error {
	if _, exists := input.Properties[name]; exists {
		return fmt.Errorf("OpenAPI input name %q is used in multiple locations", name)
	}
	schema, err := d.normalizeSchema(value, make(map[string]bool))
	if err != nil {
		return fmt.Errorf("OpenAPI input %q: %w", name, err)
	}
	data, err := json.Marshal(schema)
	if err != nil {
		return fmt.Errorf("encode OpenAPI input %q: %w", name, err)
	}
	var property Property
	if schema["type"] == "object" && location == "body" {
		property.Type, property.BodySchema = "object", data
		property.Description, _ = schema["description"].(string)
	} else {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&property); err != nil {
			return fmt.Errorf("decode OpenAPI input %q: %w", name, err)
		}
	}
	if text, _ := description.(string); text != "" {
		property.Description = text
	}
	property.Location, property.Name, property.Flag = location, name, name
	input.Properties[name] = property
	if required {
		input.Required = append(input.Required, name)
	}
	return nil
}

func (d *openAPIDocument) responseSchema(operation map[string]any, kind responseKind, outputSchemaRef string) (json.RawMessage, error) {
	if outputSchemaRef != "" {
		output, err := d.normalizeSchema(map[string]any{"$ref": outputSchemaRef}, make(map[string]bool))
		if err != nil {
			return nil, fmt.Errorf("CLI output schema: %w", err)
		}
		return json.Marshal(output)
	}
	responses, err := asObject(operation["responses"], "OpenAPI responses")
	if err != nil {
		return nil, err
	}
	response, err := d.resolveObject(responses["200"], "OpenAPI 200 response")
	if err != nil {
		return nil, err
	}
	content, err := asObject(response["content"], "OpenAPI response content")
	if err != nil {
		return nil, err
	}
	media, err := asObject(content["application/json"], "OpenAPI application/json response")
	if err != nil {
		return nil, err
	}
	output, err := d.normalizeSchema(media["schema"], make(map[string]bool))
	if err != nil {
		return nil, fmt.Errorf("OpenAPI response schema: %w", err)
	}
	if kind == responseObject {
		return json.Marshal(map[string]any{
			"type": "object",
			"properties": map[string]any{
				"code":    map[string]any{"type": "integer", "enum": []int{0}},
				"success": map[string]any{"type": "boolean", "enum": []bool{true}},
			},
			"anyOf": []any{
				map[string]any{"required": []string{"data"}, "properties": map[string]any{"data": output}},
				map[string]any{"allOf": []any{output, map[string]any{
					"not": map[string]any{"anyOf": []any{
						map[string]any{"required": []string{"code"}},
						map[string]any{"required": []string{"data"}},
					}},
				}}},
			},
		})
	}
	if kind == responseCodeOrSuccess {
		return json.Marshal(map[string]any{
			"type": "object",
			"properties": map[string]any{
				"code":    map[string]any{"type": "integer", "enum": []int{0}},
				"success": map[string]any{"type": "boolean", "enum": []bool{true}},
				"msg":     map[string]any{"type": "string"},
				"data":    output,
			},
			"anyOf": []any{
				map[string]any{"required": []string{"code", "data"}, "properties": map[string]any{"code": map[string]any{}, "data": map[string]any{}}},
				map[string]any{"required": []string{"success"}, "properties": map[string]any{"success": map[string]any{}}},
			},
		})
	}
	// The server wraps controller results, and public commands print that full response.
	marker := "code"
	markerSchema := map[string]any{"type": "integer", "enum": []int{0}}
	data, err := json.Marshal(map[string]any{
		"type":     "object",
		"required": []string{marker, "data"},
		"properties": map[string]any{
			marker: markerSchema,
			"msg":  map[string]any{"type": "string"},
			"data": output,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("encode OpenAPI response schema: %w", err)
	}
	return data, nil
}

func optionalBool(object map[string]any, key string) (bool, error) {
	value, exists := object[key]
	if !exists {
		return false, nil
	}
	result, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("OpenAPI %s must be a boolean", key)
	}
	return result, nil
}

func stringSet(value any) (map[string]bool, error) {
	result := make(map[string]bool)
	if value == nil {
		return result, nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("OpenAPI required must be an array")
	}
	for _, item := range items {
		name, ok := item.(string)
		if !ok || name == "" || result[name] {
			return nil, fmt.Errorf("OpenAPI required contains an invalid or duplicate name")
		}
		result[name] = true
	}
	return result, nil
}
