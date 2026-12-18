package taskmanage

import (
	"encoding/json"
	"math"
	"strings"
	"time"

	"simone-cli/internal/testlist"
)

// TaskServer bigint columns can be JSON integers (SQLite) or decimal strings (PostgreSQL).
type taskInteger int64

func (value *taskInteger) UnmarshalJSON(data []byte) error {
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return err
	}
	integer, err := number.Int64()
	if err != nil {
		return err
	}
	*value = taskInteger(integer)
	return nil
}

type taskData struct {
	ID                     string       `json:"id"`
	Name                   string       `json:"name"`
	CaseID                 string       `json:"caseId"`
	CaseName               string       `json:"caseName"`
	UserID                 string       `json:"userId"`
	UserName               string       `json:"userName"`
	Type                   string       `json:"type"`
	State                  string       `json:"state"`
	Key                    string       `json:"key"`
	RunState               string       `json:"runState"`
	Loading                bool         `json:"loading"`
	HasFinished            *bool        `json:"hasFinished"`
	Pass                   *bool        `json:"pass"`
	AbortState             string       `json:"abortState"`
	ExceptionState         string       `json:"exceptionState"`
	EvaluationReportStatus string       `json:"evaluationReportStatus"`
	TaskIDs                []string     `json:"taskIds"`
	FinishNumber           *taskInteger `json:"finishNumber"`
	PassNumber             *taskInteger `json:"passNumber"`
	TotalNumber            *taskInteger `json:"totalNumber"`
	StartTime              *taskInteger `json:"startTime"`
	EndTime                *taskInteger `json:"endTime"`
	CreateTime             *taskInteger `json:"createTime"`
	UpdateTime             *taskInteger `json:"updateTime"`
	CreateAt               *time.Time   `json:"createAt"`
	UpdateAt               *time.Time   `json:"updateAt"`
	TestPlanID             string       `json:"testPlanId"`
	TestPlan               *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Data struct {
			Type string `json:"type"`
		} `json:"data"`
	} `json:"testPlan"`
	VehicleID string `json:"vehicleId"`
	Case      *struct {
		ID       string             `json:"id"`
		Name     string             `json:"name"`
		Tags     []string           `json:"tags"`
		Vehicles []testlist.Vehicle `json:"vehicles"`
	} `json:"case"`
	Controller []struct {
		ID                string `json:"id"`
		ControllerName    string `json:"controllerName"`
		Name              string `json:"name"`
		AlgorithmID       string `json:"algorithmId"`
		VersionID         string `json:"versionId"`
		VehicleID         string `json:"vehicleId"`
		VehicleName       string `json:"vehicleName"`
		VehicleInstanceID string `json:"vehicleInstanceId"`
	} `json:"controller"`
	Record *struct {
		Duration float64 `json:"duration"`
	} `json:"record"`
	Standard []struct {
		ID string `json:"id"`
	} `json:"standard"`
}

type taskVehicle struct {
	testlist.Vehicle
	lookup bool
}

type listItem struct {
	ID                     string               `json:"id"`
	ParentID               *string              `json:"parentId"`
	Loading                bool                 `json:"loading,omitempty"`
	Name                   string               `json:"name,omitempty"`
	Type                   string               `json:"type,omitempty"`
	UserID                 string               `json:"userId,omitempty"`
	UserName               string               `json:"userName,omitempty"`
	State                  string               `json:"state,omitempty"`
	HasFinished            *bool                `json:"hasFinished,omitempty"`
	QueuePosition          *int                 `json:"queuePosition,omitempty"`
	CaseID                 string               `json:"caseId,omitempty"`
	TaskIDs                []string             `json:"taskIds,omitempty"`
	FinishNumber           *taskInteger         `json:"finishNumber,omitempty"`
	PassNumber             *taskInteger         `json:"passNumber,omitempty"`
	TotalNumber            *taskInteger         `json:"totalNumber,omitempty"`
	PassRate               *float64             `json:"passRate,omitempty"`
	Pass                   *bool                `json:"pass,omitempty"`
	AbortState             string               `json:"abortState,omitempty"`
	ExceptionState         string               `json:"exceptionState,omitempty"`
	EvaluationReportStatus string               `json:"evaluationReportStatus,omitempty"`
	StartTime              *taskInteger         `json:"startTime,omitempty"`
	EndTime                *taskInteger         `json:"endTime,omitempty"`
	Duration               *int64               `json:"duration,omitempty"`
	Created                *int64               `json:"created,omitempty"`
	LastModified           *int64               `json:"lastModified,omitempty"`
	TestPlanID             string               `json:"testPlanId,omitempty"`
	TestPlanName           string               `json:"testPlanName,omitempty"`
	TestType               string               `json:"testType,omitempty"`
	TestTypeName           string               `json:"testTypeName,omitempty"`
	Vehicles               []taskVehicle        `json:"vehicles,omitempty"`
	Algorithms             []testlist.Algorithm `json:"algorithms,omitempty"`
	Tags                   []string             `json:"tags,omitempty"`
}

func (row listItem) isQueued() bool {
	return row.ParentID == nil && (row.HasFinished == nil || !*row.HasFinished) &&
		(row.State == "none" || row.State == "pending")
}

