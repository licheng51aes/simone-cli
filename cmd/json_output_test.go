package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"simone-cli/cmd/auth"
	"simone-cli/cmd/config"
	"simone-cli/cmd/schema"
	"simone-cli/internal/api"
	"simone-cli/internal/utils"

	"github.com/spf13/cobra"
)

func TestAuthStatusJSONPreflightErrors(t *testing.T) {
	tests := []struct {
		name        string
		command     string
		configured  bool
		wantType    string
		wantSubtype string
	}{
		{"status without configuration", "status", false, "config", "not_configured"},
		{"login without configuration", "login", false, "config", "not_configured"},
		{"missing token", "status", true, "authentication", "token_missing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := useJSONTestHome(t)
			if tt.configured {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					t.Error("missing-token check must not contact the server")
					w.WriteHeader(http.StatusBadRequest)
				}))
				t.Cleanup(server.Close)
				writeJSONTestConfig(t, path, server.URL, "")
			}
			cmd, stdout, stderr := jsonTestCommand(t, "", "auth", tt.command, "--format", "json")
			if err := cmd.Execute(); err == nil || stdout.Len() != 0 {
				t.Fatalf("expected a failure with empty stdout, got %v and %q", err, stdout)
			}
			if code := assertJSONError(t, stderr.String(), tt.wantType, tt.wantSubtype); code != nil {
				t.Fatalf("a local error must not carry an upstream code: %q", stderr)
			}
		})
	}
}

