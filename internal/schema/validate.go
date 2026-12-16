package schema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func (p InputProperty) ValidateConstraints() error {
	if p.Location == "body-json" || (p.Location == "body" && p.Type == "object") {
		if p.Type != "object" || len(p.BodySchema) == 0 {
			return fmt.Errorf("JSON request body requires an object schema")
		}
		node, err := decodeNode(p.BodySchema)
		if err != nil {
			return fmt.Errorf("invalid JSON request body schema: %w", err)
		}
		var problems []error
		lintNode("requestBody", node, &problems)
		if len(problems) != 0 {
			return fmt.Errorf("invalid JSON request body schema: %w", errors.Join(problems...))
		}
		return nil
	}
	if p.Type == "array" {
		if p.Location != "query" || p.Items == nil || len(p.Items.Type) != 1 || p.Items.Type[0] != "string" {
			return fmt.Errorf("only query arrays of strings are supported")
		}
		if p.MinLength != nil || p.MaxLength != nil || p.Pattern != nil || p.Enum != nil ||
			p.Minimum != nil || p.Maximum != nil || p.ExclusiveMinimum != nil || p.ExclusiveMaximum != nil || len(p.Default) != 0 {
			return fmt.Errorf("unsupported query array constraints")
		}
		var problems []error
		lintNode("items", *p.Items, &problems)
		if len(problems) != 0 {
			return fmt.Errorf("invalid array item schema: %w", errors.Join(problems...))
		}
		return nil
	}
	if p.Items != nil {
		return fmt.Errorf("items requires an array type")
	}
	switch p.Type {
	case "string", "integer", "number", "boolean":
	default:
		return fmt.Errorf("unsupported scalar type %q", p.Type)
	}
	for _, length := range []*int{p.MinLength, p.MaxLength} {
		if length != nil && (p.Type != "string" || *length < 0) {
			return fmt.Errorf("length bounds require a string and a non-negative integer")
		}
	}
	if p.MinLength != nil && p.MaxLength != nil && *p.MinLength > *p.MaxLength {
		return fmt.Errorf("minLength exceeds maxLength")
	}
	if p.Pattern != nil {
		if p.Type != "string" {
			return fmt.Errorf("pattern requires a string")
		}
		if _, err := regexp.Compile(*p.Pattern); err != nil {
			return fmt.Errorf("unsupported pattern: %w", err)
		}
	}
	for _, bound := range p.bounds() {
		if bound.limit != nil {
			if (p.Type != "integer" && p.Type != "number") || numericValue(*bound.limit) == nil {
				return fmt.Errorf("%s requires a numeric type and a finite bound", bound.keyword)
			}
		}
	}
	if p.Enum != nil && len(p.Enum) == 0 {
		return fmt.Errorf("enum must not be empty")
	}
	for _, raw := range p.Enum {
		if _, err := p.enumValue(raw); err != nil {
			return err
		}
	}
	if len(p.Default) != 0 {
		decoder := json.NewDecoder(bytes.NewReader(p.Default))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return fmt.Errorf("invalid default: %w", err)
		}
		var raw string
		switch v := value.(type) {
		case string:
			if p.Type != "string" {
				return fmt.Errorf("default does not match type %s", p.Type)
			}
			raw = v
		case bool:
			if p.Type != "boolean" {
				return fmt.Errorf("default does not match type %s", p.Type)
			}
			raw = strconv.FormatBool(v)
		case json.Number:
			if p.Type != "integer" && p.Type != "number" {
				return fmt.Errorf("default does not match type %s", p.Type)
			}
			raw = v.String()
		default:
			return fmt.Errorf("default does not match type %s", p.Type)
		}
		if _, err := p.ParseValue(raw); err != nil {
			return fmt.Errorf("invalid default: %w", err)
		}
	}
	return nil
}

