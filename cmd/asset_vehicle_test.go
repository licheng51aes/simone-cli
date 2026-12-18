package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAssetVehicleListRequestsManagementSummary(t *testing.T) {
	for _, tt := range []struct {
		name        string
		config      string
		flags       []string
		query       url.Values
		language    string
		hasDefaults bool
	}{
		{
			name:        "current client with default pagination",
			config:      `{"code":0,"data":{"clientId":"local-task"}}`,
			query:       url.Values{"page": {"1"}, "pageSize": {"50"}, "view": {"summary"}, "clientId": {"local-task"}},
			hasDefaults: true,
		},
		{
			name:        "unconfigured client does not use a cloud fallback",
			config:      `{"code":0,"data":{}}`,
			query:       url.Values{"page": {"1"}, "pageSize": {"50"}, "view": {"summary"}},
			hasDefaults: true,
		},
		{
			name: "explicit client and page filters",
			flags: []string{
				"--clientId", "custom-client", "--page", "2", "--pageSize", "1",
				"--search", "ego & car", "--classIds", "class-a,class-b",
				"--dynamicsTypes", "physical,simple", "--language", "en",
			},
			query: url.Values{
				"clientId": {"custom-client"}, "page": {"2"}, "pageSize": {"1"}, "view": {"summary"},
				"search": {"ego & car"}, "classIds": {"class-a,class-b"}, "dynamicsTypes": {"physical,simple"},
			},
			language: "en",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response := fmt.Sprintf(`{"code":0,"data":{"list":{"byId":{"v1":{"id":"v1","name":"Ego","classId":"class-a"}},"allIds":["v1"]},"page":%s,"total":3}}`, tt.query.Get("page"))
			want := fmt.Sprintf(`{"code":0,"data":{"page":%s,"total":3,"vehicles":[{"id":"v1","name":"Ego","classId":"class-a","modelName":"City SUV","builtIn":false}]}}`+"\n", tt.query.Get("page"))
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodGet || req.Header.Get("Authorization") != "test-session" || req.Header.Get("projectId") != "default" {
					t.Errorf("unexpected authenticated request: %s %s", req.Method, req.URL)
				}
				switch req.URL.Path {
				case "/api-task/configs":
					if tt.config == "" {
						t.Error("an explicitly supplied client ID should not fetch TaskServer config")
					}
					_, _ = fmt.Fprint(w, tt.config)
				case "/api-asset/vehicles":
					if got := req.URL.Query(); !reflect.DeepEqual(got, tt.query) {
						t.Errorf("list query = %v; want %v", got, tt.query)
					}
					if got := req.Header.Get("language"); got != tt.language {
						t.Errorf("language header = %q; want %q", got, tt.language)
					}
					_, _ = fmt.Fprint(w, response)
				case "/api-asset/assets":
					if got := req.URL.Query(); !reflect.DeepEqual(got, url.Values{"schema": {"vehicleModel"}}) {
						t.Errorf("model query = %v; want vehicleModel only", got)
					}
					if got := req.Header.Get("language"); got != tt.language {
						t.Errorf("model language header = %q; want %q", got, tt.language)
					}
					_, _ = fmt.Fprint(w, `{"code":0,"data":{"vehicleModel":[{"id":"class-a","name":"City SUV"}]}}`)
				default:
					t.Errorf("unexpected request path %q", req.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

			args := append([]string{"asset", "vehicle", "list"}, tt.flags...)
			cmd, stdout, stderr := jsonTestCommand(t, "", args...)
			if err := cmd.Execute(); err != nil || stdout.String() != want {
				t.Fatalf("list result = %v, stdout %q, stderr %q; want %q", err, stdout, stderr, want)
			}
			if tt.hasDefaults && !strings.Contains(stderr.String(), "Using default pagination") || !tt.hasDefaults && stderr.Len() != 0 {
				t.Fatalf("unexpected pagination warning: %q", stderr)
			}
		})
	}
}

func TestAssetVehicleListProjectsManagementRows(t *testing.T) {
	const populated = `{"code":0,"data":{"page":2,"total":8,"list":{
		"byId":{
			"v1":{"id":"v1","name":"Imported car","classId":"missing-model","userId":"user-1","createUsername":"Tester"},
			"v2":{"id":"v2","name":"Default bus","classId":"bus-model","builtIn":true,"calibrationState":"refresh",
				"createTime":1700000000000,"updateTime":1700000001000,"sensors":[{"id":"sensor-1"}],
				"driver":"ai","presets":[{"name":"Preset"}],
				"dynamics":{"id":"engine-1","name":"Bus dynamics","type":"srvehicle-bus","available":"client","params":{"mass":1}}}
		},
		"allIds":["v2","v1"]
	}}}`
	const projected = `{"code":0,"data":{"page":2,"total":8,"vehicles":[
		{"id":"v2","name":"Default bus","classId":"bus-model","modelName":"City Bus","builtIn":true,
		 "calibrationState":"refresh","createTime":1700000000000,"updateTime":1700000001000,
		 "dynamics":{"id":"engine-1","name":"Bus dynamics","type":"srvehicle-bus","available":"client"}},
		{"id":"v1","name":"Imported car","classId":"missing-model","builtIn":false,"userId":"user-1","createUsername":"Tester"}
	]}}`
	const models = `{"code":0,"data":{"vehicleModel":[{"id":"bus-model","name":"City Bus","parts":["model.glb"]}]}}`

	for _, tt := range []struct {
		name, response, models, output, wantErr string
		modelStatus                             int
	}{
		{"ordered rows", populated, models, projected, "", http.StatusOK},
		{"empty page", `{"code":0,"data":{"page":2,"total":0,"list":{"byId":{},"allIds":[]}}}`, "",
			`{"code":0,"data":{"page":2,"total":0,"vehicles":[]}}`, "", 0},
		{"invalid page", `{"code":0,"data":{"page":2,"total":1,"list":{"byId":{},"allIds":["missing"]}}}`, "",
			"", `vehicle list entry "missing" is missing from list.byId`, 0},
		{"model lookup failed", populated, `{"code":1}`, "", "resolve vehicle model names", http.StatusServiceUnavailable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var modelRequests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				switch req.URL.Path {
				case "/api-asset/vehicles":
					_, _ = fmt.Fprint(w, tt.response)
				case "/api-asset/assets":
					modelRequests.Add(1)
					if tt.modelStatus == 0 {
						t.Error("must not query models without a valid page of vehicles")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					w.WriteHeader(tt.modelStatus)
					_, _ = fmt.Fprint(w, tt.models)
				default:
					t.Errorf("unexpected request: %s %s", req.Method, req.URL)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

			cli, stdout, stderr := jsonTestCommand(t, "", "asset", "vehicle", "list",
				"--clientId", "custom-client", "--page", "2", "--pageSize", "4")
			err := cli.Execute()
			var requests int32
			if tt.modelStatus != 0 {
				requests = 1
			}
			if got := modelRequests.Load(); got != requests {
				t.Errorf("model lookup requests = %d; want %d", got, requests)
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || json.Valid(stdout.Bytes()) {
					t.Fatalf("expected %q without JSON output, got %v and %q", tt.wantErr, err, stdout)
				}
				return
			}
			if err != nil || stderr.Len() != 0 {
				t.Fatalf("list failed: %v, stderr: %q", err, stderr)
			}
			var got, want any
			if err := json.Unmarshal([]byte(tt.output), &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("list output = %s (%v); want %s", stdout, err, tt.output)
			}
			assertDocumentedCommandOutput(t, stdout.Bytes(), "asset", "vehicle", "list")
		})
	}
}

func TestAssetVehicleListFailsWhenClientConfigIsUnavailable(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   string
	}{
		{"unavailable", http.StatusServiceUnavailable, `{"code":1}`},
		{"missing config data", http.StatusOK, `{"code":0,"data":null}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path != "/api-task/configs" {
					t.Errorf("must not query a different client scope after config failure: %s", req.URL)
				}
				w.WriteHeader(tt.status)
				_, _ = fmt.Fprint(w, tt.body)
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

			cmd, stdout, _ := jsonTestCommand(t, "", "asset", "vehicle", "list")
			if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "resolve current client for vehicle list") || json.Valid(stdout.Bytes()) {
				t.Fatalf("expected explicit config failure, got %v and stdout %q", err, stdout)
			}
		})
	}
}

func TestAssetVehicleCreatePostsModelAndReturnsID(t *testing.T) {
	const payload = `{"name":"New ego","classId":"model-1"}`
	const response = `{"code":0,"data":{"id":"created-vehicle"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.URL.Path != "/api-asset/vehicles" || req.URL.RawQuery != "" ||
			req.Header.Get("Authorization") != "test-session" || req.Header.Get("projectId") != "default" ||
			req.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected create request: %s %s", req.Method, req.URL)
		}
		if body, err := io.ReadAll(req.Body); err != nil || string(body) != payload {
			t.Errorf("create body = %q (%v); want %q", body, err, payload)
		}
		_, _ = fmt.Fprint(w, response)
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	cmd, stdout, stderr := jsonTestCommand(t, "", "asset", "vehicle", "create", "--data", payload)
	if err := cmd.Execute(); err != nil || stdout.String() != response+"\n" || stderr.Len() != 0 {
		t.Fatalf("create result = %v, stdout %q, stderr %q; want raw server JSON", err, stdout, stderr)
	}
}

func TestAssetVehicleCreateRejectsMissingFieldsAndOverwrite(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		t.Errorf("invalid creation input reached server: %s %s", req.Method, req.URL)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	for _, tt := range []struct {
		name    string
		payload string
		wantErr string
	}{
		{"missing model", `{"name":"New ego"}`, "data.classId is required"},
		{"blank name", `{"name":" ","classId":"model-1"}`, "data.name does not match"},
		{"overwrite", `{"name":"New ego","classId":"model-1","overwriteId":"existing"}`, "unsupported property"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd, _, _ := jsonTestCommand(t, "", "asset", "vehicle", "create", "--data", tt.payload)
			if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("expected validation failure %q, got %v", tt.wantErr, err)
			}
		})
	}
}
