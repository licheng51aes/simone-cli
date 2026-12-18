package vehicleassetlib

import (
	"encoding/json"
	"strings"
)

type commonFields struct {
	ID             string  `json:"id"`
	Name           *string `json:"name"`
	BuiltIn        bool    `json:"builtIn"`
	Notes          string  `json:"notes,omitempty"`
	CreateUsername string  `json:"createUsername,omitempty"`
	CreateTime     *int64  `json:"createTime,omitempty"`
	UpdateTime     *int64  `json:"updateTime,omitempty"`
}

type assetRecord struct {
	commonFields
	Category     string      `json:"category"`
	Root         string      `json:"root"`
	Thumbnail    string      `json:"thumbnail"`
	VehicleType  string      `json:"vehicleType"`
	Dimensions   *dimensions `json:"dimensions"`
	DynamicsID   string      `json:"dynamicsId"`
	ClassID      string      `json:"classId"`
	Type         string      `json:"type"`
	Vendor       string      `json:"vendor"`
	CreateUserID string      `json:"createUserId"`
	UserID       string      `json:"userId"`
	Params       struct {
		ParamsDesc       string       `json:"paramsDesc"`
		VehicleType      string       `json:"VehicleType"`
		Vendor           string       `json:"vendor"`
		Frequency        *json.Number `json:"frequency"`
		DetectionRange   *json.Number `json:"detectionRange"`
		ResolutionWidth  *json.Number `json:"resolutionWidth"`
		ResolutionHeight *json.Number `json:"resolutionHeight"`
		HorizontalFOV    *json.Number `json:"horizontalFOV"`
		Channel          *json.Number `json:"channel"`
		TransmitPower    *json.Number `json:"transmitPower"`
		NoiseFactor      *json.Number `json:"noiseFactor"`
		Transmission     struct {
			PowertrainModel string `json:"PowertrainModel"`
		} `json:"Transmission"`
	} `json:"params"`
}

func (row assetRecord) sortTime() int64 {
	if row.UpdateTime != nil && *row.UpdateTime != 0 {
		return *row.UpdateTime
	}
	if row.CreateTime != nil {
		return *row.CreateTime
	}
	return 0
}

type rowBase struct {
	commonFields
	CreatorID string `json:"creatorId,omitempty"`
}

func (row assetRecord) base() rowBase {
	base := rowBase{commonFields: row.commonFields, CreatorID: row.CreateUserID}
	if base.CreatorID == "" {
		base.CreatorID = row.UserID
	}
	if base.Notes == "" {
		base.Notes = row.Params.ParamsDesc
	}
	return base
}

type dimensions struct {
	Length *float64 `json:"length,omitempty"`
	Width  *float64 `json:"width,omitempty"`
	Height *float64 `json:"height,omitempty"`
}

type modelRow struct {
	rowBase
	Category    string      `json:"category,omitempty"`
	VehicleType string      `json:"vehicleType,omitempty"`
	Dimensions  *dimensions `json:"dimensions,omitempty"`
	DynamicsID  string      `json:"dynamicsId,omitempty"`
	Thumbnail   string      `json:"thumbnail,omitempty"`
}

func projectModel(row assetRecord) modelRow {
	model := modelRow{
		rowBase: row.base(), Category: row.Category, VehicleType: row.VehicleType,
		Dimensions: row.Dimensions, DynamicsID: row.DynamicsID, Thumbnail: row.Thumbnail,
	}
	if model.VehicleType == "" {
		switch {
		case row.Category == "Bike" || row.Category == "Pedestrian":
			model.VehicleType = row.Category
		case row.DynamicsID == "bike":
			model.VehicleType = "Bike"
		default:
			model.VehicleType = legacyVehicleType(row.DynamicsID)
		}
	}
	if model.Thumbnail != "" && !strings.HasPrefix(model.Thumbnail, "/") && !strings.Contains(model.Thumbnail, ":") {
		model.Thumbnail = row.Root + model.Thumbnail
	}
	return model
}

type numberPair struct {
	Width  json.Number `json:"width"`
	Height json.Number `json:"height"`
}

type sensorRow struct {
	rowBase
	Category         string       `json:"category"`
	ClassID          string       `json:"classId,omitempty"`
	TargetSensorType string       `json:"targetSensorType,omitempty"`
	Vendor           string       `json:"vendor,omitempty"`
	Frequency        *json.Number `json:"frequency,omitempty"`
	DetectionRange   *json.Number `json:"detectionRange,omitempty"`
	Resolution       *numberPair  `json:"resolution,omitempty"`
	HorizontalFOV    *json.Number `json:"horizontalFOV,omitempty"`
	Channel          *json.Number `json:"channel,omitempty"`
	TransmitPower    *json.Number `json:"transmitPower,omitempty"`
	NoiseFactor      *json.Number `json:"noiseFactor,omitempty"`
	AngleResolution  *numberPair  `json:"angleResolution,omitempty"`
}

func projectSensor(row assetRecord) sensorRow {
	params := row.Params
	sensor := sensorRow{
		rowBase: row.base(), Category: row.Category, ClassID: row.ClassID, Vendor: row.Vendor,
		Frequency: params.Frequency, DetectionRange: params.DetectionRange,
	}
	if sensor.Vendor == "" {
		sensor.Vendor = params.Vendor
	}
	switch row.Category {
	case "perfectsensor":
		sensor.TargetSensorType = row.ClassID
	case "camera":
		sensor.Resolution = pair(params.ResolutionWidth, params.ResolutionHeight)
		sensor.HorizontalFOV = params.HorizontalFOV
	case "lidar":
		sensor.Channel = params.Channel
	case "obu":
		sensor.TransmitPower = params.TransmitPower
		sensor.NoiseFactor = params.NoiseFactor
	case "ultrasonic_physical":
		sensor.AngleResolution = pair(params.ResolutionWidth, params.ResolutionHeight)
	}
	return sensor
}

func pair(width, height *json.Number) *numberPair {
	if width == nil || height == nil {
		return nil
	}
	return &numberPair{Width: *width, Height: *height}
}

type dynamicsRow struct {
	rowBase
	Type        string `json:"type,omitempty"`
	VehicleType string `json:"vehicleType,omitempty"`
	Powertrain  string `json:"powertrain,omitempty"`
}

func projectDynamics(row assetRecord) dynamicsRow {
	dynamics := dynamicsRow{
		rowBase: row.base(), Type: row.Type, VehicleType: row.Params.VehicleType,
		Powertrain: row.Params.Transmission.PowertrainModel,
	}
	if dynamics.VehicleType == "" {
		if row.Type == "srvehicle-external" {
			dynamics.VehicleType = "thirdParty"
		} else {
			dynamics.VehicleType = legacyVehicleType(row.Type)
		}
	}
	return dynamics
}

func legacyVehicleType(value string) string {
	switch value {
	case "srvehicles":
		return "Car"
	case "srvehicle-bus":
		return "Bus"
	case "srvehicle-truck":
		return "Truck"
	default:
		return ""
	}
}
