package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestVehicleEditCommands(t *testing.T) {
	const confirmation = `[{"type":"selection_required","vehicleId":"v1"}]`
	const firstStatePage = `{"type":"editor_state","vehicleId":"v1","installed":{"model":{"id":"car"},"sensors":[{"id":"sensor-1","presetId":"wide"}],"dynamics":{"type":"none"}},"available":{"models":[],"sensorPresets":[],"dynamicsPresets":[]},"pagination":{"offset":0,"nextOffset":1,"total":2}}`
	const secondEditorState = `{"type":"editor_state","vehicleId":"v1","installed":{"model":{"id":"bus"},"sensors":[{"id":"sensor-2"}],"dynamics":null},"available":{"models":[],"sensorPresets":[],"dynamicsPresets":[]},"pagination":{"offset":0,"nextOffset":1,"total":1}}`
	const continuedStatePage = `{"type":"editor_state","vehicleId":"v1","installed":{"model":{"id":"car"},"sensors":[],"dynamics":{"type":"none"}},"available":{"models":[],"sensorPresets":[{"id":"wide"}],"dynamicsPresets":[]},"pagination":{"offset":1,"nextOffset":2,"total":2}}`
	tests := []struct {
		command string
		flags   []string
		action  string
		params  string
		results string
		state   string
	}{
		{"set-camera", []string{"--view", "perspective", "--alpha-deg", "0", "--radius", "4"},
			"vehicleEditSetCamera", `{"vehicleId":"v1","view":"perspective","alphaDeg":0,"radius":4}`, `[]`, "camera_updated"},
		{"get-camera", nil, "vehicleEditGetCamera", `{"vehicleId":"v1"}`,
			`[{"type":"camera","vehicleId":"v1","view":"top","orthographicBounds":{"top":2,"bottom":-2,"left":-3,"right":3}},{"type":"camera","vehicleId":"v1","view":"perspective","radius":4}]`, "camera"},
		{"get-state", nil, "vehicleEditGetState", `{"vehicleId":"v1"}`,
			`[` + firstStatePage + `,` + secondEditorState + `]`, "editor_state"},
		{"get-state", []string{"--offset", "1"}, "vehicleEditGetState", `{"vehicleId":"v1","offset":1}`,
			`[` + continuedStatePage + `]`, "editor_state"},
		{"set-sensor", []string{"--preset-id", "wide"}, "vehicleEditSetSensor", `{"vehicleId":"v1","presetId":"wide"}`,
			`[{"type":"draft_updated","vehicleId":"v1","operation":"added","sensorId":"camera_1"}]`, "draft_updated"},
		{"set-sensor", []string{"--preset-id", "wide", "--sensor-id", "camera_2"}, "vehicleEditSetSensor",
			`{"vehicleId":"v1","presetId":"wide","sensorId":"camera_2"}`,
			`[{"type":"draft_updated","vehicleId":"v1","operation":"replaced","sensorId":"camera_2"}]`, "draft_updated"},
		{"set-sensor", []string{"--preset-id", "wide"}, "vehicleEditSetSensor", `{"vehicleId":"v1","presetId":"wide"}`,
			`[{"type":"sensor_instance_required","vehicleId":"v1","matches":2}]`, "sensor_instance_required"},
		{"set-sensor", []string{"--preset-id", "wide"}, "vehicleEditSetSensor", `{"vehicleId":"v1","presetId":"wide"}`,
			confirmation, "selection_required"},
		{"replace-sensor", []string{"--sensor-id", "camera_1", "--preset-id", "preset-1"},
			"vehicleEditReplaceSensor", `{"vehicleId":"v1","sensorId":"camera_1","presetId":"preset-1"}`, `[]`, "draft_updated"},
		{"replace-dynamics", []string{"--preset-id", "srvehicles"}, "vehicleEditReplaceDynamics",
			`{"vehicleId":"v1","presetId":"srvehicles"}`, `[]`, "draft_updated"},
		{"rename", []string{"--name", " Demo "}, "vehicleEditRename",
			`{"vehicleId":"v1","name":"Demo"}`, `[{"type":"renamed","vehicleId":"v1","name":"Demo","changed":true}]`, "renamed"},
		{"save", nil, "vehicleEditSave", `{"vehicleId":"v1"}`, `[{"type":"saved","vehicleId":"v1","changed":true}]`, "saved"},
		{"exit", nil, "vehicleEditExit", `{"vehicleId":"v1"}`, `[{"type":"exited","vehicleId":"v1"}]`, "exited"},
		{"exit", []string{"--discard"}, "vehicleEditExit", `{"vehicleId":"v1","discardChanges":true}`, `[{"type":"exited","vehicleId":"v1"}]`, "exited"},
	}

	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			var wantParams map[string]any
			var wantResults []map[string]any
			if err := json.Unmarshal([]byte(tt.params), &wantParams); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tt.results), &wantResults); err != nil {
				t.Fatal(err)
			}
			succeeded := max(1, len(wantResults))
			failed := 1
			if tt.command == "rename" || tt.command == "save" || tt.command == "exit" {
				failed = 0
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodPost || req.URL.Path != "/api-task/ui/actions" ||
					req.Header.Get("Authorization") != "test-session" || req.Header.Get("projectId") != "default" {
					t.Errorf("unexpected UI dispatch request: %s %s", req.Method, req.URL)
				}
				var request struct {
					Action string         `json:"action"`
					Params map[string]any `json:"params"`
				}
				if err := json.NewDecoder(req.Body).Decode(&request); err != nil ||
					request.Action != tt.action || !reflect.DeepEqual(request.Params, wantParams) {
					t.Errorf("unexpected dispatch request: %+v (%v)", request, err)
				}
				_, _ = fmt.Fprintf(w, `{"code":0,"data":{"status":"completed","requestId":"request-1","delivered":%d,"succeeded":%d,"failed":%d,"unconfirmed":0,"results":%s}}`,
					succeeded+failed, succeeded, failed, tt.results)
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
			args := append([]string{"ui", "vehicleedit", tt.command, "--vehicle-id", "v1", "--format", "json"}, tt.flags...)
			cmd, stdout, stderr := jsonTestCommand(t, "", args...)
			if err := cmd.Execute(); err != nil || stderr.Len() != 0 {
				t.Fatalf("vehicleedit failed: %v, stderr: %s", err, stderr)
			}
			assertJSONState(t, stdout.Bytes(), tt.state)
			var result struct {
				Data struct {
					VehicleID string           `json:"vehicleId"`
					Succeeded int              `json:"succeeded"`
					Failed    int              `json:"failed"`
					Results   []map[string]any `json:"results"`
				} `json:"data"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &result); err != nil || result.Data.VehicleID != "v1" ||
				result.Data.Succeeded != succeeded || result.Data.Failed != failed ||
				len(result.Data.Results) != len(wantResults) ||
				len(wantResults) != 0 && !reflect.DeepEqual(result.Data.Results, wantResults) {
				t.Fatalf("unexpected UI result: %s (%v)", stdout, err)
			}
		})
	}
}

func TestVehicleEditReportsChoicesWithoutClaimingExecution(t *testing.T) {
	tests := []struct {
		command string
		flags   []string
		reason  string
		options string
	}{
		{"exit", nil, "unsaved_changes", `,"options":["save","discard"]`},
		{"exit", nil, "unsaved_changes", `,"options":["discard"]`},
		{"save", nil, "save_conflict", ""},
		{"save", nil, "save_as_required", ""},
		{"rename", []string{"--name", "Taken"}, "duplicate_name", ""},
	}
	for _, tt := range tests {
		t.Run(tt.command+"/"+tt.reason, func(t *testing.T) {
			selection := fmt.Sprintf(`{"type":"selection_required","vehicleId":"v1","reason":%q%s}`, tt.reason, tt.options)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = fmt.Fprintf(w, `{"code":0,"data":{"status":"selection-required","requestId":"r","delivered":1,"succeeded":0,"failed":0,"unconfirmed":0,"selection":%s}}`, selection)
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
			args := append([]string{"ui", "vehicleedit", tt.command, "--vehicle-id", "v1", "--format=json"}, tt.flags...)
			cmd, stdout, stderr := jsonTestCommand(t, "", args...)
			if err := cmd.Execute(); err != nil || stderr.Len() != 0 {
				t.Fatalf("expected a decision, got %v and %s", err, stderr)
			}
			assertJSONState(t, stdout.Bytes(), "selection_required")
			var result struct {
				Data struct {
					Succeeded int             `json:"succeeded"`
					Selection json.RawMessage `json:"selection"`
					Prompt    string          `json:"prompt"`
				} `json:"data"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &result); err != nil || result.Data.Succeeded != 0 ||
				string(result.Data.Selection) != selection || result.Data.Prompt == "" {
				t.Fatalf("unexpected editor decision: %s (%v)", stdout, err)
			}
		})
	}
}

