package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"simone-cli/internal/errs"
	"simone-cli/internal/schema"
	"simone-cli/internal/utils"
)

type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
}

type HTTPError struct {
	StatusCode   int
	BusinessCode *int
}

type BusinessError struct {
	Code int
}

type Response struct {
	Raw             json.RawMessage
	Data            json.RawMessage
	AppliedDefaults map[string]string
}

type responseKind uint8

const (
	responseCode responseKind = iota
	responseCodeOrSuccess
	responseObject
)

const StatusSessionExpired = 461

var ErrTokenMissing = errs.New(errs.TokenMissing, "authorization token is required in configuration")
var ErrNoContent = errors.New("server returned no content")
var ErrUnsuccessful = errors.New("server reported an unsuccessful request")

func (e *HTTPError) Error() string {
	if e.BusinessCode != nil && *e.BusinessCode != 0 {
		return fmt.Sprintf("server returned HTTP %d (business error %d)", e.StatusCode, *e.BusinessCode)
	}
	return fmt.Sprintf("server returned HTTP %d", e.StatusCode)
}

func (e *BusinessError) Error() string {
	return fmt.Sprintf("server returned business error %d", e.Code)
}

func (e *HTTPError) UpstreamCode() int {
	if e.BusinessCode != nil {
		return *e.BusinessCode
	}
	return 0
}

func (e *BusinessError) UpstreamCode() int { return e.Code }

func NewClient(serverURL string, httpClient *http.Client) (*Client, error) {
	baseURL, err := utils.ParseServerURL(serverURL)
	if err != nil {
		return nil, err
	}

	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	client := *httpClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &Client{baseURL: baseURL, httpClient: &client}, nil
}

func (c *Client) Execute(ctx context.Context, definition Definition, inputs map[string]string, token, projectID string) (*Response, error) {
	if err := validateDefinition(definition); err != nil {
		return nil, fmt.Errorf("invalid API definition: %w", err)
	}
	requiresAuth := *definition.RequiresAuth
	if requiresAuth {
		if strings.TrimSpace(token) == "" {
			return nil, ErrTokenMissing
		}
		if strings.TrimSpace(projectID) == "" {
			return nil, fmt.Errorf("projectId is required in configuration")
		}
	}
	for _, name := range definition.InputSchema.Required {
		if _, ok := inputs[name]; !ok {
			return nil, fmt.Errorf("required input %q is missing", name)
		}
	}

	headers := make(http.Header)
	if requiresAuth {
		headers.Set("Authorization", token)
		headers.Set("projectId", projectID)
	}
	query := make(url.Values)
	for name, value := range definition.fixedQuery {
		query.Set(name, value)
	}
	body := make(map[string]any)
	var jsonBody []byte
	segments := strings.Split(definition.Path, "/")
	names := make([]string, 0, len(inputs))
	for name := range inputs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		raw := inputs[name]
		property, ok := definition.InputSchema.Properties[name]
		if !ok {
			return nil, fmt.Errorf("unknown input %q", name)
		}
		if property.Location == "body-json" {
			jsonBody = bytes.TrimSpace([]byte(raw))
			if len(jsonBody) == 0 || jsonBody[0] != '{' || !json.Valid(jsonBody) {
				return nil, fmt.Errorf("invalid input %q: must be a JSON object", name)
			}
			if err := schema.ValidateBody(jsonBody, property.BodySchema); err != nil {
				return nil, fmt.Errorf("invalid input %q: %w", name, err)
			}
			continue
		}
		value, err := property.ParseValue(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid input %q: %w", name, err)
		}
		switch property.Location {
		case "local":
			return nil, fmt.Errorf("input %q must be handled locally by the command", name)
		case "header":
			headers.Set(property.Name, raw)
		case "query":
			if values, ok := value.([]string); ok {
				for _, item := range values {
					query.Add(property.Name, item)
				}
			} else {
				query.Set(property.Name, raw)
			}
		case "path":
			if raw == "." || raw == ".." {
				return nil, fmt.Errorf("invalid path input %q", name)
			}
			for i, segment := range segments {
				if segment == "{"+property.Name+"}" {
					segments[i] = url.PathEscape(raw)
				}
			}
		case "body":
			body[property.Name] = value
		}
	}
	appliedDefaults := make(map[string]string)
	for name, value := range definition.defaultQuery {
		if !query.Has(name) {
			query.Set(name, value)
			appliedDefaults[name] = value
		}
	}

	var requestBody io.Reader
	if len(jsonBody) != 0 {
		requestBody = bytes.NewReader(jsonBody)
		headers.Set("Content-Type", "application/json")
	} else if len(body) != 0 || definition.BodyRequired {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode request body: %w", err)
		}
		requestBody = bytes.NewReader(data)
		headers.Set("Content-Type", "application/json")
	}
	result, err := c.doJSON(ctx, definition.Method, strings.Join(segments, "/"), query, headers, requestBody)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", definition.Name, err)
	}
	response, err := decodeResponse(result, definition.responseKind)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", definition.Name, err)
	}
	response.AppliedDefaults = appliedDefaults
	return response, nil
}

