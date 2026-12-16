package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestUIAcceptsActionAndOptionalParams(t *testing.T) {
	catalog, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	definition, ok := catalog.Get("ui")
	if !ok || !definition.Standalone {
		t.Fatal("expected a standalone UI command")
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		call := calls.Add(1)
		if req.Method != http.MethodPost || req.URL.Path != "/api-task/ui/actions" {
			t.Errorf("unexpected request: %s %s", req.Method, req.URL)
		}
		if req.Header.Get("Authorization") != "cli-session" {
			t.Error("request is missing CLI authentication")
		}
		var body struct {
			Action string          `json:"action"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Action != "pageTestPlan" {
			t.Errorf("unexpected UI request body: %+v (%v)", body, err)
		}
		if (call == 1 && string(body.Params) != `{"filters":{"name":"示例"}}`) || (call == 2 && body.Params != nil) {
			t.Errorf("unexpected params on request %d: %s", call, body.Params)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"status":"completed","delivered":2,"succeeded":2,"failed":0,"unconfirmed":0}}`))
	}))
	defer server.Close()
	client, err := NewClient(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []map[string]string{
		nil,
		{"action": "test.plan.open"},
		{"action": "pageTestPlan", "params": "[]"},
		{"action": "pageTestPlan", "params": "null"},
		{"action": "pageTestPlan", "params": "{}{}"},
	} {
		if _, err := client.Execute(t.Context(), definition, input, "cli-session", "default"); err == nil {
			t.Fatalf("accepted invalid input: %v", input)
		}
	}
	for _, input := range []map[string]string{
		{"action": "pageTestPlan", "params": `{"filters":{"name":"示例"}}`},
		{"action": "pageTestPlan"},
	} {
		if _, err := client.Execute(t.Context(), definition, input, "cli-session", "default"); err != nil {
			t.Fatal(err)
		}
	}
	if count := calls.Load(); count != 2 {
		t.Fatalf("expected two requests, got %d", count)
	}
}