func TestVehicleEditRejectsUnconfirmedOrAmbiguousWrites(t *testing.T) {
	tests := []struct {
		name        string
		response    string
		wantType    string
		wantSubtype string
	}{
		{"no matching editor", `{"status":"no-editor-target","requestId":"r","delivered":0,"succeeded":0,"failed":0,"unconfirmed":0}`, "ui", "no_editor_target"},
		{"multiple editors", `{"status":"multiple-editor-targets","requestId":"r","delivered":0,"succeeded":0,"failed":0,"unconfirmed":0}`, "ui", "multiple_editor_pages"},
		{"unconfirmed editor", `{"status":"editor-target-unconfirmed","requestId":"r","delivered":0,"succeeded":0,"failed":0,"unconfirmed":0}`, "ui", "editor_target_unconfirmed"},
		{"write timed out", `{"status":"completed","requestId":"r","delivered":1,"succeeded":0,"failed":0,"unconfirmed":1}`, "ui", "action_unconfirmed"},
		{"old confirmation", `{"status":"completed","requestId":"r","delivered":1,"succeeded":1,"failed":0,"unconfirmed":0,"results":[{"type":"selection_required","vehicleId":"v1"}]}`, "api", "invalid_ui_response"},
		{"broadcast write", `{"status":"completed","requestId":"r","delivered":2,"succeeded":1,"failed":1,"unconfirmed":0,"results":[{"type":"exited","vehicleId":"v1"}]}`, "api", "invalid_ui_response"},
		{"wrong vehicle", `{"status":"completed","requestId":"r","delivered":1,"succeeded":1,"failed":0,"unconfirmed":0,"results":[{"type":"exited","vehicleId":"v2"}]}`, "api", "invalid_ui_response"},
		{"invalid options", `{"status":"selection-required","requestId":"r","delivered":1,"succeeded":0,"failed":0,"unconfirmed":0,"selection":{"type":"selection_required","vehicleId":"v1","reason":"unsaved_changes","options":["overwrite"]}}`, "api", "invalid_ui_response"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = fmt.Fprintf(w, `{"code":0,"data":%s}`, tt.response)
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
			cmd, stdout, stderr := jsonTestCommand(t, "", "ui", "vehicleedit", "exit", "--vehicle-id", "v1", "--format=json")
			if err := cmd.Execute(); err == nil || stdout.Len() != 0 {
				t.Fatalf("expected a rejected write, got %v and %q", err, stdout)
			}
			assertJSONError(t, stderr.String(), tt.wantType, tt.wantSubtype)
		})
	}
}

