package utils

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

func ParseServerURL(serverURL string) (*url.URL, error) {
	baseURL, err := url.Parse(serverURL)
	if err != nil {
		return nil, fmt.Errorf("invalid server URL: %w", err)
	}
	if (baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.Hostname() == "" ||
		baseURL.User != nil || (baseURL.Path != "" && baseURL.Path != "/") ||
		baseURL.RawQuery != "" || baseURL.ForceQuery || baseURL.Fragment != "" {
		return nil, fmt.Errorf("server URL must be an HTTP(S) site root without credentials, query, or fragment")
	}
	if baseURL.Scheme == "http" {
		host := baseURL.Hostname()
		ip := net.ParseIP(host)
		if !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
			return nil, fmt.Errorf("server URL must use HTTPS except for localhost")
		}
	}
	return baseURL, nil
}
