package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"sort"
	"unicode/utf8"
)

func ValidateBody(data []byte, rawSchema json.RawMessage) error {
	node, err := decodeNode(rawSchema)
	if err != nil {
		return fmt.Errorf("decode request body schema: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return fmt.Errorf("request body must be valid JSON")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("request body must contain one JSON value")
	}
	if _, ok := value.(map[string]any); !ok {
		return fmt.Errorf("request body must be a JSON object")
	}
	return validateNode("data", node, value)
}

func validateNode(location string, node Node, value any) error {
	if len(node.Type) > 0 {
		matches := false
		for _, name := range node.Type {
			matches = matches || matchesType(name, value)
		}
		if !matches {
			return fmt.Errorf("%s has an invalid type", location)
		}
	}
	if node.Enum != nil {
		matches := false
		for _, raw := range node.Enum {
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			var allowed any
			if err := decoder.Decode(&allowed); err != nil {
				return fmt.Errorf("%s has an invalid schema enum", location)
			}
			matches = matches || equalJSON(value, allowed)
		}
		if !matches {
			return fmt.Errorf("%s is not an allowed value", location)
		}
	}
	for _, child := range node.AllOf {
		if err := validateNode(location, child, value); err != nil {
			return err
		}
	}
	for _, group := range []struct {
		name string
		list []Node
	}{{"anyOf", node.AnyOf}, {"oneOf", node.OneOf}} {
		if group.list == nil {
			continue
		}
		matches := 0
		for _, child := range group.list {
			if validateNode(location, child, value) == nil {
				matches++
			}
		}
		if matches == 0 || group.name == "oneOf" && matches != 1 {
			return fmt.Errorf("%s does not match %s", location, group.name)
		}
	}
	if node.Not != nil && validateNode(location, *node.Not, value) == nil {
		return fmt.Errorf("%s matches a prohibited schema", location)
	}

	switch v := value.(type) {
	case map[string]any:
		for _, name := range node.Required {
			if _, ok := v[name]; !ok {
				return fmt.Errorf("%s.%s is required", location, name)
			}
		}
		names := make([]string, 0, len(v))
		for name := range v {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if property, ok := node.Properties[name]; ok {
				if err := validateNode(location+"."+name, property, v[name]); err != nil {
					return err
				}
				continue
			}
			if len(node.AdditionalProperties) == 0 || bytes.Equal(bytes.TrimSpace(node.AdditionalProperties), []byte("true")) {
				continue
			}
			if bytes.Equal(bytes.TrimSpace(node.AdditionalProperties), []byte("false")) {
				return fmt.Errorf("%s contains an unsupported property", location)
			}
			child, err := decodeNode(node.AdditionalProperties)
			if err != nil {
				return fmt.Errorf("invalid additionalProperties schema: %w", err)
			}
			if err := validateNode(location+".<additional>", child, v[name]); err != nil {
				return err
			}
		}
	case []any:
		if node.MinItems != nil && len(v) < *node.MinItems {
			return fmt.Errorf("%s has too few items", location)
		}
		if node.MaxItems != nil && len(v) > *node.MaxItems {
			return fmt.Errorf("%s has too many items", location)
		}
		if node.Items != nil {
			for i, item := range v {
				if err := validateNode(fmt.Sprintf("%s[%d]", location, i), *node.Items, item); err != nil {
					return err
				}
			}
		}
	case string:
		length := utf8.RuneCountInString(v)
		if node.MinLength != nil && length < *node.MinLength {
			return fmt.Errorf("%s is too short", location)
		}
		if node.MaxLength != nil && length > *node.MaxLength {
			return fmt.Errorf("%s is too long", location)
		}
		if node.Pattern != nil {
			matches, err := regexp.MatchString(*node.Pattern, v)
			if err != nil {
				return fmt.Errorf("%s has an unsupported pattern: %w", location, err)
			}
			if !matches {
				return fmt.Errorf("%s does not match the required pattern", location)
			}
		}
	case json.Number:
		number := numericValue(v)
		if number == nil {
			return fmt.Errorf("%s is not a supported number", location)
		}
		if node.Minimum != nil {
			minimum := numericValue(*node.Minimum)
			if minimum == nil || number.Cmp(minimum) < 0 {
				return fmt.Errorf("%s is below its minimum", location)
			}
		}
		if node.ExclusiveMinimum != nil {
			minimum := numericValue(*node.ExclusiveMinimum)
			if minimum == nil || number.Cmp(minimum) <= 0 {
				return fmt.Errorf("%s must be greater than %s", location, node.ExclusiveMinimum)
			}
		}
		if node.Maximum != nil {
			maximum := numericValue(*node.Maximum)
			if maximum == nil || number.Cmp(maximum) > 0 {
				return fmt.Errorf("%s is above its maximum", location)
			}
		}
	}
	return nil
}

func matchesType(name string, value any) bool {
	switch name {
	case "null":
		return value == nil
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "number", "integer":
		number, ok := value.(json.Number)
		if !ok {
			return false
		}
		value := numericValue(number)
		return value != nil && (name == "number" || value.IsInt())
	default:
		return false
	}
}

func equalJSON(left, right any) bool {
	if l, ok := left.(json.Number); ok {
		r, ok := right.(json.Number)
		if !ok {
			return false
		}
		a, b := numericValue(l), numericValue(r)
		return a != nil && b != nil && a.Cmp(b) == 0
	}
	if l, ok := left.([]any); ok {
		r, ok := right.([]any)
		if !ok || len(l) != len(r) {
			return false
		}
		for i := range l {
			if !equalJSON(l[i], r[i]) {
				return false
			}
		}
		return true
	}
	if l, ok := left.(map[string]any); ok {
		r, ok := right.(map[string]any)
		if !ok || len(l) != len(r) {
			return false
		}
		for key, value := range l {
			other, exists := r[key]
			if !exists || !equalJSON(value, other) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(left, right)
}
