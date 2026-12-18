package vehiclemanage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"simone-cli/cmd/apicommands"
	commandschema "simone-cli/cmd/schema"
	"simone-cli/internal/api"
	"simone-cli/internal/errs"
	"simone-cli/internal/output"
	"simone-cli/internal/schema"
	"simone-cli/internal/utils"

	"github.com/spf13/cobra"
)

const (
	editorOpening       output.StateType = "editor_opening"
	editorState         output.StateType = "editor_state"
	editorStateTooLarge output.StateType = "editor_state_too_large"
	liveCamera          output.StateType = "camera"
	cameraUpdated       output.StateType = "camera_updated"
	draftUpdated        output.StateType = "draft_updated"
	viewportCapture     output.StateType = "viewport_capture"
	sensorSet           output.StateType = "sensor_set"
	sensorIDRequired    output.StateType = "sensor_instance_required"
	vehicleRenamed      output.StateType = "renamed"
	vehicleSaved        output.StateType = "saved"
	editorExited        output.StateType = "exited"
)

type vehicleEditOperation struct {
	name   string
	action string
	state  output.StateType
}

var vehicleEditOperations = []vehicleEditOperation{
	{"open", "vehicleEditOpen", editorOpening},
	{"set-camera", "vehicleEditSetCamera", cameraUpdated},
	{"get-camera", "vehicleEditGetCamera", liveCamera},
	{"get-state", "vehicleEditGetState", editorState},
	{"capture-viewport", "vehicleEditCaptureViewport", viewportCapture},
	{"set-sensor", "vehicleEditSetSensor", sensorSet},
	{"replace-sensor", "vehicleEditReplaceSensor", draftUpdated},
	{"replace-dynamics", "vehicleEditReplaceDynamics", draftUpdated},
	{"rename", "vehicleEditRename", vehicleRenamed},
	{"save", "vehicleEditSave", vehicleSaved},
	{"exit", "vehicleEditExit", editorExited},
}

type vehicleEditParam struct {
	name, flag, help string
}

var vehicleEditParams = []vehicleEditParam{
	{"vehicleId", "vehicle-id", "vehicle ID"},
	{"view", "view", "camera preset: perspective, top, left, right, front, back"},
	{"alphaDeg", "alpha-deg", "perspective orbit azimuth in degrees"},
	{"betaDeg", "beta-deg", "perspective orbit polar angle in degrees"},
	{"radius", "radius", "perspective distance from the target"},
	{"orthoHeight", "ortho-height", "orthographic vertical span"},
	{"sensorId", "sensor-id", "installed sensor instance ID (use to disambiguate matching sensors)"},
	{"presetId", "preset-id", "preset ID"},
	{"name", "name", "new vehicle name"},
	{"offset", "offset", "resource offset from the previous page's pagination.nextOffset"},
	{"discardChanges", "discard", "explicitly discard unsaved changes when exiting"},
}

func NewEditorCommand(catalog *api.Catalog) (*cobra.Command, error) {
	return newEditorCommand(catalog, utils.OpenBrowser)
}

func newEditorCommand(catalog *api.Catalog, openBrowser func(context.Context, string) error) (*cobra.Command, error) {
	definition, ok := catalog.Get("ui")
	if !ok {
		return nil, fmt.Errorf("vehicle editor requires API definition ui")
	}
	actions, err := commandschema.LoadUIActions()
	if err != nil {
		return nil, err
	}
	group := &cobra.Command{Use: "vehicleedit", Short: "Open and operate the SimOne vehicle editor"}
	for _, operation := range vehicleEditOperations {
		action, ok := actions[operation.action]
		if !ok || action.Params == nil {
			return nil, fmt.Errorf("UI action %q is missing its parameters", operation.action)
		}
		command, err := newVehicleEditCommand(definition, operation, action, openBrowser)
		if err != nil {
			return nil, fmt.Errorf("register ui vehicleedit %s: %w", operation.name, err)
		}
		group.AddCommand(command)
	}
	return group, nil
}

type vehicleEditFlag struct {
	vehicleEditParam
	kind     string
	required bool
}

