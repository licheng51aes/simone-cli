package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	schematypes "simone-cli/internal/schema"
)

func TestCaseListProjectsWebFields(t *testing.T) {
	const populated = `{"code":0,"data":{"page":2,"total":8,"caseDefs":[
		{"id":"envelope-id","data":{
			"id":"log-1","name":"Rain & traffic","caseType":"logsim","agentEnabled":true,
			"mapId":"map-1","mapName":"Junction","vehicles":[{"id":"ego-1","name":"Sedan","classId":"model-1"},{"id":"ego-2"}],
			"sceneAssetId":"scene-1","sceneAssetName":"Morning","sceneAssetType":"recording","sceneAssetFormat":"mcap",
			"tags":["rain"],"notes":"Wet road","thumbnail":"/cases/thumbnails/log-1","userId":"user-1","createUsername":"Tester",
			"created":1700000000000,"lastModified":1700000001000,"sourceMethod":"IMPORT","sourceId":"source-1","sourceName":"Original",
			"owner":"user-1","file":"/cases/files/log-1","revision":{"id":2}
		}},
		{"data":{"id":"builtin","name":"Hidden","builtIn":true}},
		{"data":{"id":"log-2","name":"Agent mode off","caseType":"logsim","mapId":"map-2","userId":"user-1","sceneAssetName":null}},
		{"data":{"id":"world-1","name":"No agent mode","caseType":"worldsim","agentEnabled":true}}
	]}}`
	const projected = `{"code":0,"data":{"page":2,"total":8,"caseDefs":[
		{"id":"log-1","name":"Rain & traffic","caseType":"logsim","agentEnabled":true,
		 "mapId":"map-1","mapName":"Junction","vehicles":[{"id":"ego-1","name":"Sedan"},{"id":"ego-2"}],
		 "sceneAssetId":"scene-1","sceneAssetName":"Morning","sceneAssetType":"recording","sceneAssetFormat":"mcap",
		 "tags":["rain"],"notes":"Wet road","thumbnail":"/cases/thumbnails/log-1","userId":"user-1","createUsername":"Tester",
		 "created":1700000000000,"lastModified":1700000001000,"sourceMethod":"IMPORT","sourceId":"source-1","sourceName":"Original"},
		{"id":"log-2","name":"Agent mode off","caseType":"logsim","agentEnabled":false,"mapId":"map-2","userId":"user-1","vehicles":[],"tags":[]},
		{"id":"world-1","name":"No agent mode","caseType":"worldsim","vehicles":[],"tags":[]}
	]}}`
	const empty = `{"code":0,"data":{"page":2,"total":0,"caseDefs":[]}}`

	for _, tt := range []struct {
		command, clientID, owner, terminal string
		response, output                   string
	}{
		{"person-list", "local-task", "user-1", "local-task", populated, projected},
		{"team-list", "", "project", "cloud", empty, empty},
	} {
		t.Run(tt.command, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "test-session" || r.Header.Get("projectId") != "default" {
					t.Errorf("unexpected authenticated request: %s %s", r.Method, r.URL)
				}
				switch r.URL.Path {
				case "/api-task/configs":
					_, _ = fmt.Fprintf(w, `{"code":0,"data":{"clientId":%q}}`, tt.clientID)
				case "/api-user/users/session":
					if tt.command != "person-list" {
						t.Error("team-list should not resolve the current user")
					}
					_, _ = fmt.Fprint(w, `{"code":0,"data":{"userId":"user-1"}}`)
				case "/api-case/cases":
					query := r.URL.Query()
					if query.Get("page") != "2" || query.Get("pageSize") != "5" ||
						query.Get("recursive") != "true" || query.Get("suite") != "suite-1" {
						t.Errorf("case list query lost filters: %v", query)
					}
					var filter map[string]string
					wantFilter := map[string]string{"owner": tt.owner, "terminal": tt.terminal, "keyword": "junction & rain"}
					if err := json.Unmarshal([]byte(query.Get("filter")), &filter); err != nil || !reflect.DeepEqual(filter, wantFilter) {
						t.Errorf("filter = %v (%v); want %v", filter, err, wantFilter)
					}
					_, _ = fmt.Fprint(w, tt.response)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

			cli, stdout, stderr := jsonTestCommand(t, "", "case", tt.command, "--page", "2", "--pageSize", "5",
				"--recursive", "true", "--suite", "suite-1", "--filter", `{"keyword":"junction & rain"}`)
			if err := cli.Execute(); err != nil || stderr.Len() != 0 {
				t.Fatalf("case list failed: %v, stderr: %q", err, stderr)
			}
			var got, want any
			if err := json.Unmarshal([]byte(tt.output), &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("case list = %s (%v); want %s", stdout, err, tt.output)
			}

			assertDocumentedCommandOutput(t, stdout.Bytes(), "case", tt.command)
		})
	}
}

func assertDocumentedCommandOutput(t *testing.T, data []byte, args ...string) {
	t.Helper()
	schemaCmd, schemaJSON, _ := jsonTestCommand(t, "", append([]string{"schema"}, args...)...)
	if err := schemaCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var published schematypes.Envelope
	if err := json.Unmarshal(schemaJSON.Bytes(), &published); err != nil {
		t.Fatal(err)
	}
	if err := schematypes.ValidateBody(data, published.OutputSchema); err != nil {
		t.Fatalf("output does not match the published schema: %v", err)
	}
	var outputSchema schematypes.Node
	if err := json.Unmarshal(published.OutputSchema, &outputSchema); err != nil {
		t.Fatal(err)
	}
	assertOutputSchemaLabels(t, "outputSchema", outputSchema)
}

func assertOutputSchemaLabels(t *testing.T, path string, node schematypes.Node) {
	t.Helper()
	if strings.TrimSpace(node.Title) == "" || strings.TrimSpace(node.Description) == "" {
		t.Errorf("%s is missing a title or description", path)
	}
	for name, child := range node.Properties {
		assertOutputSchemaLabels(t, path+"."+name, child)
	}
	if node.Items != nil {
		assertOutputSchemaLabels(t, path+"[]", *node.Items)
	}
}

func TestCaseListRejectsMalformedPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api-task/configs":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{}}`)
		case "/api-case/cases":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"page":1,"total":1,"caseDefs":[{"id":"missing-inner-data"}]}}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	cli, stdout, _ := jsonTestCommand(t, "", "case", "team-list")
	if err := cli.Execute(); err == nil || !strings.Contains(err.Error(), "case list entry 1 is missing data") || json.Valid(stdout.Bytes()) {
		t.Fatalf("expected a malformed page error without JSON output, got %v and %q", err, stdout)
	}
}

func TestCaseGetKeepsRawDetails(t *testing.T) {
	const response = `{"code":0,"data":{"id":"case-1","data":{"id":"case-1","name":"Original","mapId":"map-1","file":"/cases/files/case-1"}}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api-case/cases/case-1" {
			t.Errorf("unexpected detail request: %s %s", r.Method, r.URL)
		}
		_, _ = fmt.Fprint(w, response)
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	cli, stdout, stderr := jsonTestCommand(t, "", "case", "get", "--id", "case-1")
	if err := cli.Execute(); err != nil || stdout.String() != response+"\n" || stderr.Len() != 0 {
		t.Fatalf("case detail changed: %v, stdout: %q, stderr: %q", err, stdout, stderr)
	}
}