func TestAuthStatusJSONKeepsOnlySessionFields(t *testing.T) {
	const response = `{"code":0,"data":{"userId":"user-1","name":"User One","class":1,"projectIds":["default"],"token":"private-value"}}`
	server := sessionStatusServer(t, http.StatusOK, response)
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	cmd, stdout, stderr := jsonTestCommand(t, "", "auth", "status", "--format", "json")
	if err := cmd.Execute(); err != nil || stderr.Len() != 0 {
		t.Fatalf("JSON status failed: %v, stderr: %q", err, stderr)
	}
	var result struct {
		OK   bool `json:"ok"`
		Data struct {
			UserID     string   `json:"userId"`
			ProjectIDs []string `json:"projectIds"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil || !result.OK ||
		result.Data.UserID != "user-1" || len(result.Data.ProjectIDs) != 1 || result.Data.ProjectIDs[0] != "default" ||
		strings.Contains(stdout.String(), "private-value") {
		t.Fatalf("unexpected JSON status: %q (%v)", stdout, err)
	}

	cmd, stdout, stderr = jsonTestCommand(t, "", "auth", "status")
	if err := cmd.Execute(); err != nil || stdout.String() != response+"\n" || stderr.Len() != 0 {
		t.Fatalf("legacy status changed: %v, stdout: %q, stderr: %q", err, stdout, stderr)
	}
}

func TestAuthStatusJSONDistinguishesSessionAndServerFailures(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		response    string
		wantType    string
		wantSubtype string
		wantCode    int
	}{
		{"unauthorized", http.StatusUnauthorized, "", "authentication", "session_invalid", 0},
		{"expired", 461, "", "authentication", "token_expired", 0},
		{"expired session in response", http.StatusOK, `{"code":0,"data":{"userId":"user-1","delete":461}}`, "authentication", "token_expired", 0},
		{"absent session", http.StatusOK, `{"code":0,"data":null}`, "authentication", "session_missing", 0},
		{"upstream business error", http.StatusOK, `{"code":10600}`, "command", "failed", 10600},
		{"server unavailable", http.StatusServiceUnavailable, `{"code":12345}`, "api", "service_unavailable", 12345},
		{"gateway timeout", http.StatusGatewayTimeout, "", "api", "service_unavailable", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := sessionStatusServer(t, tt.status, tt.response)
			writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
			cmd, stdout, stderr := jsonTestCommand(t, "", "auth", "status", "--format=json")
			if err := cmd.Execute(); err == nil || stdout.Len() != 0 {
				t.Fatalf("expected a failure with empty stdout, got %v and %q", err, stdout)
			}
			code := assertJSONError(t, stderr.String(), tt.wantType, tt.wantSubtype)
			if tt.wantCode == 0 && code != nil || tt.wantCode != 0 && (code == nil || *code != tt.wantCode) {
				t.Fatalf("unexpected upstream business code: %q", stderr)
			}
		})
	}
}

func TestAuthLoginJSONDoesNotReauthorizeWhenServiceIsUnavailable(t *testing.T) {
	server := sessionStatusServer(t, http.StatusServiceUnavailable, "")
	const token = "test-session"
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, token)

	cmd, stdout, stderr := jsonTestCommand(t, "", "auth", "login", "--format=json")
	if err := cmd.Execute(); err == nil || stdout.Len() != 0 {
		t.Fatalf("expected a failure with empty stdout, got %v and %q", err, stdout)
	}
	assertJSONError(t, stderr.String(), "api", "service_unavailable")
	profile, err := utils.GetRootConfig()
	if err != nil || profile.Token != token {
		t.Fatalf("service failure did not preserve the saved session: %v", err)
	}
}

func TestAuthLoginJSONKeepsProgressOffStdout(t *testing.T) {
	server := sessionStatusServer(t, http.StatusOK, `{"code":0,"data":{"userId":"user-1"}}`)
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")

	cmd, stdout, stderr := jsonTestCommand(t, "", "auth", "login", "--format=json")
	if err := cmd.Execute(); err != nil || !strings.Contains(stderr.String(), "Already logged in") {
		t.Fatalf("expected login progress on stderr: %v, stderr: %q", err, stderr)
	}
	assertJSONState(t, stdout.Bytes(), "authenticated")

	cmd, stdout, stderr = jsonTestCommand(t, "", "auth", "login")
	if err := cmd.Execute(); err != nil || !strings.Contains(stdout.String(), "Already logged in") || stderr.Len() != 0 {
		t.Fatalf("legacy login changed: %v, stdout: %q, stderr: %q", err, stdout, stderr)
	}
}

func TestConfigInitWithoutFormatStillPromptsAndLogsIn(t *testing.T) {
	server := sessionStatusServer(t, http.StatusOK, `{"code":0,"data":{"userId":"user-1"}}`)
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
	cmd, stdout, stderr := jsonTestCommand(t, "a\n", "config", "init")
	if err := cmd.Execute(); err != nil || stderr.Len() != 0 ||
		!strings.Contains(stdout.String(), "a.") || !strings.Contains(stdout.String(), "Saved configuration:") ||
		!strings.Contains(stdout.String(), "Already logged in") {
		t.Fatalf("legacy init changed: %v, stdout: %q, stderr: %q", err, stdout, stderr)
	}
}

func TestConfigInitJSONListsEnvironmentsWithoutInteraction(t *testing.T) {
	for _, withConfig := range []bool{false, true} {
		t.Run(fmt.Sprintf("configured=%t", withConfig), func(t *testing.T) {
			path := useJSONTestHome(t)
			const cloudURL = "http://127.0.0.1:12345"
			var original []byte
			if withConfig {
				writeJSONTestProfile(t, path, utils.RootConfig{
					ServerLocal: "https://user:private-value@localhost",
					ServerCloud: cloudURL,
					Token:       "test-session",
				})
				var err error
				original, err = os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
			}

			cmd, stdout, stderr := jsonTestCommand(t, "", "config", "init", "--format=json")
			cmd.SetIn(iotest.ErrReader(errors.New("stdin must not be read")))
			if err := cmd.Execute(); err != nil || stderr.Len() != 0 {
				t.Fatalf("expected only JSON options, got %v and stderr %q", err, stderr)
			}
			var result struct {
				OK   bool `json:"ok"`
				Data struct {
					Type    string `json:"type"`
					Options []struct {
						Value             string `json:"value"`
						ServerURL         string `json:"server_url"`
						RequiresServerURL bool   `json:"requires_server_url"`
						UnavailableReason string `json:"unavailable_reason"`
					} `json:"options"`
				} `json:"data"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &result); err != nil || !result.OK || result.Data.Type != "selection_required" {
				t.Fatalf("expected selection_required, got %q (%v)", stdout, err)
			}
			options := result.Data.Options
			if len(options) != 3 || options[0].Value != "local" || options[1].Value != "cloud" ||
				options[2].Value != "custom" || !options[2].RequiresServerURL {
				t.Fatalf("unexpected environment options: %+v", options)
			}

			stored, err := os.ReadFile(path)
			if withConfig {
				if err != nil || !bytes.Equal(stored, original) || options[1].ServerURL != cloudURL ||
					options[0].ServerURL != "" || options[0].UnavailableReason != "invalid_server_url" ||
					strings.Contains(stdout.String(), "private-value") || strings.Contains(stdout.String(), "test-session") {
					t.Fatalf("listing did not preserve the profile or use safe preset addresses: %q (%v)", stdout, err)
				}
			} else if !errors.Is(err, os.ErrNotExist) || options[0].ServerURL == "" || options[1].ServerURL == "" {
				t.Fatalf("listing did not use defaults without writing configuration: %q (%v)", stdout, err)
			}
		})
	}
}

