package api

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	"simone-cli/internal/schema"
)

//go:embed public/*.json internal/*.json openapi/*.json
var definitions embed.FS

type Property = schema.InputProperty
type InputSchema = schema.InputDefinition

type Definition struct {
	Name         string          `json:"-"`
	Controller   string          `json:"-"`
	Subgroup     string          `json:"-"`
	Command      string          `json:"command"`
	Standalone   bool            `json:"standalone,omitempty"`
	Internal     bool            `json:"-"`
	Description  string          `json:"description"`
	Method       string          `json:"method"`
	Path         string          `json:"path"`
	RequiresAuth *bool           `json:"requiresAuth"`
	InputSchema  InputSchema     `json:"inputSchema"`
	OutputSchema json.RawMessage `json:"outputSchema"`
	OpenAPI      *OpenAPIRef     `json:"openapi,omitempty"`
	BodyRequired bool            `json:"-"`
	responseKind responseKind
	fixedQuery   map[string]string
	defaultQuery map[string]string
}

type Catalog struct {
	definitions  []Definition
	byName       map[string]Definition
	publicGroups []Group
}

type Group struct {
	Name             string
	Description      string
	OmitFromOverview bool
	Methods          []Definition
	Groups           []Group
}

type groupFile struct {
	Controller       string       `json:"controller"`
	Description      string       `json:"description"`
	OmitFromOverview bool         `json:"omitFromOverview"`
	Methods          []Definition `json:"methods"`
	Groups           []struct {
		Name        string       `json:"name"`
		Description string       `json:"description"`
		Methods     []Definition `json:"methods"`
	} `json:"groups"`
}

var commandName = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
var flagName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
var headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

func LoadCatalog() (*Catalog, error) {
	catalog := &Catalog{byName: make(map[string]Definition)}
	documents := make(map[string]*openAPIDocument)
	for _, directory := range []string{"public", "internal"} {
		files, err := fs.Glob(definitions, directory+"/*.json")
		if err != nil {
			return nil, fmt.Errorf("list %s API definitions: %w", directory, err)
		}
		for _, file := range files {
			data, err := definitions.ReadFile(file)
			if err != nil {
				return nil, fmt.Errorf("read API definition %s: %w", file, err)
			}
			var group groupFile
			decoder := json.NewDecoder(bytes.NewReader(data))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&group); err != nil {
				return nil, fmt.Errorf("parse API definition %s: %w", file, err)
			}
			var extra json.RawMessage
			if err := decoder.Decode(&extra); err != io.EOF {
				return nil, fmt.Errorf("parse API definition %s: expected one JSON object", file)
			}
			if path.Base(file) != group.Controller+".json" {
				return nil, fmt.Errorf("%s: controller must match the filename", file)
			}
			if err := catalog.addGroup(group, directory == "internal", documents); err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
		}
	}
	if len(catalog.definitions) == 0 {
		return nil, fmt.Errorf("no API definitions found")
	}
	sort.Slice(catalog.definitions, func(i, j int) bool {
		return catalog.definitions[i].Name < catalog.definitions[j].Name
	})
	return catalog, nil
}

func (c *Catalog) addGroup(raw groupFile, internal bool, documents map[string]*openAPIDocument) error {
	if !validGroupName(raw.Controller) || len(raw.Methods)+len(raw.Groups) == 0 {
		return fmt.Errorf("invalid or empty controller %q", raw.Controller)
	}
	if internal && (len(raw.Groups) != 0 || raw.OmitFromOverview) {
		return fmt.Errorf("internal controllers cannot declare public group metadata")
	}
	group := Group{Name: raw.Controller, Description: strings.TrimSpace(raw.Description), OmitFromOverview: raw.OmitFromOverview}
	children := make(map[string]bool)
	for _, method := range raw.Methods {
		if method.Standalone && (internal || method.Command != raw.Controller || len(raw.Methods) != 1 || len(raw.Groups) != 0) {
			return fmt.Errorf("standalone command must be the only public command and match its controller")
		}
		children[method.Command] = true
	}
	for _, child := range raw.Groups {
		description := strings.TrimSpace(child.Description)
		if !validGroupName(child.Name) || description == "" || len(child.Methods) == 0 || children[child.Name] {
			return fmt.Errorf("invalid, empty, or conflicting subgroup %q", child.Name)
		}
		children[child.Name] = true
		methods, err := c.addMethods(raw.Controller, child.Name, false, child.Methods, documents)
		if err != nil {
			return err
		}
		group.Groups = append(group.Groups, Group{Name: child.Name, Description: description, Methods: methods})
	}
	methods, err := c.addMethods(raw.Controller, "", internal, raw.Methods, documents)
	if err != nil {
		return err
	}
	group.Methods = methods
	if !internal {
		c.publicGroups = append(c.publicGroups, group)
	}
	return nil
}

func (c *Catalog) addMethods(controller, subgroup string, internal bool, methods []Definition, documents map[string]*openAPIDocument) ([]Definition, error) {
	resolved := make([]Definition, 0, len(methods))
	for _, definition := range methods {
		definition.Controller = controller
		definition.Subgroup = subgroup
		definition.Name = definition.commandName()
		definition.Internal = internal
		if definition.OpenAPI != nil {
			if err := resolveOpenAPI(&definition, documents); err != nil {
				return nil, fmt.Errorf("resolve API %q: %w", definition.Name, err)
			}
		}
		if err := validateDefinition(definition); err != nil {
			return nil, fmt.Errorf("invalid API %q: %w", definition.Name, err)
		}
		if _, exists := c.byName[definition.Name]; exists {
			return nil, fmt.Errorf("duplicate API name %q", definition.Name)
		}
		c.byName[definition.Name] = definition
		c.definitions = append(c.definitions, definition)
		resolved = append(resolved, definition)
	}
	sort.Slice(resolved, func(i, j int) bool { return resolved[i].Name < resolved[j].Name })
	return resolved, nil
}

