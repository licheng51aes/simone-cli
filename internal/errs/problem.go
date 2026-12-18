package errs

import (
	"errors"
	"strings"
)

// Kind pairs the wire-stable error type and subtype.
type Kind string

const (
	CommandFailed Kind = "command/failed"

	InvalidArgument  Kind = "validation/invalid_argument"
	InvalidServerURL Kind = "validation/invalid_server_url"

	NotConfigured Kind = "config/not_configured"

	TokenMissing               Kind = "authentication/token_missing"
	TokenExpired               Kind = "authentication/token_expired"
	SessionMissing             Kind = "authentication/session_missing"
	SessionInvalid             Kind = "authentication/session_invalid"
	DeviceAuthorizationDenied  Kind = "authentication/device_authorization_denied"
	DeviceAuthorizationExpired Kind = "authentication/device_authorization_expired"
	DeviceAuthorizationTimeout Kind = "authentication/device_authorization_timeout"

	NetworkRequestFailed Kind = "network/request_failed"
	NetworkTimeout       Kind = "network/timeout"
	ServiceUnavailable   Kind = "api/service_unavailable"
	InvalidUIResponse    Kind = "api/invalid_ui_response"

	UIBrowserOpenFailed       Kind = "ui/browser_open_failed"
	UINoOnlinePage            Kind = "ui/no_online_page"
	UINoEditorTarget          Kind = "ui/no_editor_target"
	UIActionNotHandled        Kind = "ui/action_not_handled"
	UIActionUnconfirmed       Kind = "ui/action_unconfirmed"
	UIActionInProgress        Kind = "ui/action_in_progress"
	UIMultipleViewportPages   Kind = "ui/multiple_viewport_pages"
	UIMultipleEditorPages     Kind = "ui/multiple_editor_pages"
	UIEditorTargetUnconfirmed Kind = "ui/editor_target_unconfirmed"
)

type Problem struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Code    int    `json:"code,omitempty"`
	Message string `json:"message"`
}

type classifiedError struct {
	error
	kind Kind
}

func (e *classifiedError) Unwrap() error { return e.error }

func New(kind Kind, message string) error {
	return Wrap(errors.New(message), kind)
}

func Wrap(err error, kind Kind) error {
	if err == nil {
		return nil
	}
	var classified *classifiedError
	if errors.As(err, &classified) {
		return err
	}
	return &classifiedError{error: err, kind: kind}
}

// Describe renders a non-nil command error, preserving its outer message and any upstream business code.
func Describe(err error) Problem {
	kind := CommandFailed
	var classified *classifiedError
	if errors.As(err, &classified) {
		kind = classified.kind
	}
	category, subtype, _ := strings.Cut(string(kind), "/")
	problem := Problem{Type: category, Subtype: subtype, Message: err.Error()}
	var upstream interface{ UpstreamCode() int }
	if errors.As(err, &upstream) {
		problem.Code = upstream.UpstreamCode()
	}
	return problem
}
