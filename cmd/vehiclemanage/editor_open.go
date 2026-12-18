package vehiclemanage

import (
	"context"
	"fmt"

	"simone-cli/internal/errs"
	"simone-cli/internal/output"
	"simone-cli/internal/utils"
)

type vehicleEditorOpenResult struct {
	output.State
	VehicleID string `json:"vehicleId"`
	URL       string `json:"url"`
}

func openVehicleEditor(ctx context.Context, vehicleID string, openBrowser func(context.Context, string) error) (vehicleEditorOpenResult, error) {
	config, err := utils.GetRootConfig()
	if err != nil {
		return vehicleEditorOpenResult{}, err
	}
	serverURL, err := utils.ParseServerURL(config.ServerUrl)
	if err != nil {
		return vehicleEditorOpenResult{}, errs.Wrap(err, errs.InvalidServerURL)
	}

	page := serverURL.JoinPath("vehicleedit")
	query := page.Query()
	query.Set("id", vehicleID)
	// Agent opens must not automatically persist a legacy dynamics upgrade.
	query.Set("uiAction", "1")
	page.RawQuery = query.Encode()
	address := page.String()
	if err := openBrowser(ctx, address); err != nil {
		return vehicleEditorOpenResult{}, errs.Wrap(fmt.Errorf("could not launch the local browser: %w; open %s manually", err, address), errs.UIBrowserOpenFailed)
	}
	return vehicleEditorOpenResult{State: output.State{Type: editorOpening}, VehicleID: vehicleID, URL: address}, nil
}
