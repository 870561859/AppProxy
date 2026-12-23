package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type rule struct {
	Path    string `json:"path,omitempty"`
	PID     uint32 `json:"-"`
	Created int64  `json:"-"`
	Name    string `json:"-"`
}

// A selected application is persistent by default. A temporary rule must be
// explicitly requested, and keeps the process creation time to reject PID reuse.
func selectedApplicationRule(pid uint32, created int64, name, path string, temporary bool) (rule, error) {
	if temporary {
		return rule{PID: pid, Created: created, Name: name}, nil
	}
	if !filepath.IsAbs(path) {
		return rule{}, fmt.Errorf("无法获取程序完整路径，请重新选择程序，或勾选「仅本次进程」")
	}
	return rule{Path: filepath.Clean(path)}, nil
}

type settings struct {
	Proxy          string `json:"proxy"`
	Username       string `json:"username,omitempty"`
	BypassLAN      bool   `json:"bypass_lan"`
	ResolveTLSName bool   `json:"resolve_tls_name"`
	Rules          []rule `json:"rules"`
}

var configDir string

func settingsPath() string {
	if override := os.Getenv("APPPROXY_CONFIG_DIR"); override != "" {
		return filepath.Join(override, "settings.json")
	}
	if configDir != "" {
		return filepath.Join(configDir, "settings.json")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "AppProxyGo", "settings.json")
}

func loadSettings() settings {
	s := settings{Proxy: "127.0.0.1:7890", BypassLAN: true, ResolveTLSName: true}
	if data, err := os.ReadFile(settingsPath()); err == nil {
		saved := s
		if json.Unmarshal(data, &saved) == nil && saved.Proxy != "" {
			s = saved
		}
	}
	var valid []rule
	for _, r := range s.Rules {
		if filepath.IsAbs(r.Path) {
			valid = append(valid, r)
		}
	}
	s.Rules = valid
	return s
}

func saveSettings(s settings) error {
	path := settingsPath()
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	var paths []rule
	for _, r := range s.Rules {
		if r.Path != "" {
			paths = append(paths, rule{Path: r.Path})
		}
	}
	s.Rules = paths
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), "settings-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func samePath(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }
