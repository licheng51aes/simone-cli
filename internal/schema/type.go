package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type InputDefinition struct {
	Type                 string                   `json:"type"`
	Properties           map[string]InputProperty `json:"properties"`
	Required             []string                 `json:"required"`
	AdditionalProperties bool                     `json:"additionalProperties"`
}

type InputProperty struct {
	Type        string          `json:"type"`
	Description string          `json:"description,omitempty"`
	Format      string          `json:"format,omitempty"`
	Example     json.RawMessage `json:"example,omitempty"`
	Items       *Node           `json:"items,omitempty"`
	Location    string          `json:"x-location"`
	Name        string          `json:"x-name"`
	Flag        string          `json:"x-flag"`
	BodySchema  json.RawMessage `json:"-"`
	ScalarConstraints
}

type ScalarConstraints struct {
	MinLength        *int              `json:"minLength,omitempty"`
	MaxLength        *int              `json:"maxLength,omitempty"`
	Pattern          *string           `json:"pattern,omitempty"`
	Enum             []json.RawMessage `json:"enum,omitempty"`
	Minimum          *json.Number      `json:"minimum,omitempty"`
	Maximum          *json.Number      `json:"maximum,omitempty"`
	ExclusiveMinimum *json.Number      `json:"exclusiveMinimum,omitempty"`
	ExclusiveMaximum *json.Number      `json:"exclusiveMaximum,omitempty"`
	Default          json.RawMessage   `json:"default,omitempty"`
}

type Envelope struct {
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	InputSchema  InputSchema     `json:"inputSchema"`
	OutputSchema json.RawMessage `json:"outputSchema"`
	Meta         Meta            `json:"_meta"`
}

type InputSchema struct {
	Type                 string              `json:"type"`
	Required             []string            `json:"required"`
	Properties           map[string]Property `json:"properties"`
	AdditionalProperties bool                `json:"additionalProperties"`
}

type Property struct {
	Type        string          `json:"type"`
	Description string          `json:"description,omitempty"`
	Format      string          `json:"format,omitempty"`
	Example     json.RawMessage `json:"example,omitempty"`
	Items       *Node           `json:"items,omitempty"`
	Flag        string          `json:"flag"`
	BodySchema  json.RawMessage `json:"-"`
	OneOf       []EnumOption    `json:"oneOf,omitempty"`
	ScalarConstraints
}

type EnumOption struct {
	Const       json.RawMessage `json:"const"`
	Description string          `json:"description"`
}

func (p Property) MarshalJSON() ([]byte, error) {
	type property Property
	if len(p.BodySchema) == 0 {
		return json.Marshal(property(p))
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(p.BodySchema, &object); err != nil {
		return nil, fmt.Errorf("decode request body schema: %w", err)
	}
	if object == nil {
		return nil, fmt.Errorf("request body schema must be an object")
	}
	if _, exists := object["flag"]; exists {
		return nil, fmt.Errorf("request body schema contains reserved flag field")
	}
	flag, err := json.Marshal(p.Flag)
	if err != nil {
		return nil, err
	}
	object["flag"] = flag
	return json.Marshal(object)
}

type Meta struct {
	EnvelopeVersion string `json:"envelope_version"`
}

type Types []string

func (t *Types) UnmarshalJSON(data []byte) error {
	var single string
	if len(data) > 0 && data[0] == '"' {
		if err := json.Unmarshal(data, &single); err != nil {
			return err
		}
		*t = Types{single}
		return nil
	}
	var multiple []string
	if len(data) == 0 || data[0] != '[' {
		return fmt.Errorf("schema type must be a string or an array of strings")
	}
	if err := json.Unmarshal(data, &multiple); err != nil {
		return err
	}
	*t = multiple
	return nil
}

func (t Types) MarshalJSON() ([]byte, error) {
	if len(t) == 1 {
		return json.Marshal(t[0])
	}
	return json.Marshal([]string(t))
}

type Node struct {
	Type                 Types             `json:"type,omitempty"`
	Title                string            `json:"title,omitempty"`
	Description          string            `json:"description,omitempty"`
	Format               string            `json:"format,omitempty"`
	Default              json.RawMessage   `json:"default,omitempty"`
	Example              json.RawMessage   `json:"example,omitempty"`
	Minimum              *json.Number      `json:"minimum,omitempty"`
	Maximum              *json.Number      `json:"maximum,omitempty"`
	ExclusiveMinimum     *json.Number      `json:"exclusiveMinimum,omitempty"`
	MinLength            *int              `json:"minLength,omitempty"`
	MaxLength            *int              `json:"maxLength,omitempty"`
	Pattern              *string           `json:"pattern,omitempty"`
	MinItems             *int              `json:"minItems,omitempty"`
	MaxItems             *int              `json:"maxItems,omitempty"`
	Properties           map[string]Node   `json:"properties,omitempty"`
	Required             []string          `json:"required,omitempty"`
	Items                *Node             `json:"items,omitempty"`
	AllOf                []Node            `json:"allOf,omitempty"`
	AnyOf                []Node            `json:"anyOf,omitempty"`
	OneOf                []Node            `json:"oneOf,omitempty"`
	Not                  *Node             `json:"not,omitempty"`
	AdditionalProperties json.RawMessage   `json:"additionalProperties,omitempty"`
	Enum                 []json.RawMessage `json:"enum,omitempty"`
}

func (n *Node) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return fmt.Errorf("schema must be an object")
	}
	for name, value := range fields {
		if name != "default" && name != "example" && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("%s must not be null", name)
		}
	}
	type node Node
	var decoded node
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	*n = Node(decoded)
	return nil
}
