package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	"simone-cli/internal/api"
	"simone-cli/internal/utils"
)

const defaultProjectID = "default"

var (
	deviceCodePattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	userCodePattern   = regexp.MustCompile(`^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$`)
)

type Service struct {
	config    *utils.RootConfig
	catalog   *api.Catalog
	client    *api.Client
	log       *utils.Logger
	projectID string
}

func NewService(config *utils.RootConfig, catalog *api.Catalog, out, errOut io.Writer) (*Service, error) {
	client, err := api.NewClient(config.ServerUrl, nil)
	if err != nil {
		return nil, err
	}
	projectID := config.ProjectID
	if projectID == "" {
		projectID = defaultProjectID
	}
	return &Service{
		config:    config,
		catalog:   catalog,
		client:    client,
		log:       utils.NewLogger("auth", out, errOut),
		projectID: projectID,
	}, nil
}

func (s *Service) call(ctx context.Context, name string, input map[string]string, token string) (json.RawMessage, error) {
	definition, ok := s.catalog.Get(name)
	if !ok || definition.Controller != "auth" {
		return nil, fmt.Errorf("authentication API %q is not available", name)
	}
	response, err := s.client.Execute(ctx, definition, input, token, s.projectID)
	if err != nil {
		var businessErr *api.BusinessError
		if errors.As(err, &businessErr) && businessErr.Code == 10600 {
			return nil, fmt.Errorf("account has expired; contact an administrator: %w", err)
		}
		return nil, err
	}
	if len(response.Data) == 0 || string(response.Data) == "null" {
		if name == "auth.status" {
			return nil, api.ErrNoContent
		}
		return nil, fmt.Errorf("response from %s has no data", name)
	}
	return response.Data, nil
}

func (s *Service) Login(ctx context.Context) error {
	if s.config.Token != "" {
		_, err := s.call(ctx, "auth.status", nil, s.config.Token)
		if err == nil {
			if s.config.ProjectID == "" {
				if err := s.saveToken(s.config.Token); err != nil {
					return err
				}
			}
			return s.log.Successf("Already logged in")
		}
		if !isExpiredSession(err) {
			return fmt.Errorf("validate existing session: %w", err)
		}
		if err := s.saveToken(""); err != nil {
			return fmt.Errorf("clear expired session: %w", err)
		}
		if err := s.log.Infof("Session expired; starting authorization"); err != nil {
			return err
		}
	}

	started := time.Now()
	data, err := s.call(ctx, "auth.device", map[string]string{"clientName": "simone-cli"}, "")
	if err != nil {
		return fmt.Errorf("start device authorization: %w", err)
	}
	var device struct {
		DeviceCode string `json:"deviceCode"`
		UserCode   string `json:"userCode"`
		ExpiresIn  int64  `json:"expiresIn"`
		Interval   int64  `json:"interval"`
	}
	if err := json.Unmarshal(data, &device); err != nil {
		return fmt.Errorf("parse device authorization response: %w", err)
	}
	expires, err := seconds(device.ExpiresIn)
	if err != nil || !deviceCodePattern.MatchString(device.DeviceCode) || !userCodePattern.MatchString(device.UserCode) {
		return fmt.Errorf("invalid device authorization response")
	}
	interval, err := seconds(device.Interval)
	if err != nil {
		return fmt.Errorf("invalid device authorization interval")
	}
	serverURL, err := utils.ParseServerURL(s.config.ServerUrl)
	if err != nil {
		return err
	}
	page := serverURL.JoinPath("cliAuth")
	query := page.Query()
	query.Set("user_code", device.UserCode)
	page.RawQuery = query.Encode()
	if err := s.log.Infof("User code: %s", device.UserCode); err != nil {
		return err
	}
	if err := s.log.Infof("Open the authorization page: %s", page.String()); err != nil {
		return err
	}
	if err := openBrowser(ctx, page.String()); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if logErr := s.log.Warnf("Could not open browser: %v; open the link above manually", err); logErr != nil {
			return logErr
		}
	}
	if err := s.log.Infof("Waiting for authorization"); err != nil {
		return err
	}
	return s.poll(ctx, device.DeviceCode, started.Add(expires), interval)
}

