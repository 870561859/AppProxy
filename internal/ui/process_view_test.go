package ui

import (
	"testing"

	"appproxy/internal/process"
)

func TestAllProcessesAndSearch(t *testing.T) {
	table := map[uint32]process.Info{
		0:  {PID: 0, Parent: 0, Name: "System"},
		1:  {PID: 1, Parent: 0, Name: "explorer.exe"},
		2:  {PID: 2, Parent: 1, Name: "launcher.exe"},
		10: {PID: 10, Parent: 2, Name: "ChatGPT.exe"},
		11: {PID: 11, Parent: 10, Name: "ChatGPT.exe"},
		12: {PID: 12, Parent: 10, Name: "codex.exe"},
		20: {PID: 20, Parent: 99, Name: "orphan.exe"},
		30: {PID: 30, Parent: 31, Name: "cycle-a.exe"},
		31: {PID: 31, Parent: 30, Name: "cycle-b.exe"},
	}
	for _, mode := range []bool{false, true} {
		rows := processRows(table, "", mode)
		if len(rows) != len(table) {
			t.Fatalf("mode %v: got %d rows for %d processes", mode, len(rows), len(table))
		}
		seen := map[uint32]bool{}
		for _, row := range rows {
			if seen[row.Info.PID] {
				t.Fatal("duplicate PID")
			}
			if row.HasParent && !seen[row.Parent] {
				t.Fatal("parent must precede child")
			}
			seen[row.Info.PID] = true
		}
	}
	flat := processRows(table, "CHATGPT", false)
	if len(flat) != 2 || flat[0].Info.PID != 10 || flat[1].Info.PID != 11 {
		t.Fatalf("flat search lost an app instance: %+v", flat)
	}
	tree := processRows(table, "chatgpt", true)
	seen := map[uint32]bool{}
	for _, row := range tree {
		seen[row.Info.PID] = true
	}
	for _, pid := range []uint32{0, 1, 2, 10, 11, 12} {
		if !seen[pid] {
			t.Fatalf("search lost hierarchy PID %d", pid)
		}
	}
	if seen[20] || seen[30] || seen[31] {
		t.Fatal("unrelated process shown in filtered tree")
	}
	pidSearch := processRows(table, "12", false)
	if len(pidSearch) != 1 || pidSearch[0].Info.PID != 12 {
		t.Fatal("PID search failed")
	}
}