func TestConfigInitJSONAuthorizesAfterSelectingCloud(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("NoDefaultCurrentDirectoryInExePath", "1")
	deviceCode := strings.Repeat("a", 64)
	const approvedToken = "approved-test-session"
	var polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected login request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/api-user/cli-auth/device":
			_, _ = fmt.Fprintf(w, `{"code":0,"data":{"deviceCode":%q,"userCode":"BCDF-GHJK","expiresIn":30,"interval":1}}`, deviceCode)
		case "/api-user/cli-auth/token":
			var body struct {
				DeviceCode string `json:"deviceCode"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.DeviceCode != deviceCode {
				t.Error("authorization poll did not use the issued device code")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if polls.Add(1) == 1 {
				_, _ = fmt.Fprint(w, `{"code":0,"data":{"status":"pending"}}`)
			} else {
				_, _ = fmt.Fprintf(w, `{"code":0,"data":{"status":"approved","token":%q}}`, approvedToken)
			}
		default:
			t.Errorf("unexpected authorization route: %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	writeJSONTestProfile(t, useJSONTestHome(t), utils.RootConfig{
		ServerUrl:   "http://localhost:3081",
		ServerLocal: "http://localhost:3081",
		ServerCloud: server.URL,
		Token:       "test-session",
		ProjectID:   "default",
	})
	cmd, stdout, stderr := jsonTestCommand(t, "", "config", "init", "--env", "cloud", "--format", "json")
	cmd.SetIn(iotest.ErrReader(errors.New("stdin must not be read")))
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := cmd.ExecuteContext(ctx); err != nil {
		t.Fatalf("explicit cloud login failed: %v, stderr: %q", err, stderr)
	}
	assertAuthenticatedEnvironment(t, stdout.Bytes(), "cloud", server.URL)
	if polls.Load() != 2 || !strings.Contains(stderr.String(), server.URL+"/cliAuth?user_code=BCDF-GHJK") ||
		!strings.Contains(stderr.String(), "Could not open browser:") || strings.Contains(stderr.String(), deviceCode) ||
		strings.Contains(stdout.String()+stderr.String(), approvedToken) {
		t.Fatalf("expected browser handoff and polling before login result, stderr: %q", stderr)
	}
	saved, err := utils.GetRootConfig()
	if err != nil || saved.ServerUrl != server.URL || saved.Token != approvedToken {
		t.Fatalf("approved session was not saved for the selected server: %v", err)
	}
}

func TestConfigInitJSONReusesValidSession(t *testing.T) {
	server := sessionStatusServer(t, http.StatusOK, `{"code":0,"data":{"userId":"user-1"}}`)
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "test-session")
	cmd, stdout, stderr := jsonTestCommand(t, "", "config", "init", "--format=json", "--server-url", server.URL)
	if err := cmd.Execute(); err != nil || !strings.Contains(stderr.String(), "Already logged in") {
		t.Fatalf("expected the existing session to be reused: %v, stderr: %q", err, stderr)
	}
	assertAuthenticatedEnvironment(t, stdout.Bytes(), "custom", server.URL)
}

func TestConfigInitJSONRejectsInvalidChoiceWithoutSaving(t *testing.T) {
	path := useJSONTestHome(t)
	for _, tt := range []struct {
		args    []string
		subtype string
	}{
		{[]string{"--env=unknown"}, "invalid_argument"},
		{[]string{"--env=cloud", "--server-url=http://localhost"}, "invalid_argument"},
		{[]string{"--server-url=http://user:private-value@localhost"}, "invalid_server_url"},
	} {
		args := append([]string{"config", "init", "--format=json"}, tt.args...)
		cmd, stdout, stderr := jsonTestCommand(t, "", args...)
		if err := cmd.Execute(); err == nil || stdout.Len() != 0 {
			t.Fatalf("invalid selection: %v, stdout: %q", err, stdout)
		}
		assertJSONError(t, stderr.String(), "validation", tt.subtype)
		if strings.Contains(stderr.String(), "private-value") {
			t.Fatalf("error contains credentials: %q", stderr)
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("invalid configuration wrote a file: %v", err)
		}
	}
}

func TestAuthLoginJSONWritesBrowserLinkToStderr(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("NoDefaultCurrentDirectoryInExePath", "1")
	const deviceCode = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api-user/cli-auth/device" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprintf(w, `{"code":0,"data":{"deviceCode":%q,"userCode":"BCDF-GHJK","expiresIn":600,"interval":60}}`, deviceCode)
	}))
	t.Cleanup(server.Close)
	writeJSONTestConfig(t, useJSONTestHome(t), server.URL, "")
	cmd, stdout, _ := jsonTestCommand(t, "", "auth", "login", "--format=json")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stderr := &cancelOnBrowserLink{cancel: cancel}
	cmd.SetErr(stderr)

	if err := cmd.ExecuteContext(ctx); !errors.Is(err, context.Canceled) || stdout.Len() != 0 {
		t.Fatalf("login did not wait for authorization, err: %v, stdout: %q, stderr: %q", err, stdout, stderr)
	}
	if !strings.Contains(stderr.String(), server.URL+"/cliAuth?user_code=BCDF-GHJK") || strings.Contains(stderr.String(), deviceCode) {
		t.Fatalf("expected only the public authorization link, got %q", stderr)
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	assertJSONError(t, lines[len(lines)-1], "command", "failed")
}

func TestJSONFormatRejectsInvalidInvocation(t *testing.T) {
	for _, extra := range []string{"extra-argument", "--unknown"} {
		cmd, stdout, stderr := jsonTestCommand(t, "", "auth", "status", "--format=json", extra)
		if err := cmd.Execute(); err == nil || stdout.Len() != 0 {
			t.Fatalf("invalid invocation %q: %v, stdout: %q", extra, err, stdout)
		}
		assertJSONError(t, stderr.String(), "validation", "invalid_argument")
	}
	cmd, stdout, stderr := jsonTestCommand(t, "", "auth", "status", "--format=yaml")
	if err := cmd.Execute(); err == nil || !strings.Contains(stderr.String(), `unsupported output format "yaml"`) {
		t.Fatalf("unsupported format: %v, stdout: %q, stderr: %q", err, stdout, stderr)
	}
}

type cancelOnBrowserLink struct {
	bytes.Buffer
	cancel context.CancelFunc
}

func (w *cancelOnBrowserLink) Write(p []byte) (int, error) {
	n, err := w.Buffer.Write(p)
	if bytes.Contains(p, []byte("Open the authorization page:")) {
		w.cancel()
	}
	return n, err
}

func jsonTestCommand(t *testing.T, input string, args ...string) (*cobra.Command, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	catalog, err := api.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	cmd := &cobra.Command{Use: "simone"}
	cmd.AddCommand(auth.NewCommand(catalog), config.NewCommand(catalog), schema.NewCommand(catalog))
	if err := registerAPICommands(cmd, catalog); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cmd.SetIn(strings.NewReader(input))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	return cmd, &stdout, &stderr
}

func useJSONTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path, err := utils.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func writeJSONTestConfig(t *testing.T, path, serverURL, token string) {
	t.Helper()
	writeJSONTestProfile(t, path, utils.RootConfig{
		ServerUrl: serverURL, ServerLocal: serverURL, ProjectID: "default", Token: token,
	})
}

func writeJSONTestProfile(t *testing.T, path string, config utils.RootConfig) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func sessionStatusServer(t *testing.T, status int, response string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api-user/users/session" ||
			r.Header.Get("Authorization") != "test-session" || r.Header.Get("projectId") != "default" {
			t.Errorf("unexpected session request: %s %s", r.Method, r.URL)
		}
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, response)
	}))
	t.Cleanup(server.Close)
	return server
}

func assertJSONState(t *testing.T, data []byte, want string) {
	t.Helper()
	var result struct {
		OK   bool `json:"ok"`
		Data struct {
			Type string `json:"type"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &result); err != nil || !result.OK || result.Data.Type != want {
		t.Fatalf("expected state %q, got %q (%v)", want, data, err)
	}
}

func assertAuthenticatedEnvironment(t *testing.T, data []byte, environment, serverURL string) {
	t.Helper()
	var result struct {
		OK   bool `json:"ok"`
		Data struct {
			Type        string `json:"type"`
			Environment string `json:"environment"`
			ServerURL   string `json:"server_url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &result); err != nil || !result.OK || result.Data.Type != "authenticated" ||
		result.Data.Environment != environment || result.Data.ServerURL != serverURL {
		t.Fatalf("unexpected authenticated result: %q (%v)", data, err)
	}
}

func assertJSONError(t *testing.T, data, wantType, wantSubtype string) *int {
	t.Helper()
	var result struct {
		OK    *bool `json:"ok"`
		Error struct {
			Type    string `json:"type"`
			Subtype string `json:"subtype"`
			Code    *int   `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(data), &result); err != nil || result.OK == nil || *result.OK ||
		result.Error.Type != wantType || result.Error.Subtype != wantSubtype || result.Error.Message == "" {
		t.Fatalf("expected %s/%s failure, got %q (%v)", wantType, wantSubtype, data, err)
	}
	return result.Error.Code
}