func newVehicleEditCommand(definition api.Definition, operation vehicleEditOperation, action commandschema.UIAction, openBrowser func(context.Context, string) error) (*cobra.Command, error) {
	var input schema.Node
	if err := json.Unmarshal(action.Params.Schema, &input); err != nil {
		return nil, fmt.Errorf("decode params schema: %w", err)
	}
	required := make(map[string]bool)
	for _, name := range input.Required {
		required[name] = true
	}
	if !required["vehicleId"] {
		return nil, fmt.Errorf("vehicleId must be required in the params schema")
	}

	var format output.Format
	var flags []vehicleEditFlag
	description := action.Description
	if operation.state == editorOpening {
		description = "Open the vehicle editor in the local default browser"
	}
	cmd := &cobra.Command{
		Use:    operation.name,
		Short:  description,
		Args:   cobra.NoArgs,
		Hidden: operation.action == "vehicleEditReplaceSensor",
		RunE: func(cmd *cobra.Command, _ []string) error {
			params, err := readVehicleEditParams(cmd, flags)
			if err != nil {
				return errs.Wrap(err, errs.InvalidArgument)
			}
			if operation.state == cameraUpdated {
				if err := validateCameraChange(params); err != nil {
					return errs.Wrap(err, errs.InvalidArgument)
				}
			}
			body, err := json.Marshal(params)
			if err != nil {
				return errs.Wrap(fmt.Errorf("encode vehicle editor params: %w", err), errs.InvalidArgument)
			}
			if err := schema.ValidateBody(body, action.Params.Schema); err != nil {
				return errs.Wrap(err, errs.InvalidArgument)
			}

			vehicleID, ok := params["vehicleId"].(string)
			if !ok {
				return errs.New(errs.InvalidArgument, "--vehicle-id must be a string")
			}
			var result any
			switch operation.state {
			case editorOpening:
				result, err = openVehicleEditor(cmd.Context(), vehicleID, openBrowser)
			case viewportCapture:
				result, err = captureVehicleViewport(cmd.Context(), operation.action, body, vehicleID)
			default:
				var response *api.Response
				response, err = apicommands.Execute(cmd.Context(), definition, map[string]string{"action": operation.action, "params": string(body)})
				if err == nil {
					result, err = readVehicleEditResult(response.Data, operation.state, vehicleID)
				}
			}
			if err != nil {
				return classifyVehicleEditError(err)
			}
			if format.IsJSON() {
				return format.WriteResult(cmd, result)
			}
			encoder := json.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent("", "  ")
			return encoder.Encode(result)
		},
	}

	for _, param := range vehicleEditParams {
		property, ok := input.Properties[param.name]
		if !ok {
			continue
		}
		if len(property.Type) != 1 {
			return nil, fmt.Errorf("expected a single schema type for %s", param.name)
		}
		flag := vehicleEditFlag{vehicleEditParam: param, kind: property.Type[0], required: required[param.name]}
		usage := param.help
		if flag.required {
			usage += " (required)"
		}
		switch flag.kind {
		case "string":
			cmd.Flags().String(param.flag, "", usage)
		case "number":
			cmd.Flags().Float64(param.flag, 0, usage)
		case "integer":
			cmd.Flags().Int64(param.flag, 0, usage)
		case "boolean":
			cmd.Flags().Bool(param.flag, false, usage)
		default:
			return nil, fmt.Errorf("unsupported schema type %q for %s", flag.kind, param.name)
		}
		flags = append(flags, flag)
	}
	if len(flags) != len(input.Properties) {
		return nil, fmt.Errorf("one or more schema fields have no CLI flag")
	}
	format.Bind(cmd)
	return cmd, nil
}

func readVehicleEditParams(cmd *cobra.Command, flags []vehicleEditFlag) (map[string]any, error) {
	params := make(map[string]any, len(flags))
	for _, flag := range flags {
		if !cmd.Flags().Changed(flag.flag) {
			if flag.required {
				return nil, fmt.Errorf("--%s is required", flag.flag)
			}
			continue
		}
		switch flag.kind {
		case "number":
			value, err := cmd.Flags().GetFloat64(flag.flag)
			if err != nil {
				return nil, err
			}
			params[flag.name] = value
		case "integer":
			value, err := cmd.Flags().GetInt64(flag.flag)
			if err != nil {
				return nil, err
			}
			params[flag.name] = value
		case "boolean":
			value, err := cmd.Flags().GetBool(flag.flag)
			if err != nil {
				return nil, err
			}
			params[flag.name] = value
		case "string":
			value, err := cmd.Flags().GetString(flag.flag)
			if err != nil {
				return nil, err
			}
			if flag.name == "name" {
				value = strings.TrimSpace(value)
			}
			params[flag.name] = value
		}
	}
	return params, nil
}

