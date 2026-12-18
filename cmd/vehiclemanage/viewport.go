package vehiclemanage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"

	"simone-cli/cmd/apicommands"
	"simone-cli/internal/errs"
	"simone-cli/internal/output"
)

type viewportPage struct {
	Type      string `json:"type"`
	VehicleID string `json:"vehicleId"`
	MimeType  string `json:"mimeType"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Path      string `json:"path,omitempty"`
}

func captureVehicleViewport(ctx context.Context, action string, params json.RawMessage, vehicleID string) (vehicleEditResult, error) {
	client, config, err := apicommands.ConfiguredClient()
	if err != nil {
		return vehicleEditResult{}, err
	}
	response, err := client.CaptureUIViewport(ctx, action, params, config.Token, config.ProjectID)
	if err != nil {
		return vehicleEditResult{}, err
	}
	dispatch, err := decodeUIDispatchResult(response.Summary)
	if err != nil {
		return vehicleEditResult{}, err
	}
	if (dispatch.Status != "completed" && dispatch.Status != "no-online-page") ||
		len(dispatch.Results) != 0 || (dispatch.Succeeded == 1) != (len(response.PNG) > 0) {
		return vehicleEditResult{}, errs.New(errs.InvalidUIResponse, "UI server returned inconsistent viewport results")
	}
	if err := dispatch.executionError(); err != nil {
		return vehicleEditResult{}, err
	}
	if dispatch.Succeeded > 1 {
		return vehicleEditResult{}, errs.New(errs.UIMultipleViewportPages,
			"Multiple pages returned screenshots. Keep only the intended vehicle editor open and retry.")
	}
	page, err := saveViewportPNG(response.PNG, vehicleID)
	if err != nil {
		return vehicleEditResult{}, err
	}
	dispatch.Results = []json.RawMessage{page}
	return vehicleEditResult{
		State:            output.State{Type: viewportCapture},
		uiDispatchResult: dispatch,
		VehicleID:        vehicleID,
	}, nil
}

func saveViewportPNG(frame []byte, vehicleID string) (json.RawMessage, error) {
	config, err := png.DecodeConfig(bytes.NewReader(frame))
	if err != nil || config.Width < 1 || config.Width > 1280 || config.Height < 1 || config.Height > 1280 {
		return nil, errs.New(errs.InvalidUIResponse, "UI server returned a PNG with invalid viewport dimensions")
	}
	if _, err := png.Decode(bytes.NewReader(frame)); err != nil {
		return nil, errs.Wrap(fmt.Errorf("decode viewport PNG: %w", err), errs.InvalidUIResponse)
	}
	dir, err := os.MkdirTemp("", "simone-viewport-")
	if err != nil {
		return nil, fmt.Errorf("create viewport output directory: %w", err)
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(dir)
		}
	}()
	page := viewportPage{
		Type: string(viewportCapture), VehicleID: vehicleID, MimeType: "image/png",
		Width: config.Width, Height: config.Height, Path: filepath.Join(dir, "viewport.png"),
	}
	raw, err := json.Marshal(page)
	if err != nil {
		return nil, fmt.Errorf("encode viewport file result: %w", err)
	}
	if err := os.WriteFile(page.Path, frame, 0600); err != nil {
		return nil, fmt.Errorf("write viewport image: %w", err)
	}
	complete = true
	return raw, nil
}