func (s *Service) poll(ctx context.Context, deviceCode string, deadline time.Time, interval time.Duration) error {
	pollCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	for {
		timer := time.NewTimer(interval)
		select {
		case <-pollCtx.Done():
			timer.Stop()
			return pollDeadlineError(ctx)
		case <-timer.C:
		}
		data, err := s.call(pollCtx, "auth.token", map[string]string{"deviceCode": deviceCode}, "")
		if err != nil {
			if pollCtx.Err() != nil {
				return pollDeadlineError(ctx)
			}
			var httpErr *api.HTTPError
			var networkErr *url.Error
			if errors.As(err, &networkErr) || errors.As(err, &httpErr) && httpErr.StatusCode >= 500 {
				if logErr := s.log.Warnf("Temporary authorization request failure: %v; retrying", err); logErr != nil {
					return logErr
				}
				continue
			}
			return fmt.Errorf("poll device authorization: %w", err)
		}
		var result struct {
			Status   string `json:"status"`
			Token    string `json:"token"`
			Interval *int64 `json:"interval"`
		}
		if err := json.Unmarshal(data, &result); err != nil {
			return fmt.Errorf("parse authorization response: %w", err)
		}
		switch result.Status {
		case "pending", "slow_down":
			if result.Interval == nil {
				if result.Status == "slow_down" {
					return fmt.Errorf("slow_down response is missing an interval")
				}
				continue
			}
			next, err := seconds(*result.Interval)
			if err != nil || result.Status == "slow_down" && next < interval {
				return fmt.Errorf("invalid authorization polling interval")
			}
			interval = next
		case "approved":
			if strings.TrimSpace(result.Token) == "" {
				return fmt.Errorf("authorization response is missing a token")
			}
			if err := s.saveToken(result.Token); err != nil {
				return fmt.Errorf("authorization succeeded but the token could not be saved; retry login: %w", err)
			}
			return s.log.Successf("Login successful")
		case "denied":
			return fmt.Errorf("authorization was denied")
		case "expired":
			return fmt.Errorf("authorization expired; retry login")
		default:
			return fmt.Errorf("authorization returned an unknown status")
		}
	}
}

func (s *Service) saveToken(token string) error {
	if err := utils.UpdateAuthConfig(s.config, token, s.projectID); err != nil {
		return err
	}
	s.config.Token = token
	s.config.ProjectID = s.projectID
	return nil
}

func isExpiredSession(err error) bool {
	if errors.Is(err, api.ErrNoContent) {
		return true
	}
	var httpErr *api.HTTPError
	return errors.As(err, &httpErr) && (httpErr.StatusCode == http.StatusUnauthorized || httpErr.StatusCode == 461)
}

func seconds(value int64) (time.Duration, error) {
	if value <= 0 || value > int64((time.Duration(1<<63-1))/time.Second) {
		return 0, fmt.Errorf("invalid duration")
	}
	return time.Duration(value) * time.Second, nil
}

func pollDeadlineError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("authorization cancelled: %w", err)
	}
	return fmt.Errorf("authorization timed out; retry login")
}

func openBrowser(ctx context.Context, page string) error {
	var name string
	var args []string
	switch runtime.GOOS {
	case "windows":
		name, args = "rundll32.exe", []string{"url.dll,FileProtocolHandler", page}
	case "darwin":
		name, args = "open", []string{page}
	case "linux":
		name, args = "xdg-open", []string{page}
	default:
		return fmt.Errorf("automatic browser opening is not supported on %s", runtime.GOOS)
	}
	openCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := exec.CommandContext(openCtx, name, args...).Run(); err != nil {
		return fmt.Errorf("open browser: %w", err)
	}
	return nil
}