func validateCameraChange(params map[string]any) error {
	if len(params) == 1 {
		return fmt.Errorf("provide at least one of --view, --alpha-deg, --beta-deg, --radius, or --ortho-height")
	}
	view, hasView := params["view"].(string)
	ortho := params["orthoHeight"] != nil
	perspective := params["alphaDeg"] != nil || params["betaDeg"] != nil || params["radius"] != nil
	if ortho && (perspective || view == "perspective") {
		return fmt.Errorf("--ortho-height requires an orthographic view")
	}
	if perspective && hasView && view != "perspective" {
		return fmt.Errorf("--alpha-deg, --beta-deg and --radius require the perspective view")
	}
	return nil
}

func classifyVehicleEditError(err error) error {
	var httpErr *api.HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case http.StatusConflict:
			return errs.Wrap(err, errs.UIActionInProgress)
		case http.StatusUnauthorized:
			return errs.Wrap(err, errs.SessionInvalid)
		case api.StatusSessionExpired:
			return errs.Wrap(err, errs.TokenExpired)
		}
	}
	return err
}

type uiDispatchResult struct {
	Status      string            `json:"status"`
	RequestID   string            `json:"requestId"`
	Delivered   int               `json:"delivered"`
	Succeeded   int               `json:"succeeded"`
	Failed      int               `json:"failed"`
	Unconfirmed int               `json:"unconfirmed"`
	Results     []json.RawMessage `json:"results,omitempty"`
	Selection   json.RawMessage   `json:"selection,omitempty"`
}

type vehicleEditResult struct {
	output.State
	uiDispatchResult
	VehicleID string `json:"vehicleId"`
	Prompt    string `json:"prompt,omitempty"`
}

func decodeUIDispatchResult(raw json.RawMessage) (uiDispatchResult, error) {
	var dispatch uiDispatchResult
	if err := json.Unmarshal(raw, &dispatch); err != nil {
		return uiDispatchResult{}, errs.Wrap(fmt.Errorf("decode UI result: %w", err), errs.InvalidUIResponse)
	}
	if !dispatch.valid() {
		return uiDispatchResult{}, errs.New(errs.InvalidUIResponse, "UI server returned an invalid dispatch result")
	}
	return dispatch, nil
}

func (dispatch uiDispatchResult) valid() bool {
	if dispatch.RequestID == "" || dispatch.Succeeded < 0 || dispatch.Failed < 0 || dispatch.Unconfirmed < 0 ||
		dispatch.Succeeded > dispatch.Delivered || dispatch.Failed > dispatch.Delivered-dispatch.Succeeded ||
		len(dispatch.Results) > dispatch.Succeeded {
		return false
	}
	if dispatch.Status == "selection-required" {
		return dispatch.Delivered == 1 && dispatch.Succeeded == 0 && dispatch.Failed == 0 && dispatch.Unconfirmed == 0 &&
			len(dispatch.Selection) > 0
	}
	if len(dispatch.Selection) != 0 || dispatch.Unconfirmed != dispatch.Delivered-dispatch.Succeeded-dispatch.Failed {
		return false
	}
	switch dispatch.Status {
	case "completed":
		return dispatch.Delivered > 0
	case "no-online-page", "no-editor-target", "multiple-editor-targets", "editor-target-unconfirmed":
		return dispatch.Delivered == 0
	}
	return false
}

func (dispatch uiDispatchResult) executionError() error {
	switch dispatch.Status {
	case "no-online-page":
		return errs.New(errs.UINoOnlinePage, "No online SimOne page for the current account and environment")
	case "no-editor-target":
		return errs.New(errs.UINoEditorTarget, "No matching vehicle editor is ready. Open the intended vehicle and retry.")
	case "multiple-editor-targets":
		return errs.New(errs.UIMultipleEditorPages, "More than one page is editing this vehicle. No write was sent; keep only the intended editor open.")
	case "editor-target-unconfirmed":
		return errs.New(errs.UIEditorTargetUnconfirmed, "Could not verify a unique vehicle editor. No write was sent; check the open Web pages and their versions.")
	}
	if dispatch.Succeeded == 0 {
		if dispatch.Unconfirmed > 0 {
			return errs.New(errs.UIActionUnconfirmed,
				fmt.Sprintf("No page acknowledged execution; check the Web editor before retrying (request %s)", dispatch.RequestID))
		}
		return errs.New(errs.UIActionNotHandled,
			fmt.Sprintf("No page handled the action; check the vehicle, editor state, and arguments (request %s)", dispatch.RequestID))
	}
	return nil
}