func TestVehicleEditValidatesBeforeDispatch(t *testing.T) {
	useJSONTestHome(t)
	tests := [][]string{
		{"open"},
		{"open", "--vehicle-id", "invalid/id"},
		{"get-state", "--vehicle-id", "v1", "--offset", "-1"},
		{"get-state", "--vehicle-id", "v1", "--offset", "9007199254740992"},
		{"set-camera", "--vehicle-id", "v1"},
		{"set-camera", "--vehicle-id", "v1", "--view", "top", "--radius", "4"},
		{"set-camera", "--vehicle-id", "v1", "--radius", "0"},
		{"set-camera", "--vehicle-id", "v1", "--beta-deg", "181"},
		{"rename", "--vehicle-id", "v1", "--name", "  "},
		{"replace-sensor", "--vehicle-id", "v1", "--preset-id", "preset"},
	}
	for _, args := range tests {
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			full := append(append([]string{"ui", "vehicleedit"}, args...), "--format=json")
			cmd, stdout, stderr := jsonTestCommand(t, "", full...)
			if err := cmd.Execute(); err == nil || stdout.Len() != 0 {
				t.Fatalf("expected validation failure, got %v and %q", err, stdout)
			}
			assertJSONError(t, stderr.String(), "validation", "invalid_argument")
		})
	}
}