func decodeResponse(raw json.RawMessage, kind responseKind) (*Response, error) {
	if kind == responseObject {
		return decodeObjectResponse(raw)
	}
	var envelope struct {
		Code    *int            `json:"code"`
		Success *bool           `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("invalid API response envelope")
	}
	switch kind {
	case responseCode:
		if envelope.Code == nil {
			return nil, fmt.Errorf("API response is missing code")
		}
		if *envelope.Code != 0 {
			return nil, &BusinessError{Code: *envelope.Code}
		}
	case responseCodeOrSuccess:
		if envelope.Code != nil && *envelope.Code != 0 {
			return nil, &BusinessError{Code: *envelope.Code}
		}
		if envelope.Success != nil && !*envelope.Success {
			return nil, ErrUnsuccessful
		}
		if envelope.Code == nil && envelope.Success == nil {
			return nil, fmt.Errorf("API response is missing code and success")
		}
		if envelope.Success == nil && len(envelope.Data) == 0 {
			return nil, fmt.Errorf("API response is missing data")
		}
	default:
		return nil, fmt.Errorf("unsupported API response format")
	}
	return &Response{Raw: raw, Data: envelope.Data}, nil
}

func decodeObjectResponse(raw json.RawMessage) (*Response, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, fmt.Errorf("API response must be a JSON object")
	}
	if value, ok := object["code"]; ok {
		var code *int
		if err := json.Unmarshal(value, &code); err != nil || code == nil {
			return nil, fmt.Errorf("API response code must be an integer")
		}
		if *code != 0 {
			return nil, &BusinessError{Code: *code}
		}
	}
	if value, ok := object["success"]; ok {
		var success *bool
		if err := json.Unmarshal(value, &success); err != nil || success == nil {
			return nil, fmt.Errorf("API response success must be a boolean")
		}
		if !*success {
			return nil, ErrUnsuccessful
		}
	}
	if data, ok := object["data"]; ok {
		if trimmed := bytes.TrimSpace(data); len(trimmed) == 0 || trimmed[0] != '{' {
			return nil, fmt.Errorf("API response data must be a JSON object")
		}
		return &Response{Raw: raw, Data: data}, nil
	}
	if _, ok := object["code"]; ok {
		return nil, fmt.Errorf("API response is missing data")
	}
	return &Response{Raw: raw, Data: raw}, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, query url.Values, headers http.Header, body io.Reader) (json.RawMessage, error) {
	endpoint := c.baseURL.JoinPath(path)
	endpoint.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header = headers.Clone()
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, transportError(fmt.Errorf("send request: %w", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, responseError(resp)
	}
	if resp.StatusCode == http.StatusNoContent {
		return nil, ErrNoContent
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, transportError(fmt.Errorf("read response: %w", err))
	}
	if !json.Valid(data) {
		return nil, fmt.Errorf("invalid JSON response")
	}
	return json.RawMessage(data), nil
}

func responseError(resp *http.Response) error {
	httpErr := &HTTPError{StatusCode: resp.StatusCode}
	var err error = httpErr
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 64*1024+1))
	if readErr != nil {
		err = errors.Join(httpErr, fmt.Errorf("read error response: %w", readErr))
	} else if len(body) <= 64*1024 {
		var envelope struct {
			Code *int `json:"code"`
		}
		if json.Unmarshal(body, &envelope) == nil {
			httpErr.BusinessCode = envelope.Code
		}
	}
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return errs.Wrap(err, errs.ServiceUnavailable)
	}
	return err
}

func transportError(err error) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	var timeout net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout() {
		return errs.Wrap(err, errs.NetworkTimeout)
	}
	return errs.Wrap(err, errs.NetworkRequestFailed)
}
