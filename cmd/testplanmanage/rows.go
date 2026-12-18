package testplanmanage

import (
	"maps"
	"slices"
	"time"

	"simone-cli/internal/testlist"
)

type planData struct {
	ID            string     `json:"id"`
	Name          *string    `json:"name"`
	Type          string     `json:"type"`
	Category      string     `json:"category"`
	CategoryIDs   []string   `json:"categoryIds"`
	CaseSuiteIDs  []string   `json:"caseSuiteIds"`
	UserID        string     `json:"userId"`
	UserName      string     `json:"userName"`
	CreateAt      *time.Time `json:"createAt"`
	UpdateAt      *time.Time `json:"updateAt"`
	VehicleConfig map[string]struct {
		testlist.Vehicle
		Algorithms []struct {
			AlgorithmID string `json:"algorithmId"`
			VersionID   string `json:"algorithmVId"`
			Version     string `json:"version"`
		} `json:"algorithms"`
	} `json:"vehicleConfig"`
	LegacyAlgorithm *struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		VersionID string `json:"vId"`
		Version   string `json:"version"`
	} `json:"algorithm"`
	TriggerType  string        `json:"triggerType"`
	Trigger      *trigger      `json:"trigger"`
	Notification *notification `json:"notification"`
}

type listItem struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Type         string               `json:"type,omitempty"`
	TypeName     string               `json:"typeName,omitempty"`
	Category     string               `json:"category,omitempty"`
	Categories   []caseSourceRef      `json:"categories"`
	CaseSuites   []caseSourceRef      `json:"caseSuites"`
	Vehicles     []testlist.Vehicle   `json:"vehicles"`
	Algorithms   []testlist.Algorithm `json:"algorithms"`
	UserID       string               `json:"userId,omitempty"`
	UserName     string               `json:"userName,omitempty"`
	Created      *int64               `json:"created,omitempty"`
	LastModified *int64               `json:"lastModified,omitempty"`
	TriggerType  string               `json:"triggerType,omitempty"`
	Trigger      *trigger             `json:"trigger,omitempty"`
	Notification *notification        `json:"notification,omitempty"`
}

type trigger struct {
	Type         string `json:"type,omitempty"`
	At           string `json:"at,omitempty"`
	Day          *int   `json:"day,omitempty"`
	Date         *int   `json:"date,omitempty"`
	TestPlanID   string `json:"testPlanId,omitempty"`
	TestPlanName string `json:"testPlanName,omitempty"`
	Condition    string `json:"condition,omitempty"`
}

type notification struct {
	Type      string `json:"type"`
	Condition string `json:"condition,omitempty"`
	GroupID   string `json:"groupId,omitempty"`
	GroupName string `json:"groupName,omitempty"`
}

func (plan planData) summary() listItem {
	row := listItem{
		ID: plan.ID, Name: *plan.Name, Type: plan.Type, Category: plan.Category,
		UserID: plan.UserID, UserName: plan.UserName,
		Created: testlist.Millis(plan.CreateAt), LastModified: testlist.Millis(plan.UpdateAt),
		TriggerType: plan.TriggerType, Trigger: plan.Trigger,
		Vehicles: make([]testlist.Vehicle, 0), Algorithms: make([]testlist.Algorithm, 0),
	}
	if plan.Notification != nil && plan.Notification.Type != "" {
		row.Notification = plan.Notification
		if plan.Notification.Type == "none" {
			row.Notification = &notification{Type: "none"}
		}
	}
	if plan.Category == "logreplay" {
		return row
	}

	for _, key := range slices.Sorted(maps.Keys(plan.VehicleConfig)) {
		config := plan.VehicleConfig[key]
		if config.InstanceID == "" {
			config.InstanceID = key
		}
		if config.ID != "" {
			row.Vehicles = append(row.Vehicles, config.Vehicle)
		}
		for _, algorithm := range config.Algorithms {
			if algorithm.AlgorithmID != "" {
				row.Algorithms = append(row.Algorithms, testlist.Algorithm{
					ID: algorithm.AlgorithmID, VersionID: algorithm.VersionID, Version: algorithm.Version,
					VehicleInstanceID: config.InstanceID,
				})
			}
		}
	}
	if legacy := plan.LegacyAlgorithm; plan.Category == "logsim" && len(row.Algorithms) == 0 && legacy != nil && legacy.ID != "" {
		row.Algorithms = append(row.Algorithms, testlist.Algorithm{
			ID: legacy.ID, Name: legacy.Name, VersionID: legacy.VersionID, Version: legacy.Version,
		})
	}
	return row
}
