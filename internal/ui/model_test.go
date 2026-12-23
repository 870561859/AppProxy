package ui

import (
	"path/filepath"
	"testing"
)

func TestSelectedApplicationSurvivesPIDChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ChatGPT.exe")
	first, err := selectedApplicationRule(100, 1, "ChatGPT.exe", path, false)
	if err != nil {
		t.Fatal(err)
	}
	second, err := selectedApplicationRule(200, 2, "ChatGPT.exe", path, false)
	if err != nil {
		t.Fatal(err)
	}
	if first != second || first.Path != path || first.PID != 0 {
		t.Fatalf("default application identity depends on PID: %+v / %+v", first, second)
	}
	if _, err := selectedApplicationRule(100, 1, "ChatGPT.exe", "", false); err == nil {
		t.Fatal("missing path silently accepted as a permanent rule")
	}
}

func TestOnlyPermanentRulesSurviveSettingsReload(t *testing.T) {
	t.Setenv("APPPROXY_CONFIG_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "Code.exe")
	persistent, err := selectedApplicationRule(100, 1, "Code.exe", path, false)
	if err != nil {
		t.Fatal(err)
	}
	temporary, err := selectedApplicationRule(200, 2, "ChatGPT.exe", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if temporary.PID != 200 || temporary.Created != 2 || temporary.Path != "" {
		t.Fatalf("temporary identity lost: %+v", temporary)
	}
	if err := saveSettings(settings{Proxy: "127.0.0.1:7890", Rules: []rule{persistent, temporary}}); err != nil {
		t.Fatal(err)
	}
	loaded := loadSettings()
	if len(loaded.Rules) != 1 || loaded.Rules[0] != persistent {
		t.Fatalf("incorrect saved rules: %+v", loaded.Rules)
	}
}
