package apicommands

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"simone-cli/internal/api"
	"simone-cli/internal/errs"
)

type sessionStatus struct {
	UserID     string   `json:"userId"`
	Name       string   `json:"name"`
	Class      int      `json:"class"`
	ProjectIDs []string `json:"projectIds,omitempty"`
	Delete     int      `json:"delete,omitempty"`
}

func authStatusData(result *api.Response, err error) (*sessionStatus, error) {
	if err != nil {
		return nil, authStatusError(err)
	}
	var session *sessionStatus
	if len(result.Data) != 0 {
		if err := json.Unmarshal(result.Data, &session); err != nil {
			return nil, fmt.Errorf("decode session status: %w", err)
		}
	}
	switch {
	case session == nil:
		return nil, authStatusError(api.ErrNoContent)
	case session.Delete == api.StatusSessionExpired:
		return nil, errs.New(errs.TokenExpired, "session has expired")
	case session.Delete != 0:
		return nil, errs.New(errs.SessionInvalid, "session is no longer valid")
	case session.UserID == "":
		return nil, errors.New("session response is missing userId")
	}
	return session, nil
}

func authStatusError(err error) error {
	var httpErr *api.HTTPError
	switch {
	case errors.Is(err, api.ErrNoContent):
		return errs.Wrap(err, errs.SessionMissing)
	case errors.As(err, &httpErr):
		switch httpErr.StatusCode {
		case http.StatusUnauthorized:
			return errs.Wrap(err, errs.SessionInvalid)
		case api.StatusSessionExpired:
			return errs.Wrap(err, errs.TokenExpired)
		}
	}
	return err
}