func TestVehicleEditReportsDispatchFailures(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		response    string
		wantType    string
		wantSubtype string
	}{
		{"offline", 200, `{"status":"no-online-page","requestId":"r","delivered":0,"succeeded":0,"failed":0,"unconfirmed":0}`, "ui", "no_online_page"},
		{"unhandled", 200, `{"status":"completed","requestId":"r","delivered":1,"succeeded":0,"failed":1,"unconfirmed":0}`, "ui", "action_not_handled"},
		{"unconfirmed", 200, `{"status":"completed","requestId":"r","delivered":1,"succeeded":0,"failed":0,"unconfirmed":1}`, "ui", "action_unconfirmed"},
		{"missing page data", 200, `{"status":"completed","requestId":"r","delivered":1,"succeeded":1,"failed":0,"unconfirmed":0}`, "api", "invalid_ui_response"},
		{"wrong vehicle", 200, `{"status":"completed","requestId":"r","delivered":1,"succeeded":1,"failed":0,"unconfirmed":0,"results":[{"type":"camera","vehicleId":"v2"}]}`, "api", "invalid_ui_response"},
		{"already in progress", 409, `null`, "ui", "action_in_progress"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = fmt.Fprintf(w, `{"code":0,"data":%s}`, tt.response)
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
			cmd, stdout, stderr := jsonTestCommand(t, "", "ui", "vehicleedit", "get-camera", "--vehicle-id", "v1", "--format=json")
			if err := cmd.Execute(); err == nil || stdout.Len() != 0 {
				t.Fatalf("expected command failure, got %v and %q", err, stdout)
			}
			assertJSONError(t, stderr.String(), tt.wantType, tt.wantSubtype)
		})
	}
}

func TestVehicleEditSubcommandsPreserveLegacyUI(t *testing.T) {
	const body = `{"code":0,"data":{"status":"completed","requestId":"r","delivered":1,"succeeded":1,"failed":0,"unconfirmed":0}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var request map[string]any
		if err := json.NewDecoder(req.Body).Decode(&request); err != nil ||
			!reflect.DeepEqual(request, map[string]any{"action": "pageVehicle"}) {
			t.Errorf("unexpected legacy request: %v (%v)", request, err)
		}
		_, _ = fmt.Fprint(w, body)
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	cmd, stdout, stderr := jsonTestCommand(t, "", "ui", "--action", "pageVehicle")
	if err := cmd.Execute(); err != nil || stdout.String() != body+"\n" || stderr.Len() != 0 {
		t.Fatalf("legacy ui changed: %v, stdout: %q, stderr: %q", err, stdout, stderr)
	}
}

func TestVehicleEditGetStateRejectsIncompletePageResults(t *testing.T) {
	const emptyState = `{"type":"editor_state","vehicleId":"v1","installed":{"model":{"id":"car"},"sensors":[],"dynamics":null},"available":{"models":[],"sensorPresets":[],"dynamicsPresets":[]},"pagination":{"offset":0,"nextOffset":0,"total":0}}`
	tests := []struct {
		name        string
		succeeded   int
		results     string
		wantMessage string
	}{
		{"missing page acknowledgement", 2, `[` + emptyState + `]`, "missing page results"},
		{"missing snapshot", 1, `[{"type":"editor_state","vehicleId":"v1"}]`, "unexpected page result"},
		{"oversized row", 1, `[{"type":"editor_state_too_large","vehicleId":"v1"}]`, "too large for the UI acknowledgement"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = fmt.Fprintf(w, `{"code":0,"data":{"status":"completed","requestId":"r","delivered":%d,"succeeded":%d,"failed":0,"unconfirmed":0,"results":%s}}`,
					tt.succeeded, tt.succeeded, tt.results)
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
			cmd, stdout, stderr := jsonTestCommand(t, "", "ui", "vehicleedit", "get-state", "--vehicle-id", "v1", "--format=json")
			if err := cmd.Execute(); err == nil || stdout.Len() != 0 || !strings.Contains(err.Error(), tt.wantMessage) {
				t.Fatalf("expected state validation failure, got %v and %q", err, stdout)
			}
			assertJSONError(t, stderr.String(), "api", "invalid_ui_response")
		})
	}
}

func TestVehicleEditCaptureViewportSavesRawPNG(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMP", temp)
	t.Setenv("TEMP", temp)
	t.Setenv("TMPDIR", temp)

	var imageBytes bytes.Buffer
	frame := image.NewRGBA(image.Rect(0, 0, 2, 3))
	frame.SetRGBA(0, 0, color.RGBA{R: 80, A: 255})
	if err := png.Encode(&imageBytes, frame); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body map[string]any
		err := json.NewDecoder(req.Body).Decode(&body)
		if req.Method != http.MethodPost || req.URL.Path != "/api-task/ui/actions" ||
			req.Header.Get("Authorization") != "test-session" || req.Header.Get("projectId") != "default" ||
			req.Header.Get("Accept") != "image/png" || err != nil ||
			!reflect.DeepEqual(body, map[string]any{"action": "vehicleEditCaptureViewport", "params": map[string]any{"vehicleId": "v1"}}) {
			t.Errorf("unexpected viewport request: %s %s %v (%v)", req.Method, req.URL, body, err)
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("X-Simone-Ui-Result", `{"status":"completed","requestId":"capture-1","delivered":2,"succeeded":1,"failed":1,"unconfirmed":0}`)
		_, _ = w.Write(imageBytes.Bytes())
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
	cmd, stdout, stderr := jsonTestCommand(t, "", "ui", "vehicleedit", "capture-viewport", "--vehicle-id", "v1", "--format=json")
	if err := cmd.Execute(); err != nil || stderr.Len() != 0 {
		t.Fatalf("capture failed: %v, stderr: %s", err, stderr)
	}
	assertJSONState(t, stdout.Bytes(), "viewport_capture")
	var output struct {
		Data struct {
			Delivered int `json:"delivered"`
			Failed    int `json:"failed"`
			Results   []struct {
				Path   string `json:"path"`
				Width  int    `json:"width"`
				Height int    `json:"height"`
			} `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &output); err != nil || len(output.Data.Results) != 1 ||
		output.Data.Delivered != 2 || output.Data.Failed != 1 {
		t.Fatalf("unexpected capture result: %s (%v)", stdout, err)
	}
	result := output.Data.Results[0]
	if !filepath.IsAbs(result.Path) || filepath.Ext(result.Path) != ".png" || result.Width != 2 || result.Height != 3 {
		t.Fatalf("unexpected screenshot result: %+v", result)
	}
	data, err := os.ReadFile(result.Path)
	if err != nil || !bytes.Equal(data, imageBytes.Bytes()) {
		t.Fatalf("saved screenshot differs from the original PNG: %v", err)
	}
}