func (p InputProperty) ParseValue(raw string) (any, error) {
	var value any
	var number *big.Rat
	switch p.Type {
	case "object":
		data := bytes.TrimSpace([]byte(raw))
		if p.Location != "body" || !utf8.ValidString(raw) || len(data) == 0 || data[0] != '{' || !json.Valid(data) {
			return nil, fmt.Errorf("must be a JSON object")
		}
		if err := ValidateBody(data, p.BodySchema); err != nil {
			return nil, err
		}
		return json.RawMessage(data), nil
	case "array":
		if p.Location != "query" || p.Items == nil {
			return nil, fmt.Errorf("invalid query array schema")
		}
		var values []json.RawMessage
		if !utf8.ValidString(raw) || json.Unmarshal([]byte(raw), &values) != nil || values == nil {
			return nil, fmt.Errorf("must be a JSON array of strings")
		}
		if len(values) == 0 {
			return nil, fmt.Errorf("must contain at least one item")
		}
		items := make([]string, len(values))
		for i, value := range values {
			if len(value) == 0 || value[0] != '"' || json.Unmarshal(value, &items[i]) != nil {
				return nil, fmt.Errorf("item %d must be a string", i)
			}
			item := items[i]
			if err := validateNode(fmt.Sprintf("item %d", i), *p.Items, item); err != nil {
				return nil, err
			}
		}
		return items, nil
	case "string":
		if !utf8.ValidString(raw) {
			return nil, fmt.Errorf("must be valid UTF-8")
		}
		length := utf8.RuneCountInString(raw)
		if p.MinLength != nil && length < *p.MinLength {
			return nil, fmt.Errorf("must contain at least %d characters", *p.MinLength)
		}
		if p.MaxLength != nil && length > *p.MaxLength {
			return nil, fmt.Errorf("must contain at most %d characters", *p.MaxLength)
		}
		if p.Pattern != nil {
			matched, err := regexp.MatchString(*p.Pattern, raw)
			if err != nil || !matched {
				return nil, fmt.Errorf("must match pattern %q", *p.Pattern)
			}
		}
		switch p.Format {
		case "date":
			if _, err := time.Parse(time.DateOnly, raw); err != nil {
				return nil, fmt.Errorf("must be a date (YYYY-MM-DD)")
			}
		case "date-time":
			if _, err := time.Parse(time.RFC3339, raw); err != nil {
				return nil, fmt.Errorf("must be an RFC 3339 date-time")
			}
		}
		value = raw
	case "integer":
		bits := 64
		if p.Format == "int32" {
			bits = 32
		}
		n, err := strconv.ParseInt(raw, 10, bits)
		if err != nil {
			return nil, fmt.Errorf("must be a signed %d-bit integer", bits)
		}
		number = new(big.Rat).SetInt64(n)
		value = n
	case "number":
		n := json.Number(raw)
		number = numericValue(n)
		if number == nil {
			return nil, fmt.Errorf("must be a finite JSON number")
		}
		value = n
	case "boolean":
		if raw != "true" && raw != "false" {
			return nil, fmt.Errorf("must be true or false")
		}
		value = raw == "true"
	default:
		return nil, fmt.Errorf("unsupported scalar type %q", p.Type)
	}
	for _, bound := range p.bounds() {
		if bound.limit != nil {
			cmp := number.Cmp(numericValue(*bound.limit)) * bound.direction
			if cmp < 0 || cmp == 0 && bound.exclusive {
				return nil, fmt.Errorf("violates %s (%s)", bound.keyword, bound.limit)
			}
		}
	}
	if p.Enum != nil {
		for _, raw := range p.Enum {
			allowed, err := p.enumValue(raw)
			if err != nil {
				return nil, err
			}
			if allowedNumber, ok := allowed.(*big.Rat); ok {
				if number.Cmp(allowedNumber) == 0 {
					return value, nil
				}
			} else if value == allowed {
				return value, nil
			}
		}
		allowed := make([]string, len(p.Enum))
		for i, raw := range p.Enum {
			allowed[i] = string(raw)
		}
		return nil, fmt.Errorf("must be one of [%s]", strings.Join(allowed, ", "))
	}
	return value, nil
}

type numericBound struct {
	keyword   string
	limit     *json.Number
	direction int
	exclusive bool
}

func (p InputProperty) bounds() [4]numericBound {
	return [4]numericBound{
		{"minimum", p.Minimum, 1, false},
		{"maximum", p.Maximum, -1, false},
		{"exclusiveMinimum", p.ExclusiveMinimum, 1, true},
		{"exclusiveMaximum", p.ExclusiveMaximum, -1, true},
	}
}

func numericValue(value json.Number) *big.Rat {
	n, err := value.Float64()
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || !json.Valid([]byte(value)) {
		return nil
	}
	if n == 0 {
		mantissa := value.String()
		if i := strings.IndexAny(mantissa, "eE"); i >= 0 {
			mantissa = mantissa[:i]
		}
		if !strings.ContainsAny(mantissa, "123456789") {
			return new(big.Rat)
		}
		return nil
	}
	result, _ := new(big.Rat).SetString(value.String())
	return result
}

func (p InputProperty) enumValue(raw json.RawMessage) (any, error) {
	if !json.Valid(raw) {
		return nil, fmt.Errorf("invalid enum value")
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("invalid enum value: %w", err)
	}
	switch v := value.(type) {
	case string:
		if p.Type == "string" {
			return v, nil
		}
	case bool:
		if p.Type == "boolean" {
			return v, nil
		}
	case json.Number:
		if n := numericValue(v); n != nil && (p.Type == "number" || p.Type == "integer" && n.IsInt()) {
			return n, nil
		}
	}
	return nil, fmt.Errorf("enum value %s is not of type %s", raw, p.Type)
}
