package schema

import (
	"bytes"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"simone-cli/internal/api"
	schematypes "simone-cli/internal/schema"
)

func TestUISchemaByAction(t *testing.T) {
	catalog, err := api.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) ([]byte, error) {
		cmd := NewCommand(catalog)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		err := cmd.Execute()
		return out.Bytes(), err
	}
	var registry map[string]struct {
		Description string `json:"description"`
	}
	if err := json.Unmarshal(uiActionMetadata, &registry); err != nil {
		t.Fatal(err)
	}
	actions := make([]string, 0, len(registry))
	for name := range registry {
		actions = append(actions, name)
	}
	sort.Strings(actions)
	tests := []struct {
		args []string
		enum []string
	}{
		{[]string{"ui"}, actions},
		{[]string{"ui", "pageTestPlan"}, []string{"pageTestPlan"}},
		{[]string{"ui", "pageAsset"}, []string{"pageAsset"}},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			data, err := run(tt.args...)
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				Name        string `json:"name"`
				InputSchema struct {
					Required   []string `json:"required"`
					Properties struct {
						Action struct {
							Enum  []string `json:"enum"`
							Flag  string   `json:"flag"`
							OneOf []struct {
								Const       string `json:"const"`
								Description string `json:"description"`
							} `json:"oneOf"`
						} `json:"action"`
						Params map[string]json.RawMessage `json:"params"`
					} `json:"properties"`
				} `json:"inputSchema"`
				OutputSchema json.RawMessage `json:"outputSchema"`
			}
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if result.Name != "ui" || len(result.OutputSchema) == 0 || !reflect.DeepEqual(result.InputSchema.Required, []string{"action"}) {
				t.Fatalf("unexpected UI schema: %s", data)
			}
			props := result.InputSchema.Properties
			if props.Action.Flag != "--action" || !reflect.DeepEqual(props.Action.Enum, tt.enum) {
				t.Fatalf("unexpected action schema: %+v", props.Action)
			}
			if len(tt.args) == 1 {
				if len(props.Action.OneOf) != len(actions) {
					t.Fatalf("expected one documented choice per action: %+v", props.Action)
				}
				for i, choice := range props.Action.OneOf {
					if choice.Const != actions[i] || choice.Description == "" || choice.Description != registry[choice.Const].Description {
						t.Fatalf("unexpected action description: %+v", choice)
					}
				}
			}
			if string(props.Params["flag"]) != `"--params"` {
				t.Fatalf("unexpected params flag: %s", props.Params["flag"])
			}
			delete(props.Params, "flag")
			params, err := json.Marshal(props.Params)
			if err != nil {
				t.Fatal(err)
			}
			if err := schematypes.ValidateBody([]byte(`{}`), params); err != nil {
				t.Fatalf("empty params rejected: %v", err)
			}
			if err := schematypes.ValidateBody([]byte(`{"planId":"example"}`), params); (err != nil) != (len(tt.args) == 2) {
				t.Fatalf("unexpected params validation: %v", err)
			}
		})
	}
	if _, err := run("ui", "pageUnknown"); err == nil || !strings.Contains(err.Error(), `unknown UI action "pageUnknown"`) {
		t.Fatalf("unexpected error for an unknown action: %v", err)
	}
}

func TestVehicleEditActionSchema(t *testing.T) {
	catalog, err := api.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := uiActionSchema(catalog, []string{"vehicleEditReplaceSensor"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(envelope.InputSchema.Required, []string{"action", "params"}) {
		t.Fatalf("unexpected required fields: %v", envelope.InputSchema.Required)
	}
	params := envelope.InputSchema.Properties["params"].BodySchema
	if err := schematypes.ValidateBody([]byte(`{"vehicleId":"v1","sensorId":"sensor-1","presetId":"preset-1"}`), params); err != nil {
		t.Fatal(err)
	}
	if err := schematypes.ValidateBody([]byte(`{"vehicleId":"v1","presetId":"preset-1"}`), params); err == nil {
		t.Fatal("sensorId must be required")
	}
	if !strings.Contains(string(envelope.OutputSchema), `"results"`) {
		t.Fatal("UI response schema should expose the optional page results")
	}
}

func TestUIPageSchema(t *testing.T) {
	catalog, err := api.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (schematypes.Envelope, error) {
		cmd := NewCommand(catalog)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		cmd.SetArgs(append([]string{"ui", "page"}, args...))
		if err := cmd.Execute(); err != nil {
			return schematypes.Envelope{}, err
		}
		var envelope schematypes.Envelope
		err := json.Unmarshal(out.Bytes(), &envelope)
		return envelope, err
	}

	group, err := run()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"pageAlgorithm", "pageAsset", "pageCase", "pageMyCase", "pageTask", "pageTestPlan", "pageVehicle", "pageVehicleAsset"}
	action := group.InputSchema.Properties["action"]
	var got []string
	for _, raw := range action.Enum {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		got = append(got, value)
	}
	if group.Name != "ui page" || action.Flag != "--action" || !reflect.DeepEqual(got, want) ||
		!reflect.DeepEqual(group.InputSchema.Required, []string{"action"}) {
		t.Fatalf("unexpected page schema: %+v", group)
	}

	specific, err := run("pageTestPlan")
	if err != nil {
		t.Fatal(err)
	}
	if values := specific.InputSchema.Properties["action"].Enum; len(values) != 1 || string(values[0]) != `"pageTestPlan"` {
		t.Fatalf("unexpected specific page schema: %+v", specific)
	}
	if _, err := run("vehicleEditGetCamera"); err == nil || !strings.Contains(err.Error(), "unknown UI action") {
		t.Fatalf("expected the page schema to reject vehicle editor actions, got %v", err)
	}
}
