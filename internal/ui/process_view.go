package ui

import (
	"slices"
	"strconv"
	"strings"

	"appproxy/internal/process"
)

type processRow struct {
	Info      process.Info
	Parent    uint32
	HasParent bool
	Depth     int
}

// processRows is the single model for the flat list and the parent/child view.
// The flat list always contains every matching PID, including nested apps.
func processRows(table map[uint32]process.Info, query string, hierarchy bool) []processRow {
	query = strings.ToLower(strings.TrimSpace(query))
	all := make([]process.Info, 0, len(table))
	for _, p := range table {
		all = append(all, p)
	}
	slices.SortFunc(all, func(a, b process.Info) int {
		if n := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); n != 0 {
			return n
		}
		if a.PID < b.PID {
			return -1
		}
		if a.PID > b.PID {
			return 1
		}
		return 0
	})
	matches := func(p process.Info) bool {
		return query == "" || strings.Contains(strings.ToLower(p.Name), query) || strconv.FormatUint(uint64(p.PID), 10) == query
	}
	rows := make([]processRow, 0, len(table))
	if !hierarchy {
		for _, p := range all {
			if matches(p) {
				rows = append(rows, processRow{Info: p})
			}
		}
		return rows
	}
	children := make(map[uint32][]process.Info)
	var roots []process.Info
	for _, p := range all {
		if _, ok := table[p.Parent]; !ok || p.PID == p.Parent {
			roots = append(roots, p)
		} else {
			children[p.Parent] = append(children[p.Parent], p)
		}
	}
	visible := make(map[uint32]bool)
	if query != "" {
		for _, p := range all {
			if !matches(p) {
				continue
			}
			for pid := p.PID; !visible[pid]; {
				visible[pid] = true
				entry, ok := table[pid]
				if !ok || entry.Parent == pid {
					break
				}
				pid = entry.Parent
			}
		}
	}
	visited := make(map[uint32]bool)
	var visit func(process.Info, uint32, bool, bool, int)
	visit = func(p process.Info, parent uint32, hasParent, include bool, depth int) {
		if visited[p.PID] {
			return
		}
		visited[p.PID] = true
		include = include || matches(p)
		if query != "" && !include && !visible[p.PID] {
			return
		}
		rows = append(rows, processRow{Info: p, Parent: parent, HasParent: hasParent, Depth: depth})
		for _, child := range children[p.PID] {
			visit(child, p.PID, true, include, depth+1)
		}
	}
	for _, p := range roots {
		visit(p, 0, false, false, 0)
	}
	// A stale parent ID can form a cycle. Still display every process at least once.
	for _, p := range all {
		if !visited[p.PID] {
			visit(p, 0, false, false, 0)
		}
	}
	return rows
}
