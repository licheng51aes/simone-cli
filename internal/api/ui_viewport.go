package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"simone-cli/internal/errs"
)

const (
	maxViewportFrameBytes = 8 * 1024 * 1024
	viewportResultHeader  = "X-Simone-Ui-Result"
)

type UIViewportResponse struct {
	Summary json.RawMessage
	PNG     []byte
}

func (c *Client) CaptureUIViewport(ctx context.Context, action string, params json.RawMessage, token, projectID string) (UIViewportResponse, error) {
	if strings.TrimSpace(token) == "" {
		return UIViewportResponse{}, ErrTokenMissing
	}
	if strings.TrimSpace(projectID) == "" {
		return UIViewportResponse{}, errs.New(errs.InvalidArgument, "projectId is required in configuration")
	}
	body, err := json.Marshal(struct {
		Action string          `json:"action"`
		Params json.RawMessage `json:"params"`
	}{action, params})
	if err != nil {
		return UIViewportResponse{}, fmt.Errorf("encode viewport request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL.JoinPath("/api-task/ui/actions").String(), bytes.NewReader(body))
	if err != nil {
		return UIViewportResponse{}, fmt.Errorf("create viewport request: %w", err)
	}
	req.Header.Set("Authorization", token)
	req.Header.Set("projectId", projectID)
	req.Header.Set("Accept", "image/png")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return UIViewportResponse{}, transportError(fmt.Errorf("request viewport capture: %w", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusUnprocessableEntity {
		return UIViewportResponse{}, responseError(resp)
	}
	result := UIViewportResponse{Summary: json.RawMessage(resp.Header.Get(viewportResultHeader))}
	if len(result.Summary) == 0 {
		return UIViewportResponse{}, errs.New(errs.InvalidUIResponse, "UI server did not return a viewport result; check the Web and server versions")
	}
	if resp.StatusCode == http.StatusUnprocessableEntity {
		return result, nil
	}
	mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || mediaType != "image/png" {
		return UIViewportResponse{}, errs.New(errs.InvalidUIResponse, "UI server did not return a viewport PNG; check the Web and server versions")
	}
	frame, err := io.ReadAll(io.LimitReader(resp.Body, maxViewportFrameBytes+1))
	if err != nil {
		return UIViewportResponse{}, transportError(fmt.Errorf("read viewport PNG: %w", err))
	}
	if len(frame) == 0 || len(frame) > maxViewportFrameBytes {
		return UIViewportResponse{}, errs.New(errs.InvalidUIResponse, "UI viewport PNG is empty or exceeds the transfer limit")
	}
	result.PNG = frame
	return result, nil
}
