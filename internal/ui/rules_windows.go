package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"appproxy/internal/process"
)

func (a *app) updateRulePIDs() {
	pathsByName := make(map[string][]string)
	for _, r := range a.rules {
		if r.Path != "" {
			name := strings.ToLower(filepath.Base(r.Path))
			pathsByName[name] = append(pathsByName[name], r.Path)
		}
	}
	a.rulePIDs = make(map[string][]uint32)
	for pid, p := range a.processes {
		paths := pathsByName[strings.ToLower(p.Name)]
		if len(paths) == 0 {
			continue
		}
		_, actual, err := process.Identify(pid, true)
		if err != nil {
			continue
		}
		for _, path := range paths {
			if samePath(actual, path) {
				a.rulePIDs[path] = append(a.rulePIDs[path], pid)
			}
		}
	}
	for _, pids := range a.rulePIDs {
		slices.Sort(pids)
	}
}

func (a *app) permanentRuleStatus(path string) string {
	pids := a.rulePIDs[path]
	if len(pids) == 0 {
		return "等待应用启动 · 重启后自动匹配"
	}
	if len(pids) == 1 {
		return fmt.Sprintf("PID %d · 自动包含子进程", pids[0])
	}
	return fmt.Sprintf("%d 个应用进程 · PID %d 等 · 包含子进程", len(pids), pids[0])
}
