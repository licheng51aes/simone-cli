package errs

import (
	"errors"
	"fmt"
	"testing"
)

func TestDescribeKeepsExistingClassificationAndCause(t *testing.T) {
	cause := errors.New("configuration file is missing")
	wrapped := fmt.Errorf("check session: %w", Wrap(cause, NotConfigured))
	err := Wrap(wrapped, CommandFailed)

	if !errors.Is(err, cause) {
		t.Fatal("wrapping lost the original error")
	}
	if got, want := Describe(err), (Problem{
		Type: "config", Subtype: "not_configured", Message: "check session: configuration file is missing",
	}); got != want {
		t.Errorf("error details = %+v, want %+v", got, want)
	}
}