func projectTask(task taskData, parentID *string) listItem {
	row := listItem{
		ID:                     task.ID,
		ParentID:               parentID,
		Loading:                task.Loading,
		Name:                   task.Name,
		Type:                   task.Type,
		UserID:                 task.UserID,
		UserName:               task.UserName,
		EvaluationReportStatus: task.EvaluationReportStatus,
		Created:                testlist.Millis(task.CreateAt),
		LastModified:           testlist.Millis(task.UpdateAt),
	}
	if parentID == nil {
		row.State = task.State
		row.HasFinished = task.HasFinished
		row.TaskIDs = task.TaskIDs
		row.PassNumber = task.PassNumber
		row.FinishNumber = task.FinishNumber
		row.TotalNumber = task.TotalNumber
		if task.TotalNumber != nil && *task.TotalNumber > 0 && task.PassNumber != nil {
			rate := math.Round(float64(*task.PassNumber)*10000/float64(*task.TotalNumber)) / 100
			row.PassRate = &rate
		}
		row.StartTime = positiveTime(task.StartTime)
		row.setEndTime(positiveTime(task.EndTime))
		row.TestPlanID = task.TestPlanID
		if task.TestPlan != nil {
			if row.TestPlanID == "" {
				row.TestPlanID = task.TestPlan.ID
			}
			row.TestPlanName = task.TestPlan.Name
			row.TestType = task.TestPlan.Data.Type
		}
		return row
	}

	row.Name = task.CaseName
	row.CaseID = task.CaseID
	if task.Case != nil {
		if task.Case.Name != "" {
			row.Name = task.Case.Name
		}
		if row.CaseID == "" {
			row.CaseID = task.Case.ID
		}
		row.Tags = task.Case.Tags
	}
	row.State = task.Key
	if row.State == "" {
		row.State = task.RunState
	}
	row.Pass = task.Pass
	row.AbortState = task.AbortState
	row.ExceptionState = task.ExceptionState
	row.StartTime = positiveTime(task.CreateTime)
	if row.State == "ended" || row.State == "asset_sync_failed" || task.RunState == "ended" {
		if duration := task.recordDuration(); row.StartTime != nil && duration > 0 {
			end := *row.StartTime + duration
			row.setEndTime(&end)
		} else {
			row.setEndTime(positiveTime(task.UpdateTime))
		}
	}
	if task.Type != "logreplay" {
		row.Vehicles = task.runVehicles()
		for _, controller := range task.Controller {
			if controller.AlgorithmID != "" || controller.Name != "" {
				row.Algorithms = append(row.Algorithms, testlist.Algorithm{
					ID: controller.AlgorithmID, Name: controller.Name, VersionID: controller.VersionID,
					VehicleInstanceID: controller.VehicleInstanceID, ControllerID: controller.ID, ControllerName: controller.ControllerName,
				})
			}
		}
	}
	return row
}

func positiveTime(value *taskInteger) *taskInteger {
	if value == nil || *value <= 0 {
		return nil
	}
	return value
}

func (row *listItem) setEndTime(end *taskInteger) {
	row.EndTime = end
	if row.StartTime != nil && end != nil && *end >= *row.StartTime {
		duration := int64(*end - *row.StartTime)
		row.Duration = &duration
	}
}

func (task taskData) recordDuration() taskInteger {
	if task.Record == nil || task.Record.Duration <= 0 {
		return 0
	}
	for _, status := range task.Standard {
		if status.ID == "loadreplayfileerror" {
			return 0
		}
	}
	return taskInteger(math.Round(task.Record.Duration * 1000))
}

func (task taskData) runVehicles() []taskVehicle {
	var vehicles []taskVehicle
	if task.Case != nil && len(task.Case.Vehicles) > 0 {
		for _, vehicle := range task.Case.Vehicles {
			if len(task.Case.Vehicles) == 1 && task.VehicleID != "" &&
				!strings.Contains(task.VehicleID, ",") && task.VehicleID != vehicle.ID {
				vehicle.ID, vehicle.Name = task.VehicleID, ""
				for _, controller := range task.Controller {
					if controller.VehicleID == vehicle.ID && controller.VehicleName != "" {
						vehicle.Name = controller.VehicleName
						break
					}
				}
				vehicles = append(vehicles, taskVehicle{vehicle, true})
			} else if vehicle.ID != "" {
				vehicles = append(vehicles, taskVehicle{vehicle, vehicle.Name == ""})
			}
		}
		if len(vehicles) != 0 {
			return vehicles
		}
	}

	seen := make(testlist.IDs)
	for _, controller := range task.Controller {
		if controller.VehicleID == "" {
			continue
		}
		key := controller.VehicleInstanceID
		if key == "" {
			key = controller.VehicleID
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen.Add(key)
		vehicles = append(vehicles, taskVehicle{
			Vehicle: testlist.Vehicle{
				ID:         controller.VehicleID,
				Name:       controller.VehicleName,
				InstanceID: controller.VehicleInstanceID,
			},
			lookup: true,
		})
	}
	if len(vehicles) != 0 {
		return vehicles
	}
	for _, id := range strings.Split(task.VehicleID, ",") {
		if id = strings.TrimSpace(id); id != "" {
			vehicles = append(vehicles, taskVehicle{Vehicle: testlist.Vehicle{ID: id}, lookup: true})
		}
	}
	return vehicles
}