func TestVehicleEditCaptureViewportRequiresOneImage(t *testing.T) {
	tests := []struct {
		name        string
		summary     string
		category    string
		subtype     string
		wantMessage string
	}{
		{
			"multiple matching pages",
			`{"status":"completed","requestId":"r","delivered":2,"succeeded":2,"failed":0,"unconfirmed":0}`,
			"ui", "multiple_viewport_pages", "Keep only the intended vehicle editor open",
		},
		{
			"no online page",
			`{"status":"no-online-page","requestId":"r","delivered":0,"succeeded":0,"failed":0,"unconfirmed":0}`,
			"ui", "no_online_page", "No online SimOne page",
		},
		{
			"unconfirmed capture",
			`{"status":"completed","requestId":"r","delivered":1,"succeeded":0,"failed":0,"unconfirmed":1}`,
			"ui", "action_unconfirmed", "No page acknowledged execution",
		},
		{
			"success without PNG",
			`{"status":"completed","requestId":"r","delivered":1,"succeeded":1,"failed":0,"unconfirmed":0}`,
			"api", "invalid_ui_response", "inconsistent viewport results",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("X-Simone-Ui-Result", tt.summary)
				w.WriteHeader(http.StatusUnprocessableEntity)
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
			cmd, stdout, stderr := jsonTestCommand(t, "", "ui", "vehicleedit", "capture-viewport", "--vehicle-id", "v1", "--format=json")
			if err := cmd.Execute(); err == nil || stdout.Len() != 0 || !strings.Contains(err.Error(), tt.wantMessage) {
				t.Fatalf("expected a viewport error, got %v and %q", err, stdout)
			}
			assertJSONError(t, stderr.String(), tt.category, tt.subtype)
		})
	}
}

func TestVehicleEditCaptureViewportRejectsJSONOnlyGateways(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":0,"data":{"status":"completed"}}`)
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
	cmd, stdout, stderr := jsonTestCommand(t, "", "ui", "vehicleedit", "capture-viewport", "--vehicle-id", "v1", "--format=json")
	if err := cmd.Execute(); err == nil || stdout.Len() != 0 {
		t.Fatalf("expected a binary-response error, got %v and %q", err, stdout)
	}
	assertJSONError(t, stderr.String(), "api", "invalid_ui_response")
}