func readVehicleEditResult(raw json.RawMessage, state output.StateType, vehicleID string) (vehicleEditResult, error) {
	dispatch, err := decodeUIDispatchResult(raw)
	if err != nil {
		return vehicleEditResult{}, err
	}
	result := vehicleEditResult{State: output.State{Type: state}, uiDispatchResult: dispatch, VehicleID: vehicleID}
	targetedWrite := state == vehicleRenamed || state == vehicleSaved || state == editorExited
	if !targetedWrite && dispatch.Status != "completed" && dispatch.Status != "no-online-page" {
		return vehicleEditResult{}, errs.New(errs.InvalidUIResponse, "UI server returned an unexpected editor write status")
	}
	if dispatch.Status == "selection-required" {
		return readVehicleEditSelection(result)
	}
	if targetedWrite && dispatch.Status == "completed" && dispatch.Delivered != 1 {
		return vehicleEditResult{}, errs.New(errs.InvalidUIResponse, "A vehicle editor write must be sent to exactly one page")
	}
	if err := dispatch.executionError(); err != nil {
		return vehicleEditResult{}, err
	}
	switch state {
	case sensorSet:
		return readSensorSetResult(result)
	case vehicleRenamed, vehicleSaved, editorExited:
		if len(dispatch.Results) != 1 {
			return vehicleEditResult{}, errs.New(errs.InvalidUIResponse, "A vehicle editor write must return exactly one page result")
		}
		var page struct {
			Type      output.StateType `json:"type"`
			VehicleID string           `json:"vehicleId"`
		}
		if err := json.Unmarshal(dispatch.Results[0], &page); err != nil || page.Type != state || page.VehicleID != vehicleID {
			return vehicleEditResult{}, errs.New(errs.InvalidUIResponse, "UI server did not confirm the requested vehicle editor operation")
		}
	case editorState, liveCamera:
		if len(dispatch.Results) == 0 || state == editorState && len(dispatch.Results) != dispatch.Succeeded {
			return vehicleEditResult{}, errs.New(errs.InvalidUIResponse,
				fmt.Sprintf("UI acknowledgement is missing page results; check the Web and server versions (request %s)", dispatch.RequestID))
		}
		for _, rawPage := range dispatch.Results {
			var page struct {
				Type      output.StateType `json:"type"`
				VehicleID string           `json:"vehicleId"`
			}
			if err := json.Unmarshal(rawPage, &page); err != nil || page.VehicleID != vehicleID {
				return vehicleEditResult{}, errs.New(errs.InvalidUIResponse,
					fmt.Sprintf("UI server returned an unexpected page result (request %s)", dispatch.RequestID))
			}
			if state == editorState && page.Type == editorStateTooLarge {
				return vehicleEditResult{}, errs.New(errs.InvalidUIResponse,
					fmt.Sprintf("A vehicle editor state entry is too large for the UI acknowledgement (request %s)", dispatch.RequestID))
			}
			if page.Type != state || state == editorState && !validEditorStatePage(rawPage) {
				return vehicleEditResult{}, errs.New(errs.InvalidUIResponse,
					fmt.Sprintf("UI server returned an unexpected page result (request %s)", dispatch.RequestID))
			}
		}
	}
	return result, nil
}

