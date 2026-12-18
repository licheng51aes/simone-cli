package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUIPageDispatchPreservesFlagsAndResponse(t *testing.T) {
	const response = `{"code":0,"data":{"status":"completed","requestId":"r","delivered":2,"succeeded":1,"failed":1,"unconfirmed":0}}`
	for _, tt := range []struct {
		name   string
		flags  []string
		params string
	}{
		{"omitted params", nil, ""},
		{"explicit params", []string{"--params", "{}"}, "{}"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodPost || req.URL.Path != "/api-task/ui/actions" ||
					req.Header.Get("Authorization") != "test-session" || req.Header.Get("projectId") != "default" {
					t.Errorf("unexpected page dispatch request: %s %s", req.Method, req.URL)
				}
				var body struct {
					Action string          `json:"action"`
					Params json.RawMessage `json:"params"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Action != "pageTestPlan" || string(body.Params) != tt.params {
					t.Errorf("unexpected payload: action=%q params=%s (%v)", body.Action, body.Params, err)
				}
				_, _ = fmt.Fprint(w, response)
			}))
			defer server.Close()
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

			args := append([]string{"ui", "page", "--action", "pageTestPlan"}, tt.flags...)
			cmd, stdout, stderr := jsonTestCommand(t, "", args...)
			if err := cmd.Execute(); err != nil || stdout.String() != response+"\n" || stderr.Len() != 0 {
				t.Fatalf("unexpected page dispatch result: %v, stdout: %q, stderr: %q", err, stdout, stderr)
			}
		})
	}
}

func TestUIPageRejectsActionsOutsideItsGroup(t *testing.T) {
	useJSONTestHome(t)
	for _, action := range []string{"vehicleEditGetCamera", "pageUnknown"} {
		t.Run(action, func(t *testing.T) {
			cmd, _, _ := jsonTestCommand(t, "", "ui", "page", "--action", action)
			if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "unknown page action") {
				t.Fatalf("expected page action validation before dispatch, got %v", err)
			}
		})
	}
}
