package auth

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"simone-cli/internal/api"
	"simone-cli/internal/errs"
	"simone-cli/internal/utils"
)

func TestDeviceAuthorizationFailuresAreDistinctFromExpiredSessions(t *testing.T) {
	catalog, err := api.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name                string
		status              string
		subtype             string
		retryServiceFailure bool
	}{
		{"user denied after a temporary failure", "denied", "device_authorization_denied", true},
		{"device code expired", "expired", "device_authorization_expired", false},
		{"authorization wait elapsed", "", "device_authorization_timeout", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var sentServiceFailure atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.status == "" || r.Method != http.MethodPost || r.URL.Path != "/api-user/cli-auth/token" {
					t.Errorf("unexpected poll request: %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if tt.retryServiceFailure && !sentServiceFailure.Swap(true) {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				_, _ = fmt.Fprintf(w, `{"code":0,"data":{"status":%q}}`, tt.status)
			}))
			t.Cleanup(server.Close)
			service, err := NewService(&utils.RootConfig{ServerUrl: server.URL}, catalog, io.Discard, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			deadline, interval := time.Now().Add(5*time.Second), time.Millisecond
			if tt.status == "" {
				deadline, interval = time.Now().Add(-time.Second), time.Hour
			}
			err = service.poll(t.Context(), strings.Repeat("a", 64), deadline, interval)
			if err == nil {
				t.Fatal("authorization unexpectedly succeeded")
			}
			if problem := errs.Describe(err); problem.Type != "authentication" || problem.Subtype != tt.subtype {
				t.Errorf("unexpected problem: %+v", problem)
			}
		})
	}
}
