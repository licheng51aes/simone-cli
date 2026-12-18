package schema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
)

func Lint(input InputDefinition, output json.RawMessage) error {
	var problems []error
	if input.Type != "object" {
		problems = append(problems, fmt.Errorf("inputSchema.type must be object"))
	}
	if input.Properties == nil {
		problems = append(problems, fmt.Errorf("inputSchema.properties must be an object"))
	}
	if input.Required == nil {
		problems = append(problems, fmt.Errorf("inputSchema.required must be an array"))
	}
	if input.AdditionalProperties {
		problems = append(problems, fmt.Errorf("inputSchema.additionalProperties must be false"))
	}

	required := make(map[string]bool)
	for _, name := range input.Required {
		if required[name] {
			problems = append(problems, fmt.Errorf("inputSchema.required contains duplicate %q", name))
		} else if _, ok := input.Properties[name]; !ok {
			problems = append(problems, fmt.Errorf("inputSchema.required references unknown property %q", name))
		}
		required[name] = true
	}
	names := make([]string, 0, len(input.Properties))
	for name := range input.Properties {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		property := input.Properties[name]
		if property.Location == "body-json" || property.Type == "array" || property.Type == "object" {
			if err := property.ValidateConstraints(); err != nil {
				problems = append(problems, fmt.Errorf("inputSchema property %q: %w", name, err))
			}
			continue
		}
		switch property.Type {
		case "string", "integer", "number", "boolean":
		default:
			problems = append(problems, fmt.Errorf("inputSchema property %q has unsupported type %q", name, property.Type))
		}
		if property.MinLength != nil && (property.Type != "string" || *property.MinLength < 0) {
			problems = append(problems, fmt.Errorf("inputSchema property %q has invalid minLength", name))
		}
	}

	node, err := decodeNode(output)
	if err != nil {
		problems = append(problems, fmt.Errorf("outputSchema: %w", err))
	} else {
		lintNode("outputSchema", node, &problems)
	}
	return errors.Join(problems...)
}

func decodeNode(data json.RawMessage) (Node, error) {
	var node Node
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' {
		return node, fmt.Errorf("must be a schema object")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&node); err != nil {
		return node, err
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		return node, fmt.Errorf("must contain exactly one schema object")
	}
	return node, nil
}

func lintNode(location string, node Node, problems *[]error) {
	validTypes := map[string]bool{
		"object": true, "array": true, "string": true, "integer": true,
		"number": true, "boolean": true, "null": true,
	}
	types := make(map[string]bool)
	if node.Type != nil && len(node.Type) == 0 {
		*problems = append(*problems, fmt.Errorf("%s.type must not be empty", location))
	}
	for _, name := range node.Type {
		if !validTypes[name] {
			*problems = append(*problems, fmt.Errorf("%s.type contains unsupported type %q", location, name))
		} else if types[name] {
			*problems = append(*problems, fmt.Errorf("%s.type contains duplicate %q", location, name))
		}
		types[name] = true
	}
	if types["array"] && node.Items == nil {
		*problems = append(*problems, fmt.Errorf("%s.items is required for arrays", location))
	}
	for _, bound := range []*int{node.MinItems, node.MaxItems} {
		if bound != nil && (*bound < 0 || len(types) > 0 && !types["array"]) {
			*problems = append(*problems, fmt.Errorf("%s has invalid array bounds", location))
		}
	}
	if node.MinItems != nil && node.MaxItems != nil && *node.MinItems > *node.MaxItems {
		*problems = append(*problems, fmt.Errorf("%s.minItems exceeds maxItems", location))
	}
	for _, bound := range []*int{node.MinLength, node.MaxLength} {
		if bound != nil && (*bound < 0 || len(types) > 0 && !types["string"]) {
			*problems = append(*problems, fmt.Errorf("%s has invalid string bounds", location))
		}
	}
	if node.MinLength != nil && node.MaxLength != nil && *node.MinLength > *node.MaxLength {
		*problems = append(*problems, fmt.Errorf("%s.minLength exceeds maxLength", location))
	}
	if node.Pattern != nil {
		if len(types) > 0 && !types["string"] {
			*problems = append(*problems, fmt.Errorf("%s.pattern requires a string type", location))
		}
		if _, err := regexp.Compile(*node.Pattern); err != nil {
			*problems = append(*problems, fmt.Errorf("%s.pattern is unsupported: %w", location, err))
		}
	}
	if node.ExclusiveMinimum != nil && (numericValue(*node.ExclusiveMinimum) == nil ||
		len(types) > 0 && !types["number"] && !types["integer"]) {
		*problems = append(*problems, fmt.Errorf("%s.exclusiveMinimum requires a numeric type and a finite bound", location))
	}
	if node.Items != nil {
		if len(types) > 0 && !types["array"] {
			*problems = append(*problems, fmt.Errorf("%s.items requires an array type", location))
		}
		lintNode(location+".items", *node.Items, problems)
	}
	for _, group := range []struct {
		name  string
		nodes []Node
	}{
		{name: "allOf", nodes: node.AllOf},
		{name: "anyOf", nodes: node.AnyOf},
		{name: "oneOf", nodes: node.OneOf},
	} {
		if group.nodes != nil && len(group.nodes) == 0 {
			*problems = append(*problems, fmt.Errorf("%s.%s must not be empty", location, group.name))
		}
		for i, child := range group.nodes {
			lintNode(fmt.Sprintf("%s.%s[%d]", location, group.name, i), child, problems)
		}
	}
	if node.Not != nil {
		lintNode(location+".not", *node.Not, problems)
	}
	if len(node.Properties) > 0 && len(types) > 0 && !types["object"] {
		*problems = append(*problems, fmt.Errorf("%s.properties requires an object type", location))
	}
	required := make(map[string]bool)
	for _, name := range node.Required {
		if required[name] {
			*problems = append(*problems, fmt.Errorf("%s.required contains duplicate %q", location, name))
		} else if _, ok := node.Properties[name]; !ok {
			*problems = append(*problems, fmt.Errorf("%s.required references unknown property %q", location, name))
		}
		required[name] = true
	}
	names := make([]string, 0, len(node.Properties))
	for name := range node.Properties {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		lintNode(location+".properties."+name, node.Properties[name], problems)
	}
	if node.Enum != nil && len(node.Enum) == 0 {
		*problems = append(*problems, fmt.Errorf("%s.enum must not be empty", location))
	}
	if len(node.AdditionalProperties) != 0 {
		raw := bytes.TrimSpace(node.AdditionalProperties)
		switch {
		case bytes.Equal(raw, []byte("true")), bytes.Equal(raw, []byte("false")):
		case len(raw) > 0 && raw[0] == '{':
			child, err := decodeNode(raw)
			if err != nil {
				*problems = append(*problems, fmt.Errorf("%s.additionalProperties: %w", location, err))
			} else {
				lintNode(location+".additionalProperties", child, problems)
			}
		default:
			*problems = append(*problems, fmt.Errorf("%s.additionalProperties must be a boolean or schema object", location))
		}
	}
}
