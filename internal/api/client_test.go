package api

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"simone-cli/internal/errs"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestRequestTransportErrorClassification(t *testing.T) {
	for _, tt := range []struct {
		name        string
		cause       error
		wantType    string
		wantSubtype string
	}{
		{"send failure", errors.New("connection lost"), "network", "request_failed"},
		{"timeout", context.DeadlineExceeded, "network", "timeout"},
		{"caller cancellation", context.Canceled, "command", "failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client, err := NewClient("http://localhost", &http.Client{
				Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, tt.cause }),
			})
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.doJSON(t.Context(), http.MethodGet, "/test", nil, http.Header{}, nil)
			if !errors.Is(err, tt.cause) {
				t.Fatalf("transport cause was lost: %v", err)
			}
			if problem := errs.Describe(err); problem.Type != tt.wantType || problem.Subtype != tt.wantSubtype || problem.Code != 0 {
				t.Errorf("unexpected problem: %+v", problem)
			}
		})
	}
}
