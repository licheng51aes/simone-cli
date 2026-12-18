package utils

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"simone-cli/internal/errs"
)

const (
	configDirName  = ".simone-cli"
	configFileName = "config.json"
	defaultLocal   = "http://localhost:3081"
	defaultCloud   = "https://4dgs-test.51sim.com:30049"
)

type RootConfig struct {
	ServerUrl   string `json:"serverUrl"`
	ServerLocal string `json:"serverLocal"`
	ServerCloud string `json:"serverCloud"`
	DeviceCode  string `json:"deviceCode"`
	DeviceToken string `json:"deviceToken"`
	Token       string `json:"token"`
	ProjectID   string `json:"projectId"`
	IsLocal     bool   `json:"isLocal"`
}

func ConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(home, configDirName, configFileName), nil
}

func GetRootConfig() (*RootConfig, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	config, _, err := readConfig(path)
	if errors.Is(err, os.ErrNotExist) {
		err = errs.Wrap(err, errs.NotConfigured)
	}
	return config, err
}

func GetInitConfig() (*RootConfig, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	config, _, err := readInitConfig(path)
	return config, err
}

func readConfig(path string) (*RootConfig, map[string]json.RawMessage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read configuration %s: %w", path, err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, nil, fmt.Errorf("parse configuration %s: %w", path, err)
	}
	if fields == nil {
		return nil, nil, fmt.Errorf("configuration %s must be a JSON object", path)
	}
	var config RootConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, nil, fmt.Errorf("parse configuration %s: %w", path, err)
	}
	return &config, fields, nil
}

func readInitConfig(path string) (*RootConfig, map[string]json.RawMessage, error) {
	config, fields, err := readConfig(path)
	if errors.Is(err, os.ErrNotExist) {
		config, fields = &RootConfig{}, make(map[string]json.RawMessage)
	} else if err != nil {
		return nil, nil, err
	}
	if _, exists := fields["serverLocal"]; !exists {
		config.ServerLocal = defaultLocal
	}
	if _, exists := fields["serverCloud"]; !exists {
		config.ServerCloud = defaultCloud
	}
	return config, fields, nil
}

func SetServerURL(serverURL string) (*RootConfig, error) {
	if _, err := ParseServerURL(serverURL); err != nil {
		return nil, err
	}
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	current, fields, err := readInitConfig(path)
	if err != nil {
		return nil, err
	}
	if strings.TrimSuffix(current.ServerUrl, "/") != strings.TrimSuffix(serverURL, "/") {
		for key := range fields {
			switch strings.ToLower(key) {
			case "token", "devicecode", "devicetoken":
				delete(fields, key)
			}
		}
		current.Token, current.DeviceCode, current.DeviceToken = "", "", ""
	}
	for key := range fields {
		if key != "serverUrl" && strings.EqualFold(key, "serverUrl") {
			delete(fields, key)
		}
	}
	current.ServerUrl = serverURL
	values := map[string]string{"serverUrl": serverURL}
	if _, exists := fields["serverLocal"]; !exists {
		values["serverLocal"] = current.ServerLocal
	}
	if _, exists := fields["serverCloud"]; !exists {
		values["serverCloud"] = current.ServerCloud
	}
	for key, value := range values {
		if err := setConfigString(fields, key, value); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create configuration directory: %w", err)
	}
	if err := writeConfig(path, fields); err != nil {
		return nil, err
	}
	return current, nil
}

func UpdateAuthConfig(expected *RootConfig, token, projectID string) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	current, fields, err := readConfig(path)
	if err != nil {
		return err
	}
	if current.ServerUrl != expected.ServerUrl || current.Token != expected.Token || current.ProjectID != expected.ProjectID {
		return fmt.Errorf("configuration changed during authorization; retry the command")
	}
	if token == "" {
		delete(fields, "token")
	} else {
		if err := setConfigString(fields, "token", token); err != nil {
			return err
		}
	}
	if projectID != "" {
		if err := setConfigString(fields, "projectId", projectID); err != nil {
			return err
		}
	}
	return writeConfig(path, fields)
}

func setConfigString(fields map[string]json.RawMessage, name, value string) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode configuration field %s: %w", name, err)
	}
	fields[name] = data
	return nil
}

func writeConfig(path string, fields map[string]json.RawMessage) (resultErr error) {
	data, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return fmt.Errorf("encode configuration: %w", err)
	}
	data = append(data, '\n')

	file, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary configuration: %w", err)
	}
	tempPath := file.Name()
	defer func() {
		if err := os.Remove(tempPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			resultErr = errors.Join(resultErr, fmt.Errorf("remove temporary configuration %s: %w", tempPath, err))
		}
	}()
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return fmt.Errorf("write temporary configuration: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace configuration: %w", err)
	}
	return nil
}