func validGroupName(name string) bool {
	return commandName.MatchString(name) && name != "help" && name != "completion"
}

func (d Definition) commandName() string {
	if d.Standalone {
		return d.Command
	}
	if d.Subgroup != "" {
		return d.Controller + "." + d.Subgroup + "." + d.Command
	}
	return d.Controller + "." + d.Command
}

func (c *Catalog) List() []Definition {
	return append([]Definition(nil), c.definitions...)
}

func (c *Catalog) PublicList() []Definition {
	definitions := make([]Definition, 0)
	for _, definition := range c.definitions {
		if !definition.Internal {
			definitions = append(definitions, definition)
		}
	}
	return definitions
}

func (c *Catalog) PublicGroups() []Group {
	return c.publicGroups
}

func (c *Catalog) Get(name string) (Definition, bool) {
	definition, ok := c.byName[name]
	return definition, ok
}

func validateDefinition(d Definition) error {
	if !validGroupName(d.Controller) || (d.Subgroup != "" && !validGroupName(d.Subgroup)) ||
		!commandName.MatchString(d.Command) || d.Command == "help" || d.Name != d.commandName() {
		return fmt.Errorf("name must match controller[.subgroup].command and use lowercase command names")
	}
	if d.Standalone && (d.Internal || d.Subgroup != "" || d.Controller != d.Command) {
		return fmt.Errorf("standalone command must be a top-level public command")
	}
	switch d.Method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return fmt.Errorf("unsupported HTTP method %q", d.Method)
	}
	parsed, err := url.Parse(d.Path)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.RawQuery != "" ||
		parsed.Fragment != "" || !strings.HasPrefix(d.Path, "/") ||
		strings.HasPrefix(d.Path, "//") || strings.ContainsAny(d.Path, `%\`) || path.Clean(d.Path) != d.Path {
		return fmt.Errorf("path must be a clean absolute API path")
	}
	if d.RequiresAuth == nil {
		return fmt.Errorf("requiresAuth must be explicitly set to true or false")
	}
	if d.InputSchema.Type != "object" || d.InputSchema.AdditionalProperties ||
		len(d.OutputSchema) == 0 || !json.Valid(d.OutputSchema) {
		return fmt.Errorf("inputSchema must be an object with additionalProperties false and outputSchema must be JSON")
	}
	flags := make(map[string]bool)
	pathParams := make(map[string]bool)
	mappings := make(map[string]bool)
	hasBodyFields, hasJSONBody := false, false
	for name, property := range d.InputSchema.Properties {
		if name == "" || !flagName.MatchString(property.Flag) || property.Flag == "help" || flags[property.Flag] {
			return fmt.Errorf("invalid or duplicate flag for input %q", name)
		}
		flags[property.Flag] = true
		if err := property.ValidateConstraints(); err != nil {
			return fmt.Errorf("invalid schema for input %q: %w", name, err)
		}
		if property.Name == "" {
			return fmt.Errorf("invalid mapping for input %q", name)
		}
		switch property.Location {
		case "header":
			if !headerName.MatchString(property.Name) || strings.EqualFold(property.Name, "Authorization") || strings.EqualFold(property.Name, "projectId") || strings.EqualFold(property.Name, "Host") ||
				strings.EqualFold(property.Name, "Content-Type") {
				return fmt.Errorf("reserved header for input %q", name)
			}
		case "local", "query", "body", "body-json":
			if (property.Location == "body" || property.Location == "body-json") && d.Method == http.MethodGet {
				return fmt.Errorf("GET cannot declare body input %q", name)
			}
			hasBodyFields = hasBodyFields || property.Location == "body"
			hasJSONBody = hasJSONBody || property.Location == "body-json"
		case "path":
			if pathParams[property.Name] {
				return fmt.Errorf("duplicate path mapping %q", property.Name)
			}
			if hasBodyFields && hasJSONBody {
				return fmt.Errorf("cannot combine JSON request body with individual body inputs")
			}
			pathParams[property.Name] = true
		default:
			return fmt.Errorf("unsupported location for input %q", name)
		}
		mappedName := property.Name
		if property.Location == "header" {
			mappedName = strings.ToLower(mappedName)
		}
		key := property.Location + ":" + mappedName
		if mappings[key] {
			return fmt.Errorf("duplicate mapping for input %q", name)
		}
		mappings[key] = true
	}
	required := make(map[string]bool)
	for _, name := range d.InputSchema.Required {
		if _, ok := d.InputSchema.Properties[name]; !ok || required[name] {
			return fmt.Errorf("unknown or duplicate required input %q", name)
		}
		required[name] = true
	}
	for _, segment := range strings.Split(d.Path, "/") {
		if strings.ContainsAny(segment, "{}") {
			if !strings.HasPrefix(segment, "{") || !strings.HasSuffix(segment, "}") ||
				!pathParams[strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}")] {
				return fmt.Errorf("invalid path parameter %q", segment)
			}
			delete(pathParams, strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}"))
		}
	}
	if len(pathParams) != 0 {
		return fmt.Errorf("path mapping has no matching path parameter")
	}
	for name, property := range d.InputSchema.Properties {
		if property.Location == "path" && !required[name] {
			return fmt.Errorf("path input %q must be required", name)
		}
	}
	return nil
}
