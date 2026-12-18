package vehiclemanage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"simone-cli/internal/api"
	"simone-cli/internal/errs"
	"simone-cli/internal/utils"
)

func TestVehicleEditorOpenUsesLocalBrowser(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("local open unexpectedly contacted the server: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	if _, err := utils.SetServerURL(server.URL + "/"); err != nil {
		t.Fatal(err)
	}
	catalog, err := api.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}

	const vehicleID = "new-vehicle_1"
	wantURL := server.URL + "/vehicleedit?id=" + vehicleID + "&uiAction=1"
	unavailable := errors.New("no local desktop")
	for _, tt := range []struct {
		name        string
		id          string
		launchError error
		wantKind    errs.Kind
	}{
		{name: "launch succeeds", id: vehicleID},
		{name: "launch fails", id: vehicleID, launchError: unavailable, wantKind: errs.UIBrowserOpenFailed},
		{name: "invalid ID does not launch", id: "v1&uiAction=0", wantKind: errs.InvalidArgument},
	} {
		t.Run(tt.name, func(t *testing.T) {
			launches := 0
			cmd, err := newEditorCommand(catalog, func(_ context.Context, address string) error {
				launches++
				if address != wantURL {
					t.Errorf("launched %q, want %q", address, wantURL)
				}
				return tt.launchError
			})
			if err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			cmd.SetArgs([]string{"open", "--vehicle-id", tt.id, "--format", "json"})
			err = cmd.Execute()
			if tt.wantKind == errs.InvalidArgument {
				if launches != 0 {
					t.Fatalf("invalid ID launched the browser %d times", launches)
				}
			} else if launches != 1 {
				t.Fatalf("browser launched %d times, want one", launches)
			}
			if tt.wantKind != "" {
				if err == nil || stdout.Len() != 0 {
					t.Fatalf("expected an error, got %v and output %q", err, stdout.String())
				}
				problem := errs.Describe(err)
				if problem.Type+"/"+problem.Subtype != string(tt.wantKind) {
					t.Fatalf("unexpected error: %+v", problem)
				}
				if tt.launchError != nil && (!errors.Is(err, tt.launchError) || !strings.Contains(problem.Message, wantURL)) {
					t.Fatalf("launch error did not include the browser failure and manual URL: %v", err)
				}
				return
			}
			var result struct {
				OK   bool                    `json:"ok"`
				Data vehicleEditorOpenResult `json:"data"`
			}
			if err != nil || stderr.Len() != 0 {
				t.Fatalf("open failed: %v, stderr: %s", err, &stderr)
			}
			if err := json.Unmarshal(stdout.Bytes(), &result); err != nil || !result.OK ||
				result.Data.Type != editorOpening || result.Data.VehicleID != vehicleID || result.Data.URL != wantURL {
				t.Fatalf("unexpected open result: %s (%v)", &stdout, err)
			}
		})
	}
}
