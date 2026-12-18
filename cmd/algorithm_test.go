package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestAlgorithmListProjectsWebAssets(t *testing.T) {
	const taskLocal = `{"code":0,"data":{"clientId":"local-task","isLocalTaskServer":true,"isWindows":true}}`
	const taskRemote = `{"code":0,"data":{"isLocalTaskServer":false,"isWindows":false}}`
	const populated = `{"code":0,"data":{"page":1,"total":7,"list":[
		{"id":"manual","name":"Manual driving","type":"all","builtIn":true,"creator":"built-in-owner",
		 "contentType":"Unused","createAt":"2024-01-01T00:00:00.123Z","updateAt":"2024-01-02T00:00:00Z",
		 "activated":{"id":"version-1","version":"1.0","type":"Manual","updateAt":"2024-01-03T08:00:00+08:00","params":{"entry":"internal"}}},
		{"id":"custom","name":"Custom algorithm","type":"client","activated":null,"updateAt":"2024-01-04T00:00:00Z"}
	]}}`
	const projected = `{"code":0,"data":{"page":1,"total":7,"algorithms":[
		{"id":"manual","name":"Manual driving","type":"builtIn","contentType":"Manual","builtIn":true,
		 "creatorId":"built-in-owner","created":1704067200123,"lastModified":1704240000000,"activatedId":"version-1","version":"1.0"},
		{"id":"custom","name":"Custom algorithm","type":"client","builtIn":false,"lastModified":1704326400000}
	]}}`
	const empty = `{"code":0,"data":{"page":2,"total":0,"list":[]}}`
	const emptyOutput = `{"code":0,"data":{"page":2,"total":0,"algorithms":[]}}`

	for _, tt := range []struct {
		name, task, user, response, output string
		flags                              []string
		query                              url.Values
	}{
		{
			name: "Windows client with default pagination", task: taskLocal, response: populated, output: projected,
			query: url.Values{"page": {"1"}, "pageSize": {"20"}, "type": {"client"}, "isWindows": {"true"}, "clientId": {"local-task"}},
		},
		{
			name: "cloud and requested filters", task: taskRemote, user: `{"code":0,"data":{"isCloud":true}}`,
			response: empty, output: emptyOutput,
			flags: []string{"--page", "2", "--pageSize", "3", "--keyword", "remote & script", "--algorithmTypes", "builtIn,cloud", "--contentTypes", "Manual,Remote"},
			query: url.Values{"page": {"2"}, "pageSize": {"3"}, "type": {"cloud"}, "isWindows": {"false"},
				"keyword": {"remote & script"}, "algorithmTypes": {"builtIn,cloud"}, "contentTypes": {"Manual,Remote"}},
		},
		{
			name: "standalone does not send a build type", task: taskRemote, user: `{"code":0,"data":{"isCloud":false}}`,
			response: empty, output: emptyOutput, flags: []string{"--page", "2"},
			query: url.Values{"page": {"2"}, "pageSize": {"20"}, "isWindows": {"false"}},
		},
		{
			name: "explicit scope bypasses environment lookup", response: empty, output: emptyOutput,
			flags: []string{"--page", "2", "--pageSize", "3", "--clientId", "custom", "--isWindows", "false", "--type", "client"},
			query: url.Values{"page": {"2"}, "pageSize": {"3"}, "clientId": {"custom"}, "type": {"client"}, "isWindows": {"false"}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodGet {
					t.Errorf("unexpected request method: %s %s", req.Method, req.URL)
				}
				if req.URL.Path != "/api-user/users/isCloud" &&
					(req.Header.Get("Authorization") != "test-session" || req.Header.Get("projectId") != "default") {
					t.Errorf("missing active project session for %s", req.URL.Path)
				}
				switch req.URL.Path {
				case "/api-task/configs":
					if tt.task == "" {
						t.Error("must not query TaskServer when scope is explicit")
					}
					_, _ = fmt.Fprint(w, tt.task)
				case "/api-user/users/isCloud":
					if tt.user == "" || req.Header.Get("Authorization") != "" {
						t.Errorf("unexpected cloud environment request: %s", req.URL)
					}
					_, _ = fmt.Fprint(w, tt.user)
				case "/api-asset/algorithms":
					if got := req.URL.Query(); !reflect.DeepEqual(got, tt.query) {
						t.Errorf("algorithm list query = %v; want %v", got, tt.query)
					}
					_, _ = fmt.Fprint(w, tt.response)
				default:
					t.Errorf("unexpected request: %s %s", req.Method, req.URL)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

			cli, stdout, stderr := jsonTestCommand(t, "", append([]string{"algorithm", "list"}, tt.flags...)...)
			if err := cli.Execute(); err != nil {
				t.Fatalf("algorithm list failed: %v, stderr: %q", err, stderr)
			}
			var got, want any
			if err := json.Unmarshal([]byte(tt.output), &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("algorithm list = %s (%v); want %s", stdout, err, tt.output)
			}
			assertDocumentedCommandOutput(t, stdout.Bytes(), "algorithm", "list")
		})
	}
}

func TestAlgorithmListRejectsInvalidPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/api-asset/algorithms" {
			t.Errorf("unexpected request: %s %s", req.Method, req.URL)
		}
		_, _ = fmt.Fprint(w, `{"code":0,"data":{"page":1,"total":1,"list":[{"id":"algo-no-name"}]}}`)
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	cli, stdout, _ := jsonTestCommand(t, "", "algorithm", "list", "--clientId", "custom", "--type", "client", "--isWindows", "true")
	if err := cli.Execute(); err == nil || !strings.Contains(err.Error(), "algorithm list entry 1 is missing an ID or name") ||
		json.Valid(stdout.Bytes()) {
		t.Fatalf("expected a malformed page error without JSON output, got %v and %q", err, stdout)
	}
}

func TestAlgorithmImageListKeepsTaskServerResponse(t *testing.T) {
	const response = `{"code":0,"data":[{"name":"algo-image","username":"registry","tags":[["latest"]],"digests":["digest"]}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.Path != "/api-task/algorithms" || req.URL.RawQuery != "" ||
			req.Header.Get("Authorization") != "test-session" || req.Header.Get("projectId") != "default" {
			t.Errorf("unexpected image list request: %s %s", req.Method, req.URL)
		}
		_, _ = fmt.Fprint(w, response)
	}))
	defer server.Close()
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	cli, stdout, stderr := jsonTestCommand(t, "", "algorithm", "image-list")
	if err := cli.Execute(); err != nil || stdout.String() != response+"\n" || stderr.Len() != 0 {
		t.Fatalf("image list changed: %v, stdout: %q, stderr: %q", err, stdout, stderr)
	}
}