func readVehicleEditSelection(result vehicleEditResult) (vehicleEditResult, error) {
	var selection struct {
		Type      output.StateType `json:"type"`
		VehicleID string           `json:"vehicleId"`
		Reason    string           `json:"reason"`
		Options   []string         `json:"options"`
	}
	invalid := func() (vehicleEditResult, error) {
		return vehicleEditResult{}, errs.New(errs.InvalidUIResponse, "UI server returned an invalid vehicle editor decision")
	}
	if err := json.Unmarshal(result.Selection, &selection); err != nil ||
		selection.Type != output.StateSelectionRequired || selection.VehicleID != result.VehicleID {
		return invalid()
	}
	switch {
	case result.Type == editorExited && selection.Reason == "unsaved_changes":
		switch {
		case len(selection.Options) == 2 && selection.Options[0] == "save" && selection.Options[1] == "discard":
			result.Prompt = "Ask whether to save before exiting or discard. Run save and wait for saved before exiting, or use exit --discard only with explicit approval."
		case len(selection.Options) == 1 && selection.Options[0] == "discard":
			result.Prompt = "There are unsaved changes that cannot be saved in place. Stay in the editor or explicitly discard with --discard."
		default:
			return invalid()
		}
	case result.Type == vehicleSaved && selection.Reason == "save_conflict":
		result.Prompt = "The saved vehicle changed since this draft was opened. Nothing was overwritten."
	case result.Type == vehicleSaved && selection.Reason == "save_as_required":
		result.Prompt = "This draft requires Save As. No existing vehicle was overwritten and no copy was created."
	case result.Type == vehicleRenamed && selection.Reason == "duplicate_name":
		result.Prompt = "This vehicle name is already in use. Choose another name."
	default:
		return invalid()
	}
	result.Type = output.StateSelectionRequired
	return result, nil
}

func readSensorSetResult(result vehicleEditResult) (vehicleEditResult, error) {
	invalid := func() (vehicleEditResult, error) {
		return vehicleEditResult{}, errs.New(errs.InvalidUIResponse,
			fmt.Sprintf("UI acknowledgement is missing a valid sensor set result (request %s)", result.RequestID))
	}
	if len(result.Results) != result.Succeeded {
		return invalid()
	}
	result.Type = draftUpdated
	var pendingConfirmation, needsID bool
	for _, raw := range result.Results {
		var page struct {
			Type      output.StateType `json:"type"`
			VehicleID string           `json:"vehicleId"`
			SensorID  string           `json:"sensorId"`
			Operation string           `json:"operation"`
			Matches   int              `json:"matches"`
		}
		if err := json.Unmarshal(raw, &page); err != nil || page.VehicleID != result.VehicleID {
			return invalid()
		}
		switch page.Type {
		case draftUpdated:
			if page.SensorID == "" || page.Operation != "added" && page.Operation != "replaced" {
				return invalid()
			}
		case output.StateSelectionRequired:
			pendingConfirmation = true
		case sensorIDRequired:
			if page.Matches < 2 {
				return invalid()
			}
			needsID = true
		default:
			return invalid()
		}
	}
	if pendingConfirmation {
		result.Type = output.StateSelectionRequired
		result.Prompt = "Confirm adding the sensor in the intended Web vehicle editor."
	} else if needsID {
		result.Type = sensorIDRequired
		result.Prompt = "More than one matching sensor is installed. Read get-state and specify --sensor-id."
	}
	return result, nil
}

func validEditorStatePage(raw json.RawMessage) bool {
	var page struct {
		Installed struct {
			Model struct {
				ID string `json:"id"`
			} `json:"model"`
			Sensors  []json.RawMessage `json:"sensors"`
			Dynamics json.RawMessage   `json:"dynamics"`
		} `json:"installed"`
		Available struct {
			Models          []json.RawMessage `json:"models"`
			SensorPresets   []json.RawMessage `json:"sensorPresets"`
			DynamicsPresets []json.RawMessage `json:"dynamicsPresets"`
		} `json:"available"`
		Pagination struct {
			Offset     *int64 `json:"offset"`
			NextOffset *int64 `json:"nextOffset"`
			Total      *int64 `json:"total"`
		} `json:"pagination"`
	}
	if err := json.Unmarshal(raw, &page); err != nil ||
		page.Installed.Model.ID == "" || page.Installed.Sensors == nil ||
		page.Available.Models == nil || page.Available.SensorPresets == nil || page.Available.DynamicsPresets == nil ||
		page.Pagination.Offset == nil || page.Pagination.NextOffset == nil || page.Pagination.Total == nil {
		return false
	}
	var dynamics *struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(page.Installed.Dynamics, &dynamics); err != nil || dynamics != nil && dynamics.Type == "" {
		return false
	}
	offset, nextOffset, total := *page.Pagination.Offset, *page.Pagination.NextOffset, *page.Pagination.Total
	rows := len(page.Installed.Sensors) + len(page.Available.Models) + len(page.Available.SensorPresets) + len(page.Available.DynamicsPresets)
	return offset >= 0 && offset <= nextOffset && nextOffset <= total &&
		nextOffset-offset == int64(rows) && (rows > 0 || nextOffset == total)
}
